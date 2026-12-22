package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// onCallBureau is a bureau in the database: three workspaces with three
// members each, three people for PIC4, and the usual PIC5. There is one
// schedule for the whole database, so the tests need one without on-call.
type onCallBureau struct {
	t     *testing.T
	st    *Store
	pool  *pgxpool.Pool
	now   time.Time // Tue, Dec 8 2026, 00:30 in Jakarta; still the 7th in UTC
	teams []Workspace
	id    map[string]string // a1 … c3, d1 … d3, e, x
}

func newOnCallBureau(t *testing.T) *onCallBureau {
	st, pool := testStore(t)
	ctx := context.Background()
	if set, err := st.OnCallSettings(ctx, false); err != nil {
		t.Fatal(err)
	} else if set.Configured {
		t.Skip("this database already has an on-call schedule")
	}
	b := &onCallBureau{t: t, st: st, pool: pool, now: time.Date(2026, 12, 7, 17, 30, 0, 0, time.UTC), id: map[string]string{}}
	suffix := fmt.Sprint(time.Now().UnixNano())
	t.Cleanup(func() {
		for _, table := range []string{"oncall_days", "oncall_members", "oncall_teams", "oncall_settings"} {
			pool.Exec(ctx, `DELETE FROM `+table)
		}
		for _, w := range b.teams {
			st.DeleteWorkspace(ctx, w.ID)
		}
		pool.Exec(ctx, `DELETE FROM users WHERE keycloak_sub LIKE $1`, "itest-oc-%-"+suffix)
	})
	for _, name := range strings.Fields("a1 a2 a3 b1 b2 b3 c1 c2 c3 d1 d2 d3 e x") {
		u, err := st.UpsertUser(ctx, "itest-oc-"+name+"-"+suffix, name+suffix, "", strings.ToUpper(name)+" Person")
		if err != nil {
			t.Fatal(err)
		}
		b.id[name] = u.ID
	}
	for i := range 3 {
		w, err := st.CreateWorkspace(ctx, WorkspaceInput{Key: fmt.Sprintf("O%c%s", 'A'+i, suffix[len(suffix)-6:]), Name: fmt.Sprintf("Team %c", 'A'+i)}, "")
		if err != nil {
			t.Fatal(err)
		}
		b.teams = append(b.teams, w)
	}
	return b
}

func (b *onCallBureau) settings() OnCallSettingsInput {
	in := OnCallSettingsInput{Source: "excel", TZ: "Asia/Jakarta", TurnDays: 3, MinRest: 2, PIC5ID: ptr(b.id["e"])}
	list := func(team string) (out []OnCallMember) {
		for i := 1; i <= 3; i++ {
			out = append(out, OnCallMember{UserID: b.id[fmt.Sprint(team, i)], Active: true})
		}
		return out
	}
	raw := []map[string]any{}
	for i, w := range b.teams {
		raw = append(raw, map[string]any{"workspace_id": w.ID, "members": list(string(rune('a' + i)))})
	}
	body, _ := json.Marshal(raw)
	json.Unmarshal(body, &in.Teams)
	in.PIC4 = list("d")
	return in
}

func (b *onCallBureau) configure() {
	b.t.Helper()
	if _, err := b.st.SaveOnCallSettings(context.Background(), b.settings()); err != nil {
		b.t.Fatal(err)
	}
}

// row is a pasted row with people by their short names, "" for an empty cell.
func (b *onCallBureau) row(line int, start, end string, people ...string) OnCallImportRow {
	r := importRowOf(line, start, end, people...)
	for i, p := range r.People {
		if p != nil {
			r.People[i] = ptr(b.id[*p])
		}
	}
	return r
}

