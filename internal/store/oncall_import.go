package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrOnCallChanged: the schedule changed since the preview was made.
var ErrOnCallChanged = errors.New("The schedule changed since you checked these rows. Check them again.")

const maxTurnDays = 14

// OnCallImportRow is one pasted row: a turn from Start to End (inclusive).
type OnCallImportRow struct {
	Line  int    `json:"line"`
	Start string `json:"start"`
	End   string `json:"end"`
	// People are PIC1 to PIC5; nil for an empty cell.
	People []*string `json:"people"`
}

type OnCallImport struct {
	Rows []OnCallImportRow `json:"rows"`
	// Initials to save for people who have none, by user id.
	Initials map[string]string `json:"initials"`
	Notify   bool              `json:"notify"`
	// Version is from the preview.
	Version string `json:"version"`
}

type OnCallImportIssue struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	PIC     *int   `json:"pic"` // nil: about the whole row
}

type OnCallImportPerson struct {
	PIC    int     `json:"pic"`
	UserID *string `json:"user_id"`
	WasID  *string `json:"was_id"`
}

type OnCallImportRowResult struct {
	Line     int                  `json:"line"`
	Status   string               `json:"status"`
	People   []OnCallImportPerson `json:"people"`
	Errors   []OnCallImportIssue  `json:"errors"`
	Warnings []OnCallImportIssue  `json:"warnings"`
}

type OnCallImportResult struct {
	Version     string                  `json:"version"`
	Rows        []OnCallImportRowResult `json:"rows"`
	ChangedDays int                     `json:"changed_days"`
	NotifyCount int                     `json:"notify_count"`
	Saved       bool                    `json:"saved"`
}

