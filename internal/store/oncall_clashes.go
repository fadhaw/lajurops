package store

import (
	"cmp"
	"context"
	"math"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// ClashTask is important work that falls on someone's on-call day.
type ClashTask struct {
	ID       string    `json:"id"`
	Key      string    `json:"key"`
	Title    string    `json:"title"`
	Priority string    `json:"priority"`
	StartAt  time.Time `json:"start_at"`
	EndAt    time.Time `json:"end_at"`
}

// OnCallClash is one person's turn in one place that falls on important work.
type OnCallClash struct {
	TurnStart   string      `json:"turn_start"`
	PIC         int         `json:"pic"`
	UserID      string      `json:"user_id"`
	WorkspaceID *string     `json:"workspace_id"`
	Days        []string    `json:"days"`
	Tasks       []ClashTask `json:"tasks"`
}

type SwapSpan struct {
	TurnStart string   `json:"turn_start"`
	PIC       int      `json:"pic"`
	Days      []string `json:"days"`
}

// OnCallSwap is a teammate who can trade without a clash for either person.
type OnCallSwap struct {
	UserID string   `json:"user_id"`
	Takes  SwapSpan `json:"takes"`
	// Gives is nil when only the days with important work are handed over.
	Gives *SwapSpan `json:"gives"`
}

const maxSwaps = 5

// importantTask is a clash task with the days it covers in the bureau's zone.
type importantTask struct {
	ClashTask
	workspaceID string
	first, last string
}

func (t importantTask) on(day string) bool { return t.first <= day && day <= t.last }

// loadImportantTasks reads the work that counts as a clash, today or later:
// open hourly tasks with high or urgent priority, by owner.
func loadImportantTasks(ctx context.Context, q querier, today string, loc *time.Location) (map[string][]importantTask, error) {
	from, err := time.ParseInLocation(time.DateOnly, today, loc)
	if err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `
		SELECT a.user_id::text, t.id::text, w.key || '-' || t.number, t.title, t.priority, t.start_at, t.end_at, t.workspace_id::text
		FROM tasks t JOIN task_assignees a ON a.task_id = t.id JOIN workspaces w ON w.id = t.workspace_id
		WHERE t.type = 'hourly' AND t.priority IN ('high', 'urgent') AND t.status NOT IN ('done', 'canceled')
		  AND t.start_at IS NOT NULL AND t.end_at >= $1
		ORDER BY t.start_at, t.number, t.id`, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]importantTask{}
	for rows.Next() {
		var user string
		var t importantTask
		if err := rows.Scan(&user, &t.ID, &t.Key, &t.Title, &t.Priority, &t.StartAt, &t.EndAt, &t.workspaceID); err != nil {
			return nil, err
		}
		t.first, t.last = taskDays(t.StartAt, t.EndAt, loc)
		out[user] = append(out[user], t)
	}
	return out, rows.Err()
}

// taskDays returns the first and last day a task touches. One that ends at
// midnight doesn't touch the day that starts then.
func taskDays(start, end time.Time, loc *time.Location) (first, last string) {
	first = start.In(loc).Format(time.DateOnly)
	last = end.Add(-time.Nanosecond).In(loc).Format(time.DateOnly)
	return first, max(first, last)
}

// clashOn reports whether a person has important work on one of the days.
func (d onCallData) clashOn(userID string, days ...string) bool {
	return slices.ContainsFunc(d.tasks[userID], func(t importantTask) bool { return slices.ContainsFunc(days, t.on) })
}

// only leaves out tasks in other workspaces; nil visible means every workspace.
func (d *onCallData) only(visible []string) {
	if visible == nil {
		return
	}
	tasks := map[string][]importantTask{}
	for user, list := range d.tasks {
		for _, t := range list {
			if slices.Contains(visible, t.workspaceID) {
				tasks[user] = append(tasks[user], t)
			}
		}
	}
	d.tasks = tasks
}

// OnCallClashes lists turns from today on that fall on important work:
// userID's, or everyone's when it is "". Tasks outside the visible workspaces
// (nil: all) are left out. from and to are inclusive, "" for no limit.
func (s *Store) OnCallClashes(ctx context.Context, now time.Time, userID string, visible []string, from, to string) ([]OnCallClash, error) {
	d, err := loadOnCall(ctx, s.db, now)
	if err != nil {
		return nil, err
	}
	d.only(visible)
	return findClashes(d, userID, from, to), nil
}

// ownTurns gives every day the start of the person's own turn: the turn_start
// of its first row. The spreadsheet starts a new row when anyone in it changes,
// so whoever stays in the same place the next day is still in the same turn.
// The days must be in order.
func ownTurns(days []OnCallDay) []OnCallDay {
	type key struct {
		user string
		pic  int
	}
	type turn struct{ start, row, day string }
	last := map[key]turn{}
	out := slices.Clone(days)
	for i, x := range out {
		if x.UserID == nil {
			continue
		}
		k := key{*x.UserID, x.PIC}
		t, ok := last[k]
		if !ok || (x.TurnStart != t.row && x.Day != addDays(t.day, 1)) {
			t.start = x.TurnStart
		}
		last[k] = turn{t.start, x.TurnStart, x.Day}
		out[i].TurnStart = t.start
	}
	return out
}