// paste previews and saves rows as d1.
func (b *onCallBureau) paste(notify bool, rows ...OnCallImportRow) OnCallImportResult {
	b.t.Helper()
	ctx := context.Background()
	in := OnCallImport{Rows: rows, Notify: notify}
	pre, err := b.st.ImportOnCall(ctx, b.now, b.id["d1"], in, true)
	if err != nil {
		b.t.Fatal(err)
	}
	in.Version = pre.Version
	res, err := b.st.ImportOnCall(ctx, b.now, b.id["d1"], in, false)
	if err != nil {
		b.t.Fatal(err)
	}
	if !res.Saved || pre.Saved {
		b.t.Errorf("saved: preview %v, import %v", pre.Saved, res.Saved)
	}
	if len(pre.Rows) != len(res.Rows) || pre.ChangedDays != res.ChangedDays || pre.NotifyCount != res.NotifyCount {
		b.t.Errorf("the preview said %+v, the import %+v", pre, res)
	}
	return res
}

// schedule prints the days as "7: a1 b1 c1 d1 e", one line per day.
func (b *onCallBureau) schedule() string {
	b.t.Helper()
	s, err := b.st.OnCallSchedule(context.Background(), b.now, "", "")
	if err != nil {
		b.t.Fatal(err)
	}
	name := map[string]string{"": "nobody"}
	for k, v := range b.id {
		name[v] = k
	}
	var out []string
	last := ""
	for _, d := range s.Days {
		if d.Day != last {
			out = append(out, d.Day[8:]+":")
			last = d.Day
		}
		out[len(out)-1] += " " + name[str(d.UserID)]
	}
	return strings.Join(out, "\n")
}

func (b *onCallBureau) inbox(name string) []Notification {
	b.t.Helper()
	list, _, err := b.st.Notifications(context.Background(), b.id[name], nil, 100)
	if err != nil {
		b.t.Fatal(err)
	}
	return list
}

