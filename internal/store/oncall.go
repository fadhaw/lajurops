package store

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// The bureau's on-call schedule (docs/design/oncall.md). Days are
// 'yyyy-MM-dd' strings in the bureau's time zone, so they compare and sort as
// text. The JSON shapes are the types in web/src/lib/oncall.ts.

// ErrNotYourTurn: a member asked about a turn someone else holds.
var ErrNotYourTurn = errors.New("not your turn")

// OnCallDay is who holds one place (PIC1 to PIC5) on one day.
type OnCallDay struct {
	Day         string  `json:"day"`
	PIC         int     `json:"pic"`
	WorkspaceID *string `json:"workspace_id"`
	TurnStart   string  `json:"turn_start"`
	PlannedID   *string `json:"planned_id"`
	UserID      *string `json:"user_id"`
	ChangedBy   *string `json:"changed_by"`
}

type OnCallSchedule struct {
	Today      string           `json:"today"`
	Configured bool             `json:"configured"`
	TZ         string           `json:"tz"`
	Source     string           `json:"source"`
	PastedAt   *time.Time       `json:"pasted_at"`
	PastedBy   *string          `json:"pasted_by"`
	Teams      []OnCallTeamName `json:"teams"`
	Days       []OnCallDay      `json:"days"`
}

type OnCallTeamName struct {
	WorkspaceID string `json:"workspace_id"`
	Name        string `json:"name"`
}

type OnCallMember struct {
	UserID string `json:"user_id"`
	Active bool   `json:"active"`
}

type OnCallTeam struct {
	OnCallTeamName
	Members []OnCallMember `json:"members"`
}

type OnCallSettings struct {
	Configured bool           `json:"configured"`
	Source     string         `json:"source"`
	TZ         string         `json:"tz"`
	TurnDays   int            `json:"turn_days"`
	MinRest    int            `json:"min_rest"`
	Teams      []OnCallTeam   `json:"teams"`
	PIC4       []OnCallMember `json:"pic4"`
	PIC5ID     *string        `json:"pic5_id"`
	// Suggested maps every workspace to its editors, for starting a team's
	// list; nil for non-admins.
	Suggested map[string][]string `json:"suggested"`

	pastedAt *time.Time
	pastedBy *string
}

type OnCallSettingsInput struct {
	Source   string `json:"source"`
	TZ       string `json:"tz"`
	TurnDays int    `json:"turn_days"`
	MinRest  int    `json:"min_rest"`
	Teams    []struct {
		WorkspaceID string         `json:"workspace_id"`
		Members     []OnCallMember `json:"members"`
	} `json:"teams"`
	PIC4   []OnCallMember `json:"pic4"`
	PIC5ID *string        `json:"pic5_id"`
}

// teamOf returns the workspace whose list the person is in, or nil.
func (st OnCallSettings) teamOf(userID string) *string {
	for _, t := range st.Teams {
		if hasMember(t.Members, userID) {
			return &t.WorkspaceID
		}
	}
	return nil
}

// rest is the fewest free days before someone comes back in another of PIC1 to
// PIC3; directly after each other is always too close. In the same place there
// is no minimum.
func (st OnCallSettings) rest() int { return max(st.MinRest, 1) }

func hasMember(list []OnCallMember, userID string) bool {
	return slices.ContainsFunc(list, func(m OnCallMember) bool { return m.UserID == userID })
}

// --- days ---

// ParseOnCallDay checks a day from a request.
func ParseOnCallDay(day string) error {
	if t, err := time.Parse(time.DateOnly, day); err != nil || t.Year() < 2000 || t.Year() > 2199 {
		return invalid(strconv.Quote(day) + " is not a day like 2026-12-07")
	}
	return nil
}

func dayTime(day string) time.Time {
	t, _ := time.Parse(time.DateOnly, day)
	return t
}

func addDays(day string, n int) string {
	return dayTime(day).AddDate(0, 0, n).Format(time.DateOnly)
}

