package db

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/abdelrhmansilem/virusai/pgkit"
)

// openBackfillTestDB prefers a fresh database on the configured PostgreSQL
// service. It starts a private cluster only when no configured server answers.
func openBackfillTestDB(t *testing.T) (*DB, string) {
	t.Helper()
	if dsn, _, err := DSN(); err == nil && postgresAdminReachable(dsn) {
		var token [8]byte
		if _, err := rand.Read(token[:]); err != nil {
			t.Fatalf("generate isolated database name: %v", err)
		}
		testDSN := scratchDSN(t, "backfill_"+hex.EncodeToString(token[:]))
		d, err := Open(testDSN)
		if err != nil {
			t.Fatalf("Open isolated database: %v", err)
		}
		t.Cleanup(func() {
			if err := d.Close(); err != nil {
				t.Errorf("close isolated database: %v", err)
			}
		})
		return d, testDSN
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("pick isolated postgres port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if err := ln.Close(); err != nil {
		t.Fatalf("release isolated postgres port: %v", err)
	}

	home := strings.TrimSpace(os.Getenv("VIRUSAI_PG_HOME"))
	if home == "" {
		home = filepath.Join("..", "pgsql") // repository binaries, not the installed app
	}
	dir := t.TempDir()
	cluster, err := pgkit.Start(context.Background(), pgkit.Config{
		Home:     home,
		DataDir:  filepath.Join(dir, "pg"),
		Port:     port,
		Database: "virusai_backfill_test",
	})
	if err != nil {
		t.Fatalf("start isolated postgres on port %d: %v", port, err)
	}
	// Cleanups run LIFO: close the DB before stopping the cluster, and stop the
	// cluster before t.TempDir() removes its data directory.
	t.Cleanup(func() {
		if err := cluster.Stop(); err != nil {
			t.Errorf("stop isolated postgres: %v", err)
		}
	})
	d, err := Open(cluster.DSN())
	if err != nil {
		t.Fatalf("Open isolated database: %v", err)
	}
	t.Cleanup(func() { d.Close() })
	return d, cluster.DSN()
}

// postgresAdminReachable checks for a server without requiring the configured
// test database to exist; Open creates each per-test database from postgres.
func postgresAdminReachable(dsn string) bool {
	u, err := url.Parse(dsn)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return false
	}
	u.Path = "/postgres"
	admin, err := sql.Open("pgx", u.String())
	if err != nil {
		return false
	}
	defer admin.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return admin.PingContext(ctx) == nil
}

// captureBackfillLog records the one log line BackfillProjectTaskLinks writes
// after adopting rows; the no-op path must not write one at all.
func captureBackfillLog(t *testing.T, run func() (int64, error)) (int64, string) {
	t.Helper()
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(prev)
	n, err := run()
	if err != nil {
		t.Fatalf("BackfillProjectTaskLinks: %v", err)
	}
	return n, buf.String()
}