func TestOnCallImport(t *testing.T) {
	b := newOnCallBureau(t)
	ctx := context.Background()

	// Before on-call is set up: today is in UTC, and nothing can be imported.
	s, err := b.st.OnCallSchedule(ctx, b.now, "", "")
	if err != nil || s.Configured || s.Today != "2026-12-07" || s.Source != "excel" || s.Days == nil || s.Teams == nil {
		t.Errorf("not set up: %+v, %v", s, err)
	}
	if _, err := b.st.ImportOnCall(ctx, b.now, "", OnCallImport{}, true); err == nil || err.Error() != "Set up on-call first, under Settings" {
		t.Errorf("import before setup: %v", err)
	}
	b.configure()

	first := []OnCallImportRow{
		b.row(1, "2026-12-05", "2026-12-06", "a1", "b1", "c1", "d1", ""),
		b.row(2, "2026-12-07", "2026-12-09", "a2", "b2", "c2", "d2", ""),
		b.row(3, "2026-12-10", "2026-12-12", "a3", "", "c3", "d3", "e"),
	}
	res := b.paste(false, first...)
	want := "05: a1 b1 c1 d1 e\n06: a1 b1 c1 d1 e\n07: a2 b2 c2 d2 e\n08: a2 b2 c2 d2 e\n09: a2 b2 c2 d2 e\n10: a3 c3 d3 e\n11: a3 c3 d3 e\n12: a3 c3 d3 e"
	if got := b.schedule(); got != want {
		t.Errorf("schedule:\n%s\nwant\n%s", got, want)
	}
	if res.ChangedDays != 8 {
		t.Errorf("changed days = %d, want 8", res.ChangedDays)
	}
	if n := len(b.inbox("a2")); n != 0 {
		t.Errorf("%d notifications though notify was off", n)
	}
	s, _ = b.st.OnCallSchedule(ctx, b.now, "2026-12-08", "2026-12-08")
	if s.Today != "2026-12-08" || !s.Configured || len(s.Days) != 5 || len(s.Teams) != 3 || s.PastedAt == nil || !s.PastedAt.Equal(b.now) || str(s.PastedBy) != b.id["d1"] {
		t.Errorf("schedule of one day: %+v", s)
	}
	if d := s.Days[0]; d.PIC != 1 || d.TurnStart != "2026-12-07" || str(d.PlannedID) != b.id["a2"] || str(d.WorkspaceID) != b.teams[0].ID || d.ChangedBy != nil {
		t.Errorf("PIC1 = %+v", d)
	}
	if d := s.Days[3]; d.PIC != 4 || d.WorkspaceID != nil {
		t.Errorf("PIC4 = %+v", d)
	}

	// Again: nothing changes, and nobody is told.
	again := b.paste(true, first...)
	if again.Version != res.Version || again.ChangedDays != 0 || again.NotifyCount != 0 || again.Rows[0].Status != "past" || again.Rows[1].Status != "same" || len(b.inbox("a2")) != 0 {
		t.Errorf("second import = %+v", again)
	}

	// People trade on the same days and across turns; the past stays, and
	// days before the first turn are added.
	res = b.paste(true,
		b.row(1, "2026-12-04", "2026-12-06", "a3", "b3", "c3", "d3", ""),
		b.row(2, "2026-12-07", "2026-12-09", "b2", "a2", "c2", "", ""),
		b.row(3, "2026-12-10", "2026-12-12", "c3", "b1", "a3", "d1", ""))
	want = "04: a3 b3 c3 d3 e\n05: a1 b1 c1 d1 e\n06: a1 b1 c1 d1 e\n07: a2 b2 c2 d2 e\n08: b2 a2 c2 d2 e\n09: b2 a2 c2 d2 e\n10: c3 b1 a3 d1 e\n11: c3 b1 a3 d1 e\n12: c3 b1 a3 d1 e"
	if got := b.schedule(); got != want {
		t.Errorf("after the trades:\n%s\nwant\n%s", got, want)
	}

	// Told: everyone whose days changed from today on, but not d1, who imported.
	days := map[string]int{"a2": 2, "b2": 2, "a3": 3, "c3": 3, "b1": 3, "d3": 3}
	if res.NotifyCount != len(days) {
		t.Errorf("notify_count = %d, want %d", res.NotifyCount, len(days))
	}
	for name := range b.id {
		list := b.inbox(name)
		if days[name] == 0 {
			if len(list) > 0 {
				t.Errorf("%s was told though nothing changed for them", name)
			}
			continue
		}
		if len(list) != 1 || list[0].Type != NotifyOnCallChanged || list[0].Task != nil || str(list[0].ActorID) != b.id["d1"] {
			t.Errorf("notifications of %s = %+v", name, list)
			continue
		}
		var data struct {
			Days      int    `json:"days"`
			NextStart string `json:"next_start"`
			NextEnd   string `json:"next_end"`
			NextPIC   int    `json:"next_pic"`
		}
		json.Unmarshal(list[0].Data, &data)
		next := fmt.Sprint(data.NextStart, " ", data.NextEnd, " ", data.NextPIC)
		wantNext := map[string]string{"a2": "2026-12-08 2026-12-09 2", "a3": "2026-12-10 2026-12-12 3", "d3": "  0"}[name]
		if data.Days != days[name] || (wantNext != "" && next != wantNext) {
			t.Errorf("%s was told %s, want %d days and next %q", name, list[0].Data, days[name], wantNext)
		}
	}

	// The type can be switched off.
	if err := b.st.SaveNotificationSettings(ctx, b.id["a2"], NotificationSettings{Disabled: []string{NotifyOnCallChanged}, HourlyLead: 15, StepLead: 10}); err != nil {
		t.Fatal(err)
	}
	b.paste(true, b.row(1, "2026-12-07", "2026-12-09", "a2", "b2", "", "", ""))
	if n, m := len(b.inbox("a2")), len(b.inbox("b2")); n != 1 || m != 2 {
		t.Errorf("a2 has %d notifications, want 1 (switched off); b2 %d, want 2", n, m)
	}

	// Once their account is gone, the days stay without a person.
	if _, err := b.pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, b.id["b1"]); err != nil {
		t.Fatal(err)
	}
	if got := b.schedule(); !strings.Contains(got, "10: c3 nobody a3 d1 e") {
		t.Errorf("after deleting b1:\n%s", got)
	}
}