// daysFrom is how many days b is after a.
func daysFrom(a, b string) int { return int(dayTime(b).Sub(dayTime(a)).Hours() / 24) }

// showDay is a day in a message: "Tue, Dec 8".
func showDay(day string) string { return dayTime(day).Format("Mon, Jan 2") }

// str is the text p points to, "" for nil.
func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// fullName is the display name, or the username without one.
func fullName(u User) string {
	if u.DisplayName != "" {
		return u.DisplayName
	}
	return u.Username
}

// --- loading ---

// onCallDB is the pool, or a transaction while saving.
type onCallDB interface {
	querier
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// onCallData is what the import check, clashes and swaps work on.
type onCallData struct {
	today    string
	loc      *time.Location
	settings OnCallSettings
	days     []OnCallDay // by day, then PIC
	users    map[string]User
	tasks    map[string][]importantTask // by owner, from today on
}

func loadOnCallSettings(ctx context.Context, q onCallDB) (OnCallSettings, error) {
	st := OnCallSettings{Source: "excel", TZ: "Asia/Jakarta", TurnDays: 3, MinRest: 7, Teams: []OnCallTeam{}, PIC4: []OnCallMember{}}
	err := q.QueryRow(ctx, `SELECT source, tz, turn_days, min_rest, pic5_id::text, pasted_at, pasted_by::text FROM oncall_settings`).
		Scan(&st.Source, &st.TZ, &st.TurnDays, &st.MinRest, &st.PIC5ID, &st.pastedAt, &st.pastedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return st, nil
	} else if err != nil {
		return st, err
	}
	st.Configured = true

	rows, err := q.Query(ctx, `
		SELECT t.workspace_id::text, w.name FROM oncall_teams t JOIN workspaces w ON w.id = t.workspace_id ORDER BY t.position`)
	if err != nil {
		return st, err
	}
	for rows.Next() {
		t := OnCallTeam{Members: []OnCallMember{}}
		if err := rows.Scan(&t.WorkspaceID, &t.Name); err != nil {
			rows.Close()
			return st, err
		}
		st.Teams = append(st.Teams, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return st, err
	}

	rows, err = q.Query(ctx, `SELECT user_id::text, workspace_id::text, active FROM oncall_members ORDER BY position`)
	if err != nil {
		return st, err
	}
	defer rows.Close()
	for rows.Next() {
		var m OnCallMember
		var ws *string
		if err := rows.Scan(&m.UserID, &ws, &m.Active); err != nil {
			return st, err
		}
		if ws == nil {
			st.PIC4 = append(st.PIC4, m)
			continue
		}
		i := slices.IndexFunc(st.Teams, func(t OnCallTeam) bool { return t.WorkspaceID == *ws })
		if i >= 0 {
			st.Teams[i].Members = append(st.Teams[i].Members, m)
		}
	}
	return st, rows.Err()
}

// loadOnCallDays reads the schedule; from and to are inclusive, "" for no limit.
func loadOnCallDays(ctx context.Context, q onCallDB, from, to string) ([]OnCallDay, error) {
	rows, err := q.Query(ctx, `
		SELECT day::text, pic, workspace_id::text, turn_start::text, planned_id::text, user_id::text, changed_by::text
		FROM oncall_days
		WHERE day BETWEEN coalesce(nullif($1, '')::date, '-infinity') AND coalesce(nullif($2, '')::date, 'infinity')
		ORDER BY oncall_days.day, pic`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []OnCallDay{}
	for rows.Next() {
		var d OnCallDay
		if err := rows.Scan(&d.Day, &d.PIC, &d.WorkspaceID, &d.TurnStart, &d.PlannedID, &d.UserID, &d.ChangedBy); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func loadUsers(ctx context.Context, q onCallDB) (map[string]User, error) {
	rows, err := q.Query(ctx, `SELECT `+userCols+` FROM users`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out[u.ID] = u
	}
	return out, rows.Err()
}

// onCallToday is the current day in the bureau's time zone (UTC until on-call
// is set up).
func onCallToday(st OnCallSettings, now time.Time) (string, *time.Location, error) {
	loc := time.UTC
	if st.Configured {
		var err error
		if loc, err = time.LoadLocation(st.TZ); err != nil {
			return "", nil, err
		}
	}
	return now.In(loc).Format(time.DateOnly), loc, nil
}

func loadOnCall(ctx context.Context, q onCallDB, now time.Time) (d onCallData, err error) {
	if d.settings, err = loadOnCallSettings(ctx, q); err != nil {
		return d, err
	}
	if d.today, d.loc, err = onCallToday(d.settings, now); err != nil {
		return d, err
	}
	if d.days, err = loadOnCallDays(ctx, q, "", ""); err != nil {
		return d, err
	}
	if d.users, err = loadUsers(ctx, q); err != nil {
		return d, err
	}
	d.tasks, err = loadImportantTasks(ctx, q, d.today, d.loc)
	return d, err
}

// lockOnCall makes changes to the schedule and its settings wait for each other.
func lockOnCall(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('oncall'))`)
	return err
}

// OnCallSchedule returns the days between from and to (inclusive, "" for no limit).
func (s *Store) OnCallSchedule(ctx context.Context, now time.Time, from, to string) (OnCallSchedule, error) {
	st, err := loadOnCallSettings(ctx, s.db)
	if err != nil {
		return OnCallSchedule{}, err
	}
	out := OnCallSchedule{Configured: st.Configured, TZ: st.TZ, Source: st.Source, PastedAt: st.pastedAt, PastedBy: st.pastedBy, Teams: []OnCallTeamName{}}
	for _, t := range st.Teams {
		out.Teams = append(out.Teams, t.OnCallTeamName)
	}
	if out.Today, _, err = onCallToday(st, now); err != nil {
		return out, err
	}
	out.Days, err = loadOnCallDays(ctx, s.db, from, to)
	return out, err
}

// --- settings ---

// OnCallSettings returns the settings; suggest adds each workspace's editors.
func (s *Store) OnCallSettings(ctx context.Context, suggest bool) (OnCallSettings, error) {
	st, err := loadOnCallSettings(ctx, s.db)
	if err != nil || !suggest {
		return st, err
	}
	rows, err := s.db.Query(ctx, `
		SELECT w.id::text, coalesce(array_agg(u.id::text ORDER BY lower(coalesce(nullif(u.display_name, ''), u.username)))
		                            FILTER (WHERE u.id IS NOT NULL), '{}')
		FROM workspaces w
		LEFT JOIN workspace_members m ON m.workspace_id = w.id AND m.role = 'editor'
		LEFT JOIN users u ON u.id = m.user_id AND u.active AND u.deleted_at IS NULL
		GROUP BY w.id`)
	if err != nil {
		return st, err
	}
	defer rows.Close()
	st.Suggested = map[string][]string{}
	for rows.Next() {
		var ws string
		var editors []string
		if err := rows.Scan(&ws, &editors); err != nil {
			return st, err
		}
		st.Suggested[ws] = editors
	}
	return st, rows.Err()
}

// checkOnCallSettings validates new settings; old are the current ones, whose
// people may stay even when their account is disabled or deleted.
func checkOnCallSettings(in OnCallSettingsInput, old OnCallSettings, users map[string]User, workspaces map[string]bool) error {
	switch {
	case in.Source == "app":
		return invalid("Making the schedule in LajurOps is not available yet")
	case in.Source != "excel":
		return invalid("Choose where the schedule is made")
	case in.TurnDays < 1 || in.TurnDays > 14:
		return invalid("Days per turn must be 1 to 14")
	case in.MinRest < 0 || in.MinRest > 30:
		return invalid("Free days between two turns must be 0 to 30")
	}
	if _, err := time.LoadLocation(in.TZ); err != nil || in.TZ == "" || in.TZ == "Local" {
		return invalid("Unknown time zone " + strconv.Quote(in.TZ))
	}
	teams := map[string]bool{}
	for _, t := range in.Teams {
		if !workspaces[t.WorkspaceID] {
			return invalid("One of the teams is not a workspace")
		}
		teams[t.WorkspaceID] = true
	}
	if len(in.Teams) != 3 || len(teams) != 3 {
		return invalid("Choose three different workspaces as teams")
	}

	listed := map[string]bool{}
	add := func(id string) error {
		u, ok := users[id]
		if !ok {
			return invalid("One of the people doesn't exist")
		}
		if listed[id] {
			return invalid(fullName(u) + " can only be in one list")
		}
		listed[id] = true
		had := old.teamOf(id) != nil || hasMember(old.PIC4, id) || str(old.PIC5ID) == id
		if !had && (!u.Active || u.DeletedAt != nil) {
			return invalid(fullName(u) + " no longer has an active account")
		}
		return nil
	}
	lists := [][]OnCallMember{in.PIC4}
	for _, t := range in.Teams {
		lists = append(lists, t.Members)
	}
	for _, l := range lists {
		for _, m := range l {
			if err := add(m.UserID); err != nil {
				return err
			}
		}
	}
	if in.PIC5ID != nil {
		return add(*in.PIC5ID)
	}
	return nil
}

// SaveOnCallSettings replaces the settings and all lists. The schedule itself
// stays as it is.
func (s *Store) SaveOnCallSettings(ctx context.Context, in OnCallSettingsInput) (OnCallSettings, error) {
	fail := func(err error) (OnCallSettings, error) { return OnCallSettings{}, err }
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return fail(err)
	}
	defer tx.Rollback(ctx)
	if err := lockOnCall(ctx, tx); err != nil {
		return fail(err)
	}
	old, err := loadOnCallSettings(ctx, tx)
	if err != nil {
		return fail(err)
	}
	users, err := loadUsers(ctx, tx)
	if err != nil {
		return fail(err)
	}
	var ids []string
	if err := tx.QueryRow(ctx, `SELECT coalesce(array_agg(id::text), '{}') FROM workspaces`).Scan(&ids); err != nil {
		return fail(err)
	}
	if err := checkOnCallSettings(in, old, users, set(ids...)); err != nil {
		return fail(err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO oncall_settings (tz, turn_days, min_rest, pic5_id, source) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (only_row) DO UPDATE SET tz = EXCLUDED.tz, turn_days = EXCLUDED.turn_days, min_rest = EXCLUDED.min_rest,
		    pic5_id = EXCLUDED.pic5_id, source = EXCLUDED.source`,
		in.TZ, in.TurnDays, in.MinRest, in.PIC5ID, in.Source); err != nil {
		return fail(mapConstraintErr(err))
	}
	for _, q := range []string{`DELETE FROM oncall_members`, `DELETE FROM oncall_teams`} {
		if _, err := tx.Exec(ctx, q); err != nil {
			return fail(err)
		}
	}
	addMembers := func(ws *string, list []OnCallMember) error {
		for i, m := range list {
			if _, err := tx.Exec(ctx, `INSERT INTO oncall_members (user_id, workspace_id, position, active) VALUES ($1, $2, $3, $4)`,
				m.UserID, ws, i, m.Active); err != nil {
				return mapConstraintErr(err)
			}
		}
		return nil
	}
	for i, t := range in.Teams {
		if _, err := tx.Exec(ctx, `INSERT INTO oncall_teams (workspace_id, position) VALUES ($1, $2)`, t.WorkspaceID, i); err != nil {
			return fail(mapConstraintErr(err))
		}
		if err := addMembers(&t.WorkspaceID, t.Members); err != nil {
			return fail(err)
		}
	}
	if err := addMembers(nil, in.PIC4); err != nil {
		return fail(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fail(err)
	}
	return s.OnCallSettings(ctx, true)
}

// inOnCallRotation reports whether err is the refusal to delete a workspace
// that is one of the on-call teams.
func inOnCallRotation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503" && pgErr.TableName == "oncall_teams"
}