func findClashes(d onCallData, userID, from, to string) []OnCallClash {
	type key struct {
		turn string
		pic  int
		user string
	}
	turns := map[key]*OnCallClash{}
	for _, x := range ownTurns(d.days) {
		if x.UserID == nil || x.PIC == 5 || x.Day < d.today || (userID != "" && *x.UserID != userID) {
			continue
		}
		k := key{x.TurnStart, x.PIC, *x.UserID}
		c := turns[k]
		if c == nil {
			c = &OnCallClash{TurnStart: x.TurnStart, PIC: x.PIC, UserID: *x.UserID, WorkspaceID: x.WorkspaceID}
			turns[k] = c
		}
		c.Days = append(c.Days, x.Day)
		if x.Day < from || (to != "" && x.Day > to) {
			continue
		}
		for _, t := range d.tasks[c.UserID] {
			if t.on(x.Day) && !slices.ContainsFunc(c.Tasks, func(have ClashTask) bool { return have.ID == t.ID }) {
				c.Tasks = append(c.Tasks, t.ClashTask)
			}
		}
	}
	out := []OnCallClash{}
	for _, c := range turns {
		if len(c.Tasks) > 0 {
			out = append(out, *c)
		}
	}
	slices.SortFunc(out, func(a, b OnCallClash) int {
		return cmp.Or(cmp.Compare(a.TurnStart, b.TurnStart), a.PIC-b.PIC, cmp.Compare(a.Days[0], b.Days[0]))
	})
	return out
}

// OnCallSwaps lists teammates who could take over a turn, best first. turn is
// the start of someone's own turn, as in a clash. A
// non-empty userID limits it to turns that person holds; visible are the
// workspaces the caller can open (nil: all).
func (s *Store) OnCallSwaps(ctx context.Context, now time.Time, userID string, visible []string, turn string, pic int) ([]OnCallSwap, error) {
	d, err := loadOnCall(ctx, s.db, now)
	if err != nil {
		return nil, err
	}
	return findSwaps(d, userID, visible, turn, pic)
}

func findSwaps(d onCallData, userID string, visible []string, turn string, pic int) ([]OnCallSwap, error) {
	known, mayAsk := false, userID == ""
	var team *string                 // the turn's
	held := map[string][]OnCallDay{} // everyone's days
	left := map[string][]string{}    // who has which days of the turn, from today on
	todaysRow, handover := "", d.today
	for i, x := range ownTurns(d.days) {
		if row := d.days[i].TurnStart; x.Day == d.today {
			todaysRow = row
		} else if row == todaysRow {
			handover = max(handover, x.Day) // the last day of today's row
		}
		here := x.TurnStart == turn && x.PIC == pic
		if here {
			known, team = true, x.WorkspaceID
			mayAsk = mayAsk || str(x.UserID) == userID
		}
		if x.UserID == nil {
			continue
		}
		held[*x.UserID] = append(held[*x.UserID], x)
		if here && x.Day >= d.today {
			left[*x.UserID] = append(left[*x.UserID], x.Day)
		}
	}
	if !mayAsk {
		return nil, ErrNotYourTurn
	} else if !known {
		return nil, ErrNotFound
	}
	holder := userID
	if userID == "" {
		holder = d.mainHolder(left)
	}
	mine := left[holder]
	out := []OnCallSwap{}
	if len(mine) == 0 {
		return out, nil
	}

	mates := d.mates(holder, pic, team)
	takes := SwapSpan{TurnStart: turn, PIC: pic, Days: mine}
	for _, p := range mates {
		if d.clashOn(p, mine...) {
			continue
		}
		var best *SwapSpan
		for _, g := range spans(held[p]) {
			if g.TurnStart == turn || g.Days[0] <= handover || g.PIC == 5 || (g.PIC == 4) != (pic == 4) || len(g.Days) < len(mine) {
				continue
			}
			g.Days = g.Days[:len(mine)]
			if best != nil && distance(mine, best.Days) <= distance(mine, g.Days) {
				continue
			}
			if !d.clashOn(holder, g.Days...) && !d.tooClose(held[holder], mine, g) && !d.tooClose(held[p], g.Days, takes) {
				best = &g
			}
		}
		if best != nil {
			out = append(out, OnCallSwap{UserID: p, Takes: takes, Gives: best})
		}
	}
	slices.SortStableFunc(out, func(a, b OnCallSwap) int {
		return distance(mine, a.Gives.Days) - distance(mine, b.Gives.Days)
	})
	if len(out) > 0 {
		return out[:min(len(out), maxSwaps)], nil
	}

	// No whole turn fits both: hand over only the days with important work,
	// without telling of work in workspaces the caller can't open.
	seen := d
	seen.only(visible)
	takes.Days = slices.DeleteFunc(slices.Clone(mine), func(day string) bool { return !seen.clashOn(holder, day) })
	if len(takes.Days) == 0 {
		return out, nil
	}
	for _, p := range mates {
		if len(out) < maxSwaps && !d.clashOn(p, takes.Days...) && !d.tooClose(held[p], nil, takes) {
			out = append(out, OnCallSwap{UserID: p, Takes: takes})
		}
	}
	return out, nil
}

