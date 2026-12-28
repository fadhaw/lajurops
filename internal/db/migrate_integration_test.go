package db

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Several replicas starting at once against an empty database: each
// migration runs once and every replica starts.
func TestMigrateConcurrently(t *testing.T) {
	url := os.Getenv("PLANNER_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("PLANNER_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	name := fmt.Sprintf("lajurops_migrate_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, `CREATE DATABASE `+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Exec(ctx, `DROP DATABASE IF EXISTS `+name+` WITH (FORCE)`) })
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Database = name

	const replicas = 5
	var wg sync.WaitGroup
	errs := make([]error, replicas)
	for i := range replicas {
		wg.Add(1)
		go func() {
			defer wg.Done()
			pool, err := pgxpool.NewWithConfig(ctx, cfg.Copy())
			if err != nil {
				errs[i] = err
				return
			}
			defer pool.Close()
			errs[i] = Migrate(ctx, pool)
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("replica %d: %v", i, err)
		}
	}
	files, _ := fs.Glob(migrations, "migrations/*.sql")
	pool, _ := pgxpool.NewWithConfig(ctx, cfg.Copy())
	defer pool.Close()
	var applied int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM schema_migrations`).Scan(&applied); err != nil || applied != len(files) {
		t.Errorf("applied %d migrations (%v), want %d", applied, err, len(files))
	}
}

// Upgrading a database that already holds bad dates and time zones.
func TestMigrateCleansBadDates(t *testing.T) {
	url := os.Getenv("PLANNER_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("PLANNER_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	name := fmt.Sprintf("lajurops_clean_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, `CREATE DATABASE `+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Exec(ctx, `DROP DATABASE IF EXISTS `+name+` WITH (FORCE)`) })
	cfg, _ := pgxpool.ParseConfig(url)
	cfg.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	// The schema as of 020, with what an older version let in.
	exec(`CREATE TABLE schema_migrations (version text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`)
	names, _ := fs.Glob(migrations, "migrations/0[01]*.sql")
	names = append(names, "migrations/020_rescheduled_canceled.sql")
	for _, n := range names {
		sql, err := migrations.ReadFile(n)
		if err != nil {
			t.Fatal(err)
		}
		exec(string(sql))
		exec(`INSERT INTO schema_migrations (version) VALUES ('` + n + `')`)
	}
	exec(`INSERT INTO users (keycloak_sub, username) VALUES ('u', 'u'), ('v', 'v')`)
	exec(`INSERT INTO notification_settings (user_id, tz) SELECT id, CASE username WHEN 'u' THEN 'Local' ELSE 'Asia/Jakarta' END FROM users`)
	exec(`INSERT INTO workspaces (key, name) VALUES ('WW', 'w')`)
	exec(`INSERT INTO tasks (workspace_id, number, title, type, start_at, end_at)
		SELECT id, 1, 'bad', 'hourly', timestamptz '2026-01-01Z', timestamptz '9999-12-31 23:00-10' FROM workspaces UNION ALL
		SELECT id, 2, 'good', 'hourly', timestamptz '2026-01-01Z', timestamptz '2026-01-02Z' FROM workspaces`)
	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var got string
	if err := pool.QueryRow(ctx, `SELECT string_agg(title || ':' || coalesce(to_char(start_at AT TIME ZONE 'UTC', 'YYYY-MM-DD'), '-') || ':' || coalesce(to_char(end_at AT TIME ZONE 'UTC', 'YYYY-MM-DD'), '-'), ' ' ORDER BY number)
		|| ' ' || (SELECT string_agg(tz, ',' ORDER BY tz) FROM notification_settings) FROM tasks`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if want := "bad:2026-01-01:- good:2026-01-01:2026-01-02 ,Asia/Jakarta"; got != want {
		t.Errorf("after the upgrade: %q, want %q", got, want)
	}
}