func TestProjectTaskLinkMigrationAndBackfill(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()

	// Migration 0008 was applied by Open on this fresh, isolated database.
	var name string
	if err := d.QueryRowContext(ctx, `SELECT name FROM schema_migrations WHERE version=8`).Scan(&name); err != nil {
		t.Fatalf("migration 0008 not recorded: %v", err)
	}
	if name != "0008_project_task_link.sql" {
		t.Fatalf("migration 0008 name=%q want 0008_project_task_link.sql", name)
	}

	// Column: nullable bigint with a FK to projects that survives project churn.
	var dataType, nullable string
	if err := d.QueryRowContext(ctx, `SELECT data_type, is_nullable FROM information_schema.columns
		WHERE table_schema=current_schema() AND table_name='tasks' AND column_name='project_id'`).Scan(&dataType, &nullable); err != nil {
		t.Fatalf("tasks.project_id missing: %v", err)
	}
	if dataType != "bigint" || nullable != "YES" {
		t.Fatalf("tasks.project_id = (%s, %s), want (bigint, YES)", dataType, nullable)
	}
	var fk string
	if err := d.QueryRowContext(ctx, `SELECT pg_get_constraintdef(oid) FROM pg_constraint
		WHERE conrelid='tasks'::regclass AND contype='f' AND conname='tasks_project_id_fkey'`).Scan(&fk); err != nil {
		t.Fatalf("tasks.project_id FK missing: %v", err)
	}
	if !strings.Contains(fk, "REFERENCES projects(id) ON DELETE SET NULL") {
		t.Fatalf("FK definition=%q, want REFERENCES projects(id) ON DELETE SET NULL", fk)
	}

	// Index: drives the per-project task list without a scan.
	var indexDef string
	if err := d.QueryRowContext(ctx, `SELECT indexdef FROM pg_indexes
		WHERE schemaname=current_schema() AND tablename='tasks' AND indexname='idx_tasks_project'`).Scan(&indexDef); err != nil {
		t.Fatalf("idx_tasks_project missing: %v", err)
	}
	if !strings.Contains(indexDef, "(project_id, created_at DESC)") {
		t.Fatalf("idx_tasks_project definition=%q, want (project_id, created_at DESC)", indexDef)
	}

	// The active project wins over the newer-but-inactive one, proving adoption
	// targets the active context rather than just the most recent project.
	active, err := d.CreateProject("backfill-active", "", "")
	if err != nil {
		t.Fatalf("create active project: %v", err)
	}
	if _, err := d.ActivateProject(active.ID); err != nil {
		t.Fatalf("activate project: %v", err)
	}
	recent, err := d.CreateProject("backfill-recent", "", "")
	if err != nil {
		t.Fatalf("create second project: %v", err)
	}

	// Two legacy orphans, plus one task already bound to the other project.
	orphans := make([]int64, 0, 2)
	for _, label := range []string{"orphan-one", "orphan-two"} {
		task, err := d.CreateTask(label, "legacy goal", nil, 0, 300)
		if err != nil {
			t.Fatalf("create %s: %v", label, err)
		}
		orphans = append(orphans, task.ID)
	}
	bound, err := d.CreateTask("already-bound", "goal", nil, 0, 300)
	if err != nil {
		t.Fatalf("create bound task: %v", err)
	}
	if _, err := d.ExecContext(ctx, `UPDATE tasks SET project_id=$1 WHERE id=$2`, recent.ID, bound.ID); err != nil {
		t.Fatalf("bind task to recent project: %v", err)
	}

	var projectsBefore int
	if err := d.QueryRowContext(ctx, `SELECT count(*) FROM projects`).Scan(&projectsBefore); err != nil {
		t.Fatal(err)
	}

	adopted, logged := captureBackfillLog(t, func() (int64, error) {
		return d.BackfillProjectTaskLinks(ctx)
	})
	if adopted != int64(len(orphans)) {
		t.Fatalf("adopted=%d want %d", adopted, len(orphans))
	}
	wantLine := fmt.Sprintf("backfill adopted %d orphan task(s) into project %d", adopted, active.ID)
	if !strings.Contains(logged, wantLine) {
		t.Fatalf("log=%q, want line containing %q", logged, wantLine)
	}

	for _, id := range orphans {
		var projectID int64
		if err := d.QueryRowContext(ctx, `SELECT project_id FROM tasks WHERE id=$1`, id).Scan(&projectID); err != nil {
			t.Fatalf("read task %d: %v", id, err)
		}
		if projectID != active.ID {
			t.Fatalf("orphan task %d adopted into project %d, want active project %d", id, projectID, active.ID)
		}
	}
	var boundProjectID int64
	if err := d.QueryRowContext(ctx, `SELECT project_id FROM tasks WHERE id=$1`, bound.ID).Scan(&boundProjectID); err != nil {
		t.Fatalf("read bound task: %v", err)
	}
	if boundProjectID != recent.ID {
		t.Fatalf("bound task moved to project %d, want untouched %d", boundProjectID, recent.ID)
	}
	var remaining int
	if err := d.QueryRowContext(ctx, `SELECT count(*) FROM tasks WHERE project_id IS NULL`).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if remaining != 0 {
		t.Fatalf("orphan tasks left after backfill: %d", remaining)
	}

	// Backfill never deletes a project.
	var projectsAfter int
	if err := d.QueryRowContext(ctx, `SELECT count(*) FROM projects`).Scan(&projectsAfter); err != nil {
		t.Fatal(err)
	}
	if projectsAfter != projectsBefore {
		t.Fatalf("projects after=%d, before=%d: backfill deleted a project", projectsAfter, projectsBefore)
	}
	for _, id := range []int64{active.ID, recent.ID} {
		p, err := d.GetProject(id)
		if err != nil || p == nil {
			t.Fatalf("project %d vanished: %+v, %v", id, p, err)
		}
	}

	// A second run is a no-op: zero adoptions and no new log line.
	again, loggedAgain := captureBackfillLog(t, func() (int64, error) {
		return d.BackfillProjectTaskLinks(ctx)
	})
	if again != 0 {
		t.Fatalf("second run adopted=%d, want 0", again)
	}
	if strings.Contains(loggedAgain, "backfill adopted") {
		t.Fatalf("second run logged %q, want no adoption line", loggedAgain)
	}
}

