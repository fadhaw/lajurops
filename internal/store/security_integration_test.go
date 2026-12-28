package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestDatesInRange(t *testing.T) {
	st, pool := testStore(t)
	ctx := context.Background()
	suffix := fmt.Sprint(time.Now().UnixNano())
	ws, err := st.CreateWorkspace(ctx, WorkspaceInput{Key: "DR" + suffix[len(suffix)-6:], Name: "dates"}, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM workspaces WHERE key LIKE 'D_' || $1`, suffix[len(suffix)-6:]) })
	refused := func(what string, err error) {
		t.Helper()
		if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "1900 and 2199") {
			t.Errorf("%s: %v, want a date range error", what, err)
		}
	}
	for _, s := range []string{"9999-12-31T23:00:00-10:00", "2200-01-01T00:00:00Z", "1899-12-31T23:59:59Z", "0001-01-01T00:00:00Z"} {
		at, _ := time.Parse(time.RFC3339, s)
		_, err := st.CreateTask(ctx, TaskInput{WorkspaceID: ws.ID, Title: "x", StartAt: &at}, "")
		refused("create "+s, err)
	}
	ok := time.Date(2199, 12, 31, 23, 0, 0, 0, time.UTC)
	task, err := st.CreateTask(ctx, TaskInput{WorkspaceID: ws.ID, Title: "x", Type: "hourly", StartAt: &ok, EndAt: &ok}, "")
	if err != nil {
		t.Fatalf("the last allowed day: %v", err)
	}
	bad := json.RawMessage(`"9999-12-31T23:00:00-10:00"`)
	_, err = st.UpdateTask(ctx, task.ID, map[string]json.RawMessage{"end_at": bad})
	refused("update", err)
	sec, err := st.AddRunbookSection(ctx, task.ID, "s")
	if err != nil {
		t.Fatal(err)
	}
	title := "step"
	_, err = st.AddRunbookStep(ctx, sec.ID, RunbookStepInput{Title: &title, StartAt: bad})
	refused("runbook step", err)
	step, err := st.AddRunbookStep(ctx, sec.ID, RunbookStepInput{Title: &title})
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.MakeStepTask(ctx, step.ID, "", StepTaskInput{Day: "9999-12-31"})
	refused("step task", err)
	// The database refuses whatever finds another way in.
	_, err = pool.Exec(ctx, `UPDATE tasks SET start_at = '9999-12-31Z', end_at = NULL WHERE id = $1`, task.ID)
	refused("SQL", mapConstraintErr(err))

	doc, err := st.ExportWorkspaceData(ctx, ws.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	far, _ := time.Parse(time.RFC3339, "9999-12-31T23:00:00-10:00")
	opt := ImportOptions{Key: "DS" + suffix[len(suffix)-6:], DryRun: true}
	good := doc.Tasks[0]
	for name, change := range map[string]func(*ExportTask){
		"start": func(x *ExportTask) { x.StartAt, x.EndAt = &far, nil }, "created": func(x *ExportTask) { x.CreatedAt = far },
		"updated": func(x *ExportTask) { x.UpdatedAt = far }, "completed": func(x *ExportTask) { x.CompletedAt = &far },
	} {
		change(&doc.Tasks[0])
		_, err = st.ImportWorkspaceData(ctx, doc, opt)
		refused("import "+name, err)
		doc.Tasks[0] = good
	}
	doc.Comments = []ExportComment{{Task: good.Ref, Body: "x", CreatedAt: far}}
	_, err = st.ImportWorkspaceData(ctx, doc, opt)
	refused("import comment", err)
}

// Checking who may see a mention must not hold a connection while it waits
// for another: with one connection in all, that never finishes.
func TestMentionsUseOneConnection(t *testing.T) {
	st, _ := testStore(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cfg, err := pgxpool.ParseConfig(os.Getenv("PLANNER_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	one := New(pool)
	suffix := fmt.Sprint(time.Now().UnixNano())
	author, _ := st.UpsertUser(ctx, "itest-ma-"+suffix, "ma"+suffix, "", "")
	named, _ := st.UpsertUser(ctx, "itest-mn-"+suffix, "mn"+suffix, "", "")
	ws, err := st.CreateWorkspace(ctx, WorkspaceInput{Key: "MC" + suffix[len(suffix)-6:], Name: "m"}, author.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		st.DeleteWorkspace(context.Background(), ws.ID)
		st.db.Exec(context.Background(), `DELETE FROM users WHERE keycloak_sub LIKE $1`, "itest-m_-"+suffix)
	}()
	task, err := st.CreateTask(ctx, TaskInput{WorkspaceID: ws.ID, Title: "x"}, author.ID)
	if err != nil {
		t.Fatal(err)
	}
	c, err := st.CreateComment(ctx, task.ID, author.ID, "hi @mn"+suffix)
	if err != nil {
		t.Fatal(err)
	}
	one.NotifyComment(ctx, c, func(id, _ string) bool { one.UserIsAdmin(ctx, id); return true })
	if ctx.Err() != nil {
		t.Fatal("the mention check waited for a second connection")
	}
	if n, _ := st.UnreadNotifications(ctx, named.ID, nil); n != 1 {
		t.Errorf("the mentioned person has %d notifications, want 1", n)
	}
}

func TestSearchLimits(t *testing.T) {
	st, _ := testStore(t)
	ctx := context.Background()
	if _, err := st.Search(ctx, SearchQuery{Text: strings.Repeat("ab ", 100)}); !errors.Is(err, ErrInvalid) {
		t.Errorf("300 characters: %v, want invalid", err)
	}
	if _, err := st.Search(ctx, SearchQuery{Text: strings.Repeat("ab ", 60)}); err != nil {
		t.Errorf("60 words: %v", err)
	}
	if n := len(parseSearch(strings.Repeat("ab ", 60), time.Now(), time.UTC).words); n != maxSearchWords {
		t.Errorf("%d words searched, want %d", n, maxSearchWords)
	}
}

func TestTimeZonesPostgresKnows(t *testing.T) {
	st, pool := testStore(t)
	ctx := context.Background()
	suffix := fmt.Sprint(time.Now().UnixNano())
	u, err := st.UpsertUser(ctx, "itest-tz-"+suffix, "tz"+suffix, "", "")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, u.ID)
	saved := func() string {
		ns, err := st.GetNotificationSettings(ctx, u.ID)
		if err != nil {
			t.Fatal(err)
		}
		return ns.TZ
	}
	set := NotificationSettings{HourlyLead: 15, StepLead: 10, TZ: "Local"}
	if err := st.SaveNotificationSettings(ctx, u.ID, set); !errors.Is(err, ErrInvalid) {
		t.Errorf("saving Local: %v, want invalid", err)
	}
	st.RememberTimeZone(ctx, u.ID, "Local")
	if tz := saved(); tz != "" {
		t.Errorf("remembered %q", tz)
	}
	st.RememberTimeZone(ctx, u.ID, "Asia/Jakarta")
	if tz := saved(); tz != "Asia/Jakarta" {
		t.Errorf("remembered %q, want Asia/Jakarta", tz)
	}
	// One that got in anyway doesn't stop reminders: it is cleared.
	pool.Exec(ctx, `UPDATE notification_settings SET tz = 'Local' WHERE user_id = $1`, u.ID)
	owner := u.ID
	ws, err := st.CreateWorkspace(ctx, WorkspaceInput{Key: "TZ" + suffix[len(suffix)-6:], Name: "tz"}, owner)
	if err != nil {
		t.Fatal(err)
	}
	defer st.DeleteWorkspace(ctx, ws.ID)
	hourly, err := st.CreateTask(ctx, TaskInput{WorkspaceID: ws.ID, Title: "h", Type: "hourly", AssigneeIDs: []string{owner}}, owner)
	if err != nil {
		t.Fatal(err)
	}
	sec, _ := st.AddRunbookSection(ctx, hourly.ID, "s")
	title := "due today"
	step, err := st.AddRunbookStep(ctx, sec.ID, RunbookStepInput{Title: &title})
	if err != nil {
		t.Fatal(err)
	}
	noon := time.Now().UTC().Truncate(24 * time.Hour).Add(12 * time.Hour)
	if _, err := st.MakeStepTask(ctx, step.ID, owner, StepTaskInput{Day: noon.Format(time.DateOnly)}); err != nil {
		t.Fatal(err)
	}
	st.NewReminders().Tick(ctx, noon)
	if tz := saved(); tz != "" {
		t.Errorf("the unknown zone is still %q", tz)
	}
	var n int
	pool.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE user_id = $1 AND type = 'step_task_due'`, owner).Scan(&n)
	if n != 1 {
		t.Errorf("%d reminders, want 1", n)
	}
}