// OnCallFree lists who could do a task instead of someone who is on call then:
// teammates who are not on call on its days and have no other hourly task at
// that time. Who is furthest from their own turn comes first. It is empty if
// the person isn't on call, or only as PIC5. Like the swaps, it leaves people
// out without saying why.
func (s *Store) OnCallFree(ctx context.Context, now time.Time, userID string, start, end time.Time, taskID string) ([]string, error) {
	if end.Before(start) {
		return nil, invalid("The end must be after the start")
	}
	d, err := loadOnCall(ctx, s.db, now)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `
		SELECT DISTINCT a.user_id::text
		FROM tasks t JOIN task_assignees a ON a.task_id = t.id
		WHERE t.type = 'hourly' AND t.status NOT IN ('done', 'canceled') AND t.id::text <> $3
		  AND t.start_at < $2 AND t.end_at > $1`, start, end, taskID)
	if err != nil {
		return nil, err
	}
	busy, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	first, last := taskDays(start, end, d.loc)
	return findFree(d, userID, first, last, busy), nil
}

func findFree(d onCallData, userID, first, last string, busy []string) []string {
	var duty *OnCallDay
	away := map[string]int{} // days between the task and someone's nearest day on call
	for _, x := range d.days {
		if x.UserID == nil {
			continue
		}
		n := max(daysFrom(last, x.Day), daysFrom(x.Day, first), 0)
		if have, ok := away[*x.UserID]; !ok || n < have {
			away[*x.UserID] = n
		}
		if n == 0 && *x.UserID == userID && x.PIC < 5 && duty == nil {
			duty = &x
		}
	}
	out := []string{}
	if duty == nil {
		return out
	}
	for _, p := range d.mates(userID, duty.PIC, duty.WorkspaceID) {
		if n, ok := away[p]; !ok {
			away[p] = math.MaxInt // never on call
		} else if n == 0 {
			continue
		}
		if !slices.Contains(busy, p) {
			out = append(out, p)
		}
	}
	slices.SortStableFunc(out, func(a, b string) int { return cmp.Compare(away[b], away[a]) })
	return out
}

// mainHolder picks whose days to trade when a turn is split: a person with a
// clash first, then whoever has most of it.
func (d onCallData) mainHolder(left map[string][]string) string {
	best := ""
	for u, days := range left {
		a, b := d.clashOn(u, days...), d.clashOn(best, left[best]...)
		if best == "" || (a && !b) || (a == b && cmp.Or(len(left[best])-len(days), cmp.Compare(u, best)) < 0) {
			best = u
		}
	}
	return best
}

// mates are the people who can take over a holder's place: the active members
// of the same list. A holder who is in no list any more has the turn's team.
func (d onCallData) mates(holder string, pic int, team *string) []string {
	list := d.settings.PIC4
	if pic != 4 {
		if now := d.settings.teamOf(holder); now != nil {
			team = now
		}
		list = nil
		for _, t := range d.settings.Teams {
			if t.WorkspaceID == str(team) {
				list = t.Members
			}
		}
	}
	var out []string
	for _, m := range list {
		if u := d.users[m.UserID]; m.Active && m.UserID != holder && u.Active && u.DeletedAt == nil {
			out = append(out, m.UserID)
		}
	}
	return out
}

// tooClose reports whether taking a span puts someone in two places on a day
// or too close to another of their turns, once they gave some days away.
// The minimum counts between two different places of PIC1 to PIC3. In the same
// place, and with PIC4, only days in a row are too close.
func (d onCallData) tooClose(held []OnCallDay, given []string, span SwapSpan) bool {
	for _, x := range held {
		if slices.Contains(given, x.Day) {
			continue
		}
		gap := 1
		if x.PIC < 4 && span.PIC < 4 && x.PIC != span.PIC {
			gap = d.settings.rest()
		} else if x.PIC == 5 {
			gap = 0
		}
		for _, day := range span.Days {
			if distance([]string{day}, []string{x.Day}) <= gap {
				return true
			}
		}
	}
	return false
}

// spans groups one person's days into turns.
func spans(held []OnCallDay) []SwapSpan {
	var out []SwapSpan
	for _, x := range held {
		i := slices.IndexFunc(out, func(s SwapSpan) bool { return s.TurnStart == x.TurnStart && s.PIC == x.PIC })
		if i < 0 {
			i = len(out)
			out = append(out, SwapSpan{TurnStart: x.TurnStart, PIC: x.PIC})
		}
		out[i].Days = append(out[i].Days, x.Day)
	}
	return out
}

// distance is how many days apart two spans start.
func distance(a, b []string) int {
	n := daysFrom(a[0], b[0])
	return max(n, -n)
}