// ImportOnCall checks pasted rows and, unless dryRun, saves them with the
// initials: everything or nothing.
func (s *Store) ImportOnCall(ctx context.Context, now time.Time, actorID string, in OnCallImport, dryRun bool) (OnCallImportResult, error) {
	fail := func(err error) (OnCallImportResult, error) { return OnCallImportResult{}, err }
	var db onCallDB = s.db
	var tx pgx.Tx
	if !dryRun {
		var err error
		if tx, err = s.db.Begin(ctx); err != nil {
			return fail(err)
		}
		defer tx.Rollback(ctx)
		if err := lockOnCall(ctx, tx); err != nil {
			return fail(err)
		}
		db = tx
	}
	d, err := loadOnCall(ctx, db, now)
	if err != nil {
		return fail(err)
	}
	version := onCallVersion(d.days, d.settings)
	if !d.settings.Configured {
		return fail(invalid("Set up on-call first, under Settings"))
	}
	if !dryRun {
		if in.Version != version {
			return fail(ErrOnCallChanged)
		}
		if len(in.Rows) == 0 {
			return fail(invalid("There are no rows to import"))
		}
		if err := s.saveInitials(ctx, tx, in.Initials, d.users); err != nil {
			return fail(err)
		}
	}
	// Messages already use the new initials.
	for id, initial := range in.Initials {
		if u, ok := d.users[id]; ok && u.Initial == nil {
			u.Initial = &initial
			d.users[id] = u
		}
	}

	plan, err := checkImport(d, in.Rows)
	if err != nil {
		return fail(err)
	}
	changed := plan.changedPeople(d, actorID)
	res := OnCallImportResult{Version: version, Rows: plan.rows, ChangedDays: plan.changedDays, NotifyCount: len(changed)}
	if dryRun {
		return res, nil
	}
	for _, r := range plan.rows {
		if len(r.Errors) > 0 {
			return fail(invalid(fmt.Sprintf("Row %d: %s", r.Line, r.Errors[0].Message)))
		}
	}
	if err := writeOnCallDays(ctx, tx, plan.write); err != nil {
		return fail(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE oncall_settings SET pasted_at = $1, pasted_by = $2`, now, nullIfEmpty(actorID)); err != nil {
		return fail(mapConstraintErr(err))
	}
	after, err := loadOnCallDays(ctx, tx, "", "")
	if err != nil {
		return fail(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fail(err)
	}
	res.Version, res.Saved = onCallVersion(after, d.settings), true
	if in.Notify {
		for id, days := range changed {
			s.notify(ctx, notice{users: []string{id}, typ: NotifyOnCallChanged, actorID: actorID, data: onCallNotice(after, d.today, id, days)})
		}
	}
	return res, nil
}

// onCallVersion identifies the state that a preview was made from: the
// schedule, and the lists that decide the team and an empty PIC5.
func onCallVersion(days []OnCallDay, st OnCallSettings) string {
	h := sha256.New()
	fmt.Fprintln(h, str(st.PIC5ID))
	for _, t := range st.Teams {
		fmt.Fprintln(h, t.WorkspaceID, t.Members)
	}
	for _, d := range days {
		fmt.Fprintln(h, d.Day, d.PIC, d.TurnStart, "w"+str(d.WorkspaceID), "p"+str(d.PlannedID), "u"+str(d.UserID), "c"+str(d.ChangedBy))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// saveInitials gives initials to people who have none.
func (s *Store) saveInitials(ctx context.Context, tx pgx.Tx, initials map[string]string, users map[string]User) error {
	owner := map[string]User{}
	for _, u := range users {
		if u.Initial != nil {
			owner[*u.Initial] = u
		}
	}
	for _, id := range slices.Sorted(maps.Keys(initials)) {
		initial := initials[id]
		if !initialRe.MatchString(initial) {
			return invalid(badInitial)
		}
		u, ok := users[id]
		if !ok {
			return invalid("The person for the initials " + initial + " doesn't exist")
		}
		if o, taken := owner[initial]; taken && o.ID != id {
			return initialTaken(initial, o)
		}
		if u.Initial != nil && *u.Initial != initial {
			return invalid(fullName(u) + " already has the initials " + *u.Initial)
		}
		owner[initial] = u
		if _, err := tx.Exec(ctx, `UPDATE users SET initial = $2 WHERE id = $1`, id, initial); err != nil {
			return s.initialErr(ctx, initial, err)
		}
	}
	return nil
}

// writeOnCallDays replaces places. Old rows go first, so people who trade
// places on a day never hold two of them in between.
func writeOnCallDays(ctx context.Context, tx pgx.Tx, list []OnCallDay) error {
	var days, turns []string
	var pics []int
	var teams, planned, users, changedBy []*string
	for _, d := range list {
		days, pics, turns = append(days, d.Day), append(pics, d.PIC), append(turns, d.TurnStart)
		teams, planned = append(teams, d.WorkspaceID), append(planned, d.PlannedID)
		users, changedBy = append(users, d.UserID), append(changedBy, d.ChangedBy)
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM oncall_days d USING unnest($1::text[], $2::int[]) AS x(day, pic) WHERE d.day = x.day::date AND d.pic = x.pic`,
		days, pics); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO oncall_days (day, pic, turn_start, workspace_id, planned_id, user_id, changed_by)
		SELECT x.day::date, x.pic, x.turn::date, x.team::uuid, x.planned::uuid, x.person::uuid, x.changed::uuid
		FROM unnest($1::text[], $2::int[], $3::text[], $4::text[], $5::text[], $6::text[], $7::text[])
		     AS x(day, pic, turn, team, planned, person, changed)`,
		days, pics, turns, teams, planned, users, changedBy)
	return mapConstraintErr(err)
}

// onCallNotice tells someone how many of their days changed, and their next turn.
func onCallNotice(days []OnCallDay, today, userID string, changed int) map[string]any {
	data := map[string]any{"days": changed}
	var next *OnCallDay
	for _, x := range ownTurns(days) {
		if str(x.UserID) != userID || x.Day < today {
			continue
		}
		if next == nil {
			next = &x
			data["next_start"], data["next_pic"] = x.Day, x.PIC
		}
		if x.TurnStart == next.TurnStart && x.PIC == next.PIC {
			data["next_end"] = x.Day
		}
	}
	return data
}

// --- checking ---

type place struct {
	day string
	pic int
}

// importRow is a pasted row while it is checked.
type importRow struct {
	OnCallImportRow
	days []string // none when the dates are wrong
	open []string // the days it may write: from today on, or past but not in the schedule yet
	past bool     // has days, but none to write
	res  OnCallImportRowResult
}

// counts reports whether the row changes the schedule and gets warnings.
func (r *importRow) counts() bool { return len(r.res.Errors) == 0 && !r.past }

func (r *importRow) fail(code string, pic int, msg string) {
	r.res.Errors = addIssue(r.res.Errors, code, pic, msg)
}

func (r *importRow) warn(code string, pic int, msg string) {
	r.res.Warnings = addIssue(r.res.Warnings, code, pic, msg)
}

// addIssue adds an issue once (it may apply to several days); pic 0 means the
// whole row.
func addIssue(list []OnCallImportIssue, code string, pic int, msg string) []OnCallImportIssue {
	if slices.ContainsFunc(list, func(i OnCallImportIssue) bool { return i.Code == code && i.Message == msg }) {
		return list
	}
	issue := OnCallImportIssue{Code: code, Message: msg}
	if pic > 0 {
		issue.PIC = &pic
	}
	return append(list, issue)
}

// importPlan is the outcome of checkImport: the answer, and what to save.
type importPlan struct {
	rows        []OnCallImportRowResult
	write       []OnCallDay
	changedDays int
	// people maps who gained or lost a place to those days, from today on.
	people map[string]map[string]bool
}

// changedPeople counts the changed days of everyone to notify.
func (p *importPlan) changedPeople(d onCallData, actorID string) map[string]int {
	out := map[string]int{}
	for id, days := range p.people {
		if u := d.users[id]; id != actorID && u.Active && u.DeletedAt == nil {
			out[id] = len(days)
		}
	}
	return out
}

// checkImport works out what the rows would change and what is wrong with
// them. The preview and the save both use it.
func checkImport(d onCallData, in []OnCallImportRow) (*importPlan, error) {
	plan := &importPlan{rows: []OnCallImportRowResult{}, people: map[string]map[string]bool{}}
	now, known := map[place]OnCallDay{}, map[string]bool{}
	for _, x := range d.days {
		now[place{x.Day, x.PIC}] = x
		known[x.Day] = true
	}

	var rows []*importRow
	rowsOn := map[string][]*importRow{}
	for _, x := range in {
		r, err := newImportRow(x, d.today, known)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(r.People, func(p *string) bool { return p != nil }) {
			r.fail("nobody", 0, "Nobody is named in this row.")
		} else if r.People[4] == nil {
			r.People[4] = d.settings.PIC5ID // merged cells arrive empty
		}
		rows = append(rows, r)
		for _, day := range r.days {
			rowsOn[day] = append(rowsOn[day], r)
		}
	}
	for _, day := range slices.Sorted(maps.Keys(rowsOn)) {
		same := rowsOn[day]
		for i, r := range same {
			if len(same) > 1 {
				other := same[0]
				if i == 0 {
					other = same[1]
				}
				r.fail("same_day", 0, fmt.Sprintf("%s is also in row %d.", showDay(day), other.Line))
			}
		}
	}

	next := maps.Clone(now) // the schedule after the import
	for _, r := range rows {
		d.checkPeople(r, now)
		for _, x := range d.apply(r, now, plan) {
			next[place{x.Day, x.PIC}] = x
			plan.write = append(plan.write, x)
		}
	}
	for _, r := range rows {
		if r.counts() {
			d.warnPlaces(r, now, next)
		}
	}
	warnGaps(rows, next)
	d.warnRest(rows, next)
	for _, r := range rows {
		plan.rows = append(plan.rows, r.res)
	}
	return plan, nil
}

func newImportRow(in OnCallImportRow, today string, known map[string]bool) (*importRow, error) {
	for _, day := range []string{in.Start, in.End} {
		if err := ParseOnCallDay(day); err != nil {
			return nil, err
		}
	}
	if len(in.People) != 5 {
		return nil, invalid("Every row needs five places, PIC1 to PIC5")
	}
	in.People = slices.Clone(in.People) // the empty PIC5 is filled in later
	r := &importRow{OnCallImportRow: in}
	r.res = OnCallImportRowResult{Line: in.Line, Errors: []OnCallImportIssue{}, Warnings: []OnCallImportIssue{}}
	n := daysFrom(in.Start, in.End) + 1
	switch {
	case n < 1:
		r.fail("bad_range", 0, "The end date is before the start date.")
	case n > maxTurnDays:
		r.fail("too_long", 0, fmt.Sprintf("This turn is %d days long, but the most is %d. Is the month written first?", n, maxTurnDays))
	default:
		for i := range n {
			day := addDays(in.Start, i)
			r.days = append(r.days, day)
			if day >= today || !known[day] {
				r.open = append(r.open, day)
			}
		}
		r.past = len(r.open) == 0
	}
	return r, nil
}

// holder is who has a place on a day once the row is saved: the person in the
// cell, or for an empty cell whoever has it now.
func (r *importRow) holder(now map[place]OnCallDay, day string, pic int) *string {
	if p := r.People[pic-1]; p != nil {
		return p
	}
	return now[place{day, pic}].UserID
}

// checkPeople finds unknown people and people in two places. Rows in the past
// change nothing, so someone who left since doesn't stop them.
func (d onCallData) checkPeople(r *importRow, now map[place]OnCallDay) {
	if r.past {
		return
	}
	for i, p := range r.People {
		if p == nil {
			continue
		}
		if u, ok := d.users[*p]; !ok || u.DeletedAt != nil {
			msg := fmt.Sprintf("The person in PIC%d has no account any more.", i+1)
			if i == 4 && *p == str(d.settings.PIC5ID) {
				msg = "The usual PIC5 has no account any more. Choose someone else under Settings."
			}
			r.fail("unknown_person", i+1, msg)
		}
	}
	days := r.open
	if len(days) == 0 {
		days = []string{""} // the dates are wrong, but the cells can be checked
	}
	for _, day := range days {
		first := map[string]int{}
		for pic := 1; pic <= 5; pic++ {
			p := r.holder(now, day, pic)
			if p == nil {
				continue
			}
			if other, twice := first[*p]; twice {
				r.fail("two_places", pic, fmt.Sprintf("%s is both PIC%d and PIC%d.", d.shortName(*p), other, pic))
			} else {
				first[*p] = pic
			}
		}
	}
}

// apply fills in the row's people and status, and returns the places it
// writes (none if it has errors).
func (d onCallData) apply(r *importRow, now map[place]OnCallDay, plan *importPlan) []OnCallDay {
	var out []OnCallDay
	replaced, changedDays := false, map[string]bool{}
	for pic := 1; pic <= 5; pic++ {
		person := OnCallImportPerson{PIC: pic, UserID: r.People[pic-1]}
		for _, day := range slices.Concat(r.open, r.days) {
			if person.UserID == nil {
				person.UserID = r.holder(now, day, pic)
			}
		}
		for _, day := range r.open {
			old, exists := now[place{day, pic}]
			x := old
			if p := r.People[pic-1]; p != nil {
				x = OnCallDay{Day: day, PIC: pic, PlannedID: p, UserID: p}
				if pic < 4 {
					x.WorkspaceID = d.settings.teamOf(*p)
				}
			} else if !exists {
				continue
			}
			x.TurnStart = r.Start
			if exists && sameOnCallDay(old, x) {
				continue
			}
			out = append(out, x)
			if exists && str(old.UserID) == str(x.UserID) {
				continue
			}
			changedDays[day] = true
			if old.UserID != nil {
				replaced = true
				if person.WasID == nil {
					person.WasID = old.UserID
				}
			}
		}
		r.res.People = append(r.res.People, person)
	}
	switch {
	case r.past:
		r.res.Status = "past"
	case replaced:
		r.res.Status = "changed"
	case len(out) == 0 && len(r.days) > 0:
		r.res.Status = "same"
	default:
		r.res.Status = "new"
	}
	if len(r.res.Errors) > 0 {
		return nil
	}
	plan.changedDays += len(changedDays) // no other row has these days
	for _, x := range out {
		old := now[place{x.Day, x.PIC}].UserID
		if x.Day < d.today || str(old) == str(x.UserID) {
			continue
		}
		for _, p := range []*string{old, x.UserID} {
			if p == nil {
				continue
			}
			if plan.people[*p] == nil {
				plan.people[*p] = map[string]bool{}
			}
			plan.people[*p][x.Day] = true
		}
	}
	return out
}

func sameOnCallDay(a, b OnCallDay) bool {
	return a.TurnStart == b.TurnStart && str(a.WorkspaceID) == str(b.WorkspaceID) && str(a.PlannedID) == str(b.PlannedID) &&
		str(a.UserID) == str(b.UserID) && str(a.ChangedBy) == str(b.ChangedBy)
}

// warnPlaces checks who is in which place on the row's days.
func (d onCallData) warnPlaces(r *importRow, now, next map[place]OnCallDay) {
	for _, day := range r.open {
		teams := map[string]string{} // team -> its person that day
		for pic := 1; pic <= 5; pic++ {
			p := str(next[place{day, pic}].UserID)
			if p == "" {
				continue
			}
			name := d.shortName(p)
			if old := now[place{day, pic}]; old.ChangedBy != nil && old.UserID != nil && *old.UserID != p {
				r.warn("overwrites_change", pic, fmt.Sprintf("%s was put on %s by hand and will be replaced by %s.", d.shortName(*old.UserID), showDay(day), name))
			}
			if pic < 5 && day >= d.today {
				for _, t := range d.tasks[p] {
					if t.on(day) {
						r.warn("clash", pic, fmt.Sprintf("%s has %s on %s", name, t.Title, t.StartAt.In(d.loc).Format("Mon, Jan 2, 15:04")))
					}
				}
			}
			if pic == 4 && !hasMember(d.settings.PIC4, p) {
				r.warn("not_pic4", pic, name+" is not in the PIC4 list.")
			}
			if pic > 3 {
				continue
			}
			for _, t := range d.settings.Teams {
				if !hasMember(t.Members, p) {
					continue
				}
				if mate, twice := teams[t.WorkspaceID]; twice {
					r.warn("same_team", pic, fmt.Sprintf("%s and %s are both from %s.", mate, name, t.Name))
				}
				teams[t.WorkspaceID] = name
			}
		}
	}
}

// warnGaps finds days between two pasted rows that nobody is planned for.
func warnGaps(rows []*importRow, next map[place]OnCallDay) {
	planned := map[string]bool{}
	for k := range next {
		planned[k.day] = true
	}
	sorted := slices.DeleteFunc(slices.Clone(rows), func(r *importRow) bool { return len(r.days) == 0 })
	slices.SortStableFunc(sorted, func(a, b *importRow) int { return strings.Compare(a.Start, b.Start) })
	for i, r := range sorted {
		if i == 0 || !r.counts() {
			continue
		}
		var missing []string
		for day := addDays(sorted[i-1].End, 1); day < r.Start; day = addDays(day, 1) {
			if !planned[day] {
				missing = append(missing, day)
			}
		}
		switch n := len(missing); {
		case n == 1:
			r.warn("gap", 0, showDay(missing[0])+" is missing before this row.")
		case n > 1 && daysFrom(missing[0], missing[n-1]) == n-1:
			r.warn("gap", 0, fmt.Sprintf("%s to %s are missing before this row.", showDay(missing[0]), showDay(missing[n-1])))
		case n > 1:
			r.warn("gap", 0, fmt.Sprintf("%d days between %s and %s are missing before this row.", n, showDay(missing[0]), showDay(missing[n-1])))
		}
	}
}

// warnRest finds people who come back in another of PIC1 to PIC3 after too few
// free days, as when their team moves on to the next place. Days in the same
// place are never too close: a new row starts when anyone in it changes, so one
// turn can be several rows. The later turn's row gets the warning, or the earlier one's when
// the later turn isn't pasted.
func (d onCallData) warnRest(rows []*importRow, next map[place]OnCallDay) {
	held := map[string][]string{} // everyone's days
	for k, x := range next {
		if x.UserID != nil && k.pic < 4 {
			held[*x.UserID] = append(held[*x.UserID], k.day)
		}
	}
	rowOn := map[string]*importRow{}
	for _, r := range rows {
		if r.counts() {
			for _, day := range r.open {
				rowOn[day] = r
			}
		}
	}
	picOf := func(p, day string) int {
		for pic := 1; pic < 4; pic++ {
			if str(next[place{day, pic}].UserID) == p {
				return pic
			}
		}
		return 0
	}
	for _, p := range slices.Sorted(maps.Keys(held)) {
		days := slices.Sorted(slices.Values(held[p]))
		for i := 1; i < len(days); i++ {
			before, after := days[i-1], days[i]
			picA, picB := picOf(p, before), picOf(p, after)
			free := daysFrom(before, after) - 1
			if picA == picB || free >= d.settings.rest() {
				continue
			}
			some := fmt.Sprintf("only %d free days", free)
			if free == 0 {
				some = "no free day"
			} else if free == 1 {
				some = "only 1 free day"
			}
			if r := rowOn[after]; r != nil {
				r.warn("short_rest", picB, fmt.Sprintf("%s has %s after being PIC%d until %s.", d.shortName(p), some, picA, showDay(before)))
			} else if r := rowOn[before]; r != nil {
				r.warn("short_rest", picA, fmt.Sprintf("%s has %s before being PIC%d on %s.", d.shortName(p), some, picB, showDay(after)))
			}
		}
	}
}

// shortName is what the On-Call page calls someone: their initials, or their
// first name without them.
func (d onCallData) shortName(id string) string {
	u, ok := d.users[id]
	if !ok {
		return "Someone unknown"
	}
	if u.Initial != nil {
		return *u.Initial
	}
	first, _, _ := strings.Cut(fullName(u), " ")
	return first
}