func TestOnCallImportAllOrNothing(t *testing.T) {
	b := newOnCallBureau(t)
	ctx := context.Background()
	b.configure()
	b.paste(false, b.row(1, "2026-12-07", "2026-12-09", "a1", "b1", "c1", "d1", ""))
	before := b.schedule()
	pre, err := b.st.ImportOnCall(ctx, b.now, b.id["d1"], OnCallImport{}, true)
	if err != nil || pre.Rows == nil {
		t.Fatalf("empty preview: %+v, %v", pre, err)
	}
	good := b.row(1, "2026-12-10", "2026-12-12", "a2", "b2", "c2", "d2", "")
	initial := func(name string) string {
		i, err := b.st.Initial(ctx, b.id[name])
		if err != nil {
			t.Fatal(err)
		}
		return str(i)
	}
	// Initials nobody else in the test database has.
	var free []string
	for c := 'A'; len(free) < 4; c++ {
		code := "Q" + string(c) + "Q"
		var n int
		b.pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE initial = $1`, code).Scan(&n)
		if n == 0 {
			free = append(free, code)
		}
	}
	if _, err := b.st.SetInitial(ctx, b.id["b1"], &free[0]); err != nil {
		t.Fatal(err)
	}

	for what, c := range map[string]struct {
		in   OnCallImport
		want string
	}{
		"no version":        {OnCallImport{Rows: []OnCallImportRow{good}}, ErrOnCallChanged.Error()},
		"stale version":     {OnCallImport{Rows: []OnCallImportRow{good}, Version: "old"}, ErrOnCallChanged.Error()},
		"no rows":           {OnCallImport{Version: pre.Version}, "There are no rows to import"},
		"a row with errors": {OnCallImport{Rows: []OnCallImportRow{good, b.row(2, "2026-12-14", "2026-12-13", "a1", "", "", "", "")}, Version: pre.Version}, "Row 2: The end date is before the start date."},
		"initials taken":    {OnCallImport{Rows: []OnCallImportRow{good}, Version: pre.Version, Initials: map[string]string{b.id["a1"]: free[1], b.id["a2"]: free[0]}}, free[0] + " is already used by B1 Person"},
		"initials twice":    {OnCallImport{Rows: []OnCallImportRow{good}, Version: pre.Version, Initials: map[string]string{b.id["a1"]: free[1], b.id["a2"]: free[1]}}, free[1] + " is already used by "},
		"initials changed":  {OnCallImport{Rows: []OnCallImportRow{good}, Version: pre.Version, Initials: map[string]string{b.id["b1"]: free[1]}}, "B1 Person already has the initials " + free[0]},
		"bad initials":      {OnCallImport{Rows: []OnCallImportRow{good}, Version: pre.Version, Initials: map[string]string{b.id["a1"]: "ab"}}, badInitial},
		"initials with a row error": {OnCallImport{Rows: []OnCallImportRow{b.row(1, "2026-12-10", "2026-12-12", "a2", "a2", "", "", "")}, Version: pre.Version,
			Initials: map[string]string{b.id["a2"]: free[1]}}, "Row 1: " + free[1] + " is both PIC1 and PIC2."},
	} {
		c.in.Notify = true
		_, err := b.st.ImportOnCall(ctx, b.now, b.id["d1"], c.in, false)
		if err == nil || !strings.HasPrefix(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", what, err, c.want)
		}
		if !errors.Is(err, ErrInvalid) && !errors.Is(err, ErrOnCallChanged) {
			t.Errorf("%s: %T would be a server error", what, err)
		}
		if got := b.schedule(); got != before {
			t.Errorf("%s changed the schedule:\n%s", what, got)
		}
		if initial("a1") != "" || initial("a2") != "" {
			t.Errorf("%s: initials were saved", what)
		}
		if len(b.inbox("a2")) > 0 {
			t.Errorf("%s: a notification was sent", what)
		}
	}

	// Two imports from the same preview: only one is saved.
	in := OnCallImport{Rows: []OnCallImportRow{good}, Version: pre.Version, Initials: map[string]string{b.id["a1"]: free[1], b.id["a2"]: free[2]}}
	errs := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := b.st.ImportOnCall(ctx, b.now, b.id["d1"], in, false)
			errs <- err
		}()
	}
	if a, c := <-errs, <-errs; (a == nil) == (c == nil) || (a != nil && !errors.Is(a, ErrOnCallChanged)) || (c != nil && !errors.Is(c, ErrOnCallChanged)) {
		t.Errorf("two imports at once: %v and %v, want one conflict", a, c)
	}
	if initial("a1") != free[1] || initial("a2") != free[2] {
		t.Errorf("initials after the import: %q, %q", initial("a1"), initial("a2"))
	}

	// Signing in and syncing refresh the name, but keep the initials.
	var sub, username string
	b.pool.QueryRow(ctx, `SELECT keycloak_sub, username FROM users WHERE id = $1`, b.id["a1"]).Scan(&sub, &username)
	if u, err := b.st.UpsertUser(ctx, sub, username, "", "New Name"); err != nil || u.DisplayName != "New Name" || str(u.Initial) != free[1] {
		t.Errorf("after signing in: %+v, %v", u, err)
	}
	if u, err := b.st.SyncUser(ctx, sub, username, "", "New Name", true); err != nil || u.ID != b.id["a1"] || str(u.Initial) != free[1] {
		t.Errorf("after syncing: %+v, %v", u, err)
	}
	if u, err := b.st.SetInitial(ctx, b.id["a1"], nil); err != nil || u.Initial != nil {
		t.Errorf("clearing initials: %+v, %v", u, err)
	}
	// Initials of a deleted account are free for someone else.
	if _, err := b.st.SetInitial(ctx, b.id["a1"], &free[1]); err != nil {
		t.Fatal(err)
	}
	if err := b.st.MarkDeleted(ctx, sub); err != nil {
		t.Fatal(err)
	}
	if u, err := b.st.SetInitial(ctx, b.id["a2"], &free[1]); err != nil || str(u.Initial) != free[1] {
		t.Errorf("initials of a deleted account: %+v, %v", u, err)
	}
}

func TestOnCallClashesFromTasks(t *testing.T) {
	b := newOnCallBureau(t)
	ctx := context.Background()
	b.configure()
	b.paste(false,
		b.row(1, "2026-12-07", "2026-12-09", "a1", "b1", "c1", "d1", ""),
		b.row(2, "2026-12-10", "2026-12-12", "a2", "b2", "c2", "d2", ""),
		b.row(3, "2026-12-13", "2026-12-15", "a3", "b3", "c3", "d3", ""))
	jakarta, _ := time.LoadLocation("Asia/Jakarta")
	at := func(s string) *time.Time {
		x, err := time.ParseInLocation("2006-01-02 15:04", s, jakarta)
		if err != nil {
			t.Fatal(err)
		}
		return &x
	}
	task := func(team int, title, typ, priority, status, start, end string, who ...string) {
		t.Helper()
		in := TaskInput{WorkspaceID: b.teams[team].ID, Title: title, Type: typ, Priority: priority, Status: status, StartAt: at(start), EndAt: at(end)}
		for _, w := range who {
			in.AssigneeIDs = append(in.AssigneeIDs, b.id[w])
		}
		if _, err := b.st.CreateTask(ctx, in, ""); err != nil {
			t.Fatal(title, err)
		}
	}
	task(0, "urgent", "hourly", "urgent", "todo", "2026-12-10 09:00", "2026-12-10 10:00", "a2", "a3", "b2")
	task(0, "past midnight", "hourly", "high", "in_progress", "2026-12-12 23:00", "2026-12-13 01:00", "b3")
	task(0, "until midnight", "hourly", "high", "todo", "2026-12-12 20:00", "2026-12-13 00:00", "c3")
	task(0, "first hour", "hourly", "high", "todo", "2026-12-10 00:00", "2026-12-10 01:00", "c1", "c2") // 17:00 on the 9th in UTC
	task(1, "elsewhere", "hourly", "high", "todo", "2026-12-14 09:00", "2026-12-14 10:00", "a3")
	task(0, "done", "hourly", "high", "done", "2026-12-08 09:00", "2026-12-08 10:00", "a1")
	task(0, "canceled", "hourly", "high", "canceled", "2026-12-08 09:00", "2026-12-08 10:00", "a1")
	task(0, "medium", "hourly", "medium", "todo", "2026-12-08 09:00", "2026-12-08 10:00", "a1")
	task(0, "yesterday", "hourly", "high", "todo", "2026-12-07 09:00", "2026-12-07 10:00", "a1")
	task(0, "usual PIC5", "hourly", "high", "todo", "2026-12-08 09:00", "2026-12-08 10:00", "e")
	task(0, "pic4", "hourly", "high", "todo", "2026-12-11 09:00", "2026-12-11 10:00", "d2")

	clashes := func(user string, visible []string) string {
		t.Helper()
		list, err := b.st.OnCallClashes(ctx, b.now, user, visible, "", "")
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, c := range list {
			for _, x := range c.Tasks {
				out = append(out, fmt.Sprintf("%s/%d %s", c.TurnStart[8:], c.PIC, x.Title))
				if x.Key == "" || x.Priority == "" {
					t.Errorf("incomplete task %+v", x)
				}
			}
		}
		return strings.Join(out, ", ")
	}
	want := "10/1 urgent, 10/2 urgent, 10/3 first hour, 10/4 pic4, 13/1 elsewhere, 13/2 past midnight"
	if got := clashes("", nil); got != want {
		t.Errorf("all clashes = %s\nwant %s", got, want)
	}
	if got := clashes(b.id["a3"], []string{b.teams[0].ID, b.teams[1].ID}); got != "13/1 elsewhere" {
		t.Errorf("a3's clashes = %s", got)
	}
	if got := clashes(b.id["a3"], []string{b.teams[0].ID}); got != "" {
		t.Errorf("a3 sees work in a workspace they can't open: %s", got)
	}

	// Who could do a1's task on the 8th instead: a2 to a4 are not on call then.
	free := func(start, end, taskID string) []string {
		t.Helper()
		list, err := b.st.OnCallFree(ctx, b.now, b.id["a1"], *at(start), *at(end), taskID)
		if err != nil {
			t.Fatal(err)
		}
		return list
	}
	everyone := free("2026-12-08 13:00", "2026-12-08 14:00", "")
	if !slices.Contains(everyone, b.id["a2"]) || !slices.Contains(everyone, b.id["a3"]) || slices.Contains(everyone, b.id["a1"]) || slices.Contains(everyone, b.id["b2"]) {
		t.Errorf("free teammates = %v", everyone)
	}
	in := TaskInput{WorkspaceID: b.teams[1].ID, Title: "busy", Type: "hourly", Priority: "low", StartAt: at("2026-12-08 13:30"), EndAt: at("2026-12-08 15:00"), AssigneeIDs: []string{b.id["a2"]}}
	made, err := b.st.CreateTask(ctx, in, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		start, end, task string
		want             bool
	}{
		{"2026-12-08 13:00", "2026-12-08 14:00", "", false},
		{"2026-12-08 13:00", "2026-12-08 13:30", "", true}, // ends when the other starts
		{"2026-12-08 13:00", "2026-12-08 14:00", made.ID, true},
	} {
		if got := slices.Contains(free(c.start, c.end, c.task), b.id["a2"]); got != c.want {
			t.Errorf("a2 free from %s to %s without %q = %v", c.start, c.end, c.task, got)
		}
	}
	if _, err := b.st.OnCallFree(ctx, b.now, b.id["a1"], *at("2026-12-08 14:00"), *at("2026-12-08 13:00"), ""); err == nil {
		t.Error("an end before the start is accepted")
	}

	// The import warns about the same work.
	pre, err := b.st.ImportOnCall(ctx, b.now, "", OnCallImport{Rows: []OnCallImportRow{b.row(1, "2026-12-13", "2026-12-15", "", "b3", "", "", "")}}, true)
	if err != nil || !strings.Contains(issues(pre.Rows[0].Warnings), "clash/2: B3 has past midnight on Sat, Dec 12, 23:00") {
		t.Errorf("import warnings = %+v, %v", pre.Rows, err)
	}

	// Two days are left of a1's turn; a2 and then a3 can trade two of theirs.
	swaps, err := b.st.OnCallSwaps(ctx, b.now, b.id["a1"], nil, "2026-12-07", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(swaps) != 2 || swaps[0].UserID != b.id["a2"] || swaps[1].UserID != b.id["a3"] ||
		!slices.Equal(swaps[0].Takes.Days, []string{"2026-12-08", "2026-12-09"}) || !slices.Equal(swaps[0].Gives.Days, []string{"2026-12-10", "2026-12-11"}) {
		t.Errorf("swaps = %+v", swaps)
	}
	if _, err := b.st.OnCallSwaps(ctx, b.now, b.id["b1"], nil, "2026-12-07", 1); !errors.Is(err, ErrNotYourTurn) {
		t.Errorf("swaps for someone else's turn: %v", err)
	}
}

func TestOnCallSettingsSave(t *testing.T) {
	b := newOnCallBureau(t)
	ctx := context.Background()
	st, err := b.st.OnCallSettings(ctx, false)
	if err != nil || st.Configured || st.TZ != "Asia/Jakarta" || st.TurnDays != 3 || st.MinRest != 7 || st.Teams == nil || st.PIC4 == nil || st.Suggested != nil {
		t.Errorf("defaults = %+v, %v", st, err)
	}
	if err := b.st.SetMember(ctx, b.teams[0].ID, b.id["a1"], RoleEditor); err != nil {
		t.Fatal(err)
	}
	b.configure()
	b.paste(false, b.row(1, "2026-12-07", "2026-12-09", "a1", "b1", "c1", "d1", ""))
	before := b.schedule()

	// Another order, someone moved between lists, a team replaced.
	in := b.settings()
	in.Teams[0], in.Teams[1] = in.Teams[1], in.Teams[0]
	in.Teams[1].Members = []OnCallMember{{UserID: b.id["a3"], Active: false}, {UserID: b.id["a1"], Active: true}}
	in.PIC4 = append(in.PIC4, OnCallMember{UserID: b.id["a2"], Active: true})
	in.PIC5ID = nil
	st, err = b.st.SaveOnCallSettings(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if st.Teams[0].Name != "Team B" || !slices.Equal(st.Teams[1].Members, in.Teams[1].Members) || !slices.Equal(st.PIC4, in.PIC4) || st.PIC5ID != nil ||
		!slices.Equal(st.Suggested[b.teams[0].ID], []string{b.id["a1"]}) || st.Suggested[b.teams[1].ID] == nil {
		t.Errorf("saved settings = %+v", st)
	}
	if got := b.schedule(); got != before {
		t.Errorf("settings changed the schedule:\n%s", got)
	}
	if s, _ := b.st.OnCallSchedule(ctx, b.now, "", ""); s.PastedAt == nil {
		t.Error("saving the settings forgot the last import")
	}

	// A refused save changes nothing.
	in.PIC4 = append(in.PIC4, OnCallMember{UserID: b.id["a1"], Active: true})
	in.MinRest = 20
	if _, err := b.st.SaveOnCallSettings(ctx, in); !errors.Is(err, ErrInvalid) {
		t.Errorf("a person in two lists: %v", err)
	}
	if now, _ := b.st.OnCallSettings(ctx, true); fmt.Sprintf("%+v", now.Teams) != fmt.Sprintf("%+v", st.Teams) || now.MinRest != st.MinRest || len(now.PIC4) != 4 {
		t.Errorf("a refused save left %+v", now)
	}

	// A team's workspace can't be deleted.
	if err := b.st.DeleteWorkspace(ctx, b.teams[0].ID); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "on-call") {
		t.Errorf("deleting a team's workspace: %v", err)
	}
	if _, err := b.st.GetWorkspace(ctx, b.teams[0].ID); err != nil {
		t.Errorf("the workspace is gone: %v", err)
	}
}

// Everyone gets one reminder for each turn, on the day before it from 09:00
// in the bureau's zone, whatever their own zone is.
func TestOnCallSoonReminder(t *testing.T) {
	b := newOnCallBureau(t)
	b.configure()
	ctx := context.Background()
	b.paste(false,
		b.row(1, "2026-12-08", "2026-12-10", "a1", "b1", "c1", "d1", ""),
		// a2 and d2 stay for the next row too, so that is one turn; b2's last day is c2's.
		b.row(2, "2026-12-11", "2026-12-12", "a2", "b2", "c2", "d2", ""),
		b.row(3, "2026-12-13", "2026-12-14", "a2", "c2", "b2", "d2", ""),
		b.row(4, "2026-12-15", "2026-12-16", "a3", "b3", "c3", "d3", ""))
	// b3 doesn't want it, a3's account is switched off, and a2 lives elsewhere.
	if err := b.st.SaveNotificationSettings(ctx, b.id["b3"], NotificationSettings{Disabled: []string{NotifyOnCallSoon}, HourlyLead: 15, StepLead: 10}); err != nil {
		t.Fatal(err)
	}
	b.st.RememberTimeZone(ctx, b.id["a2"], "America/New_York")
	if _, err := b.pool.Exec(ctx, `UPDATE users SET active = false WHERE id = $1`, b.id["a3"]); err != nil {
		t.Fatal(err)
	}

	got := func() string {
		t.Helper()
		var out []string
		for _, name := range strings.Fields("a1 a2 a3 b1 b2 b3 c1 c2 c3 d1 d2 d3 e") {
			for _, n := range slices.Backward(b.inbox(name)) {
				if n.Type != NotifyOnCallSoon {
					continue
				}
				var d struct {
					Start, End, Row string
					PIC             int
				}
				if err := json.Unmarshal(n.Data, &d); err != nil {
					t.Fatal(err)
				}
				if d.Row != d.Start {
					t.Errorf("%s: the turn of %s starts in row %s", name, d.Start, d.Row)
				}
				out = append(out, fmt.Sprintf("%s %d %s-%s", name, d.PIC, d.Start[8:], d.End[8:]))
			}
		}
		return strings.Join(out, ", ")
	}
	jakarta := time.FixedZone("WIB", 7*3600)
	r := b.st.NewReminders()
	first := "a1 1 08-10, b1 2 08-10, c1 3 08-10, d1 4 08-10, e 5 08-16"
	second := "a1 1 08-10, a2 1 11-14, b1 2 08-10, b2 2 11-12, c1 3 08-10, c2 3 11-12, d1 4 08-10, d2 4 11-14, e 5 08-16"
	third := "a1 1 08-10, a2 1 11-14, b1 2 08-10, b2 2 11-12, b2 3 13-14, c1 3 08-10, c2 3 11-12, c2 2 13-14, d1 4 08-10, d2 4 11-14, e 5 08-16"
	for _, c := range []struct {
		day, hour, minute int
		want              string
	}{
		{7, 8, 59, ""},
		{7, 9, 0, first},
		{7, 9, 1, first}, // not twice
		{7, 23, 59, first},
		{8, 12, 0, first}, // in the middle of a turn
		{10, 8, 59, first},
		{10, 15, 0, second}, // late, after a restart
		{11, 12, 0, second},
		{12, 9, 0, third}, // only those who change places
		{13, 12, 0, third},
	} {
		r.Tick(ctx, time.Date(2026, 12, c.day, c.hour, c.minute, 0, 0, jakarta))
		if s := got(); s != c.want {
			t.Errorf("Dec %d, %02d:%02d:\n got %s\nwant %s", c.day, c.hour, c.minute, s, c.want)
		}
	}

	// b3 switched it off and a3 is inactive; the others of the last turn get it.
	r.Tick(ctx, time.Date(2026, 12, 14, 9, 0, 0, 0, jakarta))
	if s := got(); strings.Contains(s, "a3") || strings.Contains(s, "b3") || !strings.Contains(s, "c3 3 15-16") || !strings.Contains(s, "d3 4 15-16") {
		t.Errorf("last turn: %s", s)
	}
	// An import on the day before: only the new person hears of it.
	before := got()
	b.now = time.Date(2026, 12, 14, 14, 0, 0, 0, jakarta)
	b.paste(false, b.row(1, "2026-12-15", "2026-12-16", "a1", "b3", "c3", "d3", ""))
	r.Tick(ctx, time.Date(2026, 12, 14, 14, 1, 0, 0, jakarta))
	if s, want := got(), strings.Replace(before, "a1 1 08-10", "a1 1 08-10, a1 1 15-16", 1); s != want {
		t.Errorf("after a late import:\n got %s\nwant %s", s, want)
	}
}