// TestOpenRunsProjectTaskBackfillAndReopenIsNoop proves the startup wiring:
// an orphan task present before an ordinary Open is adopted by that Open, and a
// subsequent Open neither re-adopts nor deletes anything.
func TestOpenRunsProjectTaskBackfillAndReopenIsNoop(t *testing.T) {
	d, dsn := openBackfillTestDB(t)
	ctx := context.Background()

	// A known active project is the adoption target.
	project, err := d.CreateProject("startup-backfill", "", "")
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	if _, err := d.ActivateProject(project.ID); err != nil {
		t.Fatalf("activate project: %v", err)
	}
	orphan, err := d.CreateTask("startup-orphan", "legacy goal", nil, 0, 300)
	if err != nil {
		t.Fatalf("create orphan task: %v", err)
	}
	var projectsBefore int
	if err := d.QueryRowContext(ctx, `SELECT count(*) FROM projects`).Scan(&projectsBefore); err != nil {
		t.Fatal(err)
	}

	// The helper's Open ran before the orphan existed. This ordinary Open must
	// adopt the orphan and log the count.
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(prev)

	d2, err := Open(dsn)
	if err != nil {
		t.Fatalf("Open with orphan present: %v", err)
	}
	defer d2.Close()
	logged := buf.String()
	if !strings.Contains(logged, "backfill: adopted 1 orphan task(s)") {
		t.Fatalf("Open log=%q, want a line reporting 1 adopted task", logged)
	}
	var projectID int64
	if err := d2.QueryRowContext(ctx, `SELECT project_id FROM tasks WHERE id=$1`, orphan.ID).Scan(&projectID); err != nil {
		t.Fatalf("read orphan task after Open: %v", err)
	}
	if projectID != project.ID {
		t.Fatalf("orphan adopted into project %d, want active project %d", projectID, project.ID)
	}

	// A second Open is a no-op: zero adoptions, no "into project" line from the
	// backfill itself, the row stays bound, and no project is deleted.
	buf.Reset()
	d3, err := Open(dsn)
	if err != nil {
		t.Fatalf("second Open: %v", err)
	}
	defer d3.Close()
	loggedAgain := buf.String()
	if !strings.Contains(loggedAgain, "backfill: adopted 0 orphan task(s)") {
		t.Fatalf("second Open log=%q, want a line reporting 0 adopted tasks", loggedAgain)
	}
	if strings.Contains(loggedAgain, "into project") {
		t.Fatalf("second Open log=%q, want no adoption-into-project line", loggedAgain)
	}
	if err := d3.QueryRowContext(ctx, `SELECT project_id FROM tasks WHERE id=$1`, orphan.ID).Scan(&projectID); err != nil {
		t.Fatalf("read orphan task after second Open: %v", err)
	}
	if projectID != project.ID {
		t.Fatalf("orphan moved to project %d after second Open, want %d", projectID, project.ID)
	}
	var projectsAfter int
	if err := d3.QueryRowContext(ctx, `SELECT count(*) FROM projects`).Scan(&projectsAfter); err != nil {
		t.Fatal(err)
	}
	if projectsAfter != projectsBefore {
		t.Fatalf("projects after second Open=%d, before=%d: startup deleted a project", projectsAfter, projectsBefore)
	}
}
