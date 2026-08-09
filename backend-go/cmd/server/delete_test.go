package main

import (
	"database/sql"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func TestDeleteTaskRemovesLegacyForeignKeyReferences(t *testing.T) {
	db := openLegacyDeleteTestDB(t)
	execSQL(t, db,
		`INSERT INTO hosts(id, name) VALUES(1, 'host-1')`,
		`INSERT INTO tasks(id, name) VALUES(1, 'task-1'), (2, 'task-2')`,
		`INSERT INTO task_host(task_id, host_id) VALUES(1, 1)`,
		`INSERT INTO task_group_rel(task_id) VALUES(1)`,
		`INSERT INTO task_notification_rel(task_id) VALUES(1)`,
		`INSERT INTO api_key_task_rel(task_id) VALUES(1)`,
		`INSERT INTO task_log_paths(task_id, host_id) VALUES(1, 1)`,
		`INSERT INTO task_params(task_id) VALUES(1)`,
		`INSERT INTO task_params(task_id, source_task_id) VALUES(2, 1)`,
		`INSERT INTO health_checks(task_id) VALUES(1)`,
		`INSERT INTO executions(id, task_id, status) VALUES(1, 1, 'success')`,
		`INSERT INTO execution_hosts(id, execution_id, host_id, status) VALUES(1, 1, 1, 'success')`,
		`INSERT INTO execution_log_chunks(execution_host_id) VALUES(1)`,
	)

	req := httptest.NewRequest("DELETE", "/api/tasks/1", nil)
	req.SetPathValue("id", "1")
	response := httptest.NewRecorder()
	(&app{db: db}).deleteTask(response, req, user{ID: 1})

	if response.Code != 200 || !strings.Contains(response.Body.String(), `"ok":true`) {
		t.Fatalf("delete task response = %d %s", response.Code, response.Body.String())
	}
	assertCount(t, db, `SELECT COUNT(*) FROM tasks WHERE id=1`, 0)
	assertCount(t, db, `SELECT COUNT(*) FROM executions WHERE task_id=1`, 0)
	assertCount(t, db, `SELECT COUNT(*) FROM execution_hosts`, 0)
	assertCount(t, db, `SELECT COUNT(*) FROM execution_log_chunks`, 0)
	assertCount(t, db, `SELECT COUNT(*) FROM task_host WHERE task_id=1`, 0)
	assertCount(t, db, `SELECT COUNT(*) FROM task_params WHERE task_id=1`, 0)
	assertCount(t, db, `SELECT COUNT(*) FROM task_params WHERE task_id=2 AND source_task_id IS NULL`, 1)
	assertCount(t, db, `SELECT COUNT(*) FROM health_checks WHERE task_id IS NULL`, 1)
}

func TestDeleteHostRemovesReferencesAndKeepsParentExecution(t *testing.T) {
	db := openLegacyDeleteTestDB(t)
	execSQL(t, db,
		`INSERT INTO hosts(id, name) VALUES(1, 'host-1')`,
		`INSERT INTO tasks(id, name) VALUES(1, 'task-1')`,
		`INSERT INTO task_host(task_id, host_id) VALUES(1, 1)`,
		`INSERT INTO task_log_paths(task_id, host_id) VALUES(1, 1)`,
		`INSERT INTO executions(id, task_id, status) VALUES(1, 1, 'success')`,
		`INSERT INTO execution_hosts(id, execution_id, host_id, status) VALUES(1, 1, 1, 'success')`,
		`INSERT INTO execution_log_chunks(execution_host_id) VALUES(1)`,
	)

	req := httptest.NewRequest("DELETE", "/api/hosts/1", nil)
	req.SetPathValue("id", "1")
	response := httptest.NewRecorder()
	(&app{db: db}).deleteHost(response, req, user{ID: 1})

	if response.Code != 200 || !strings.Contains(response.Body.String(), `"ok":true`) {
		t.Fatalf("delete host response = %d %s", response.Code, response.Body.String())
	}
	assertCount(t, db, `SELECT COUNT(*) FROM hosts WHERE id=1`, 0)
	assertCount(t, db, `SELECT COUNT(*) FROM task_host WHERE host_id=1`, 0)
	assertCount(t, db, `SELECT COUNT(*) FROM task_log_paths WHERE host_id IS NULL`, 1)
	assertCount(t, db, `SELECT COUNT(*) FROM execution_hosts WHERE host_id=1`, 0)
	assertCount(t, db, `SELECT COUNT(*) FROM execution_log_chunks`, 0)
	assertCount(t, db, `SELECT COUNT(*) FROM executions WHERE id=1`, 1)
}

func openLegacyDeleteTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:delete-test-%p?mode=memory&cache=shared&_pragma=foreign_keys(1)", t)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	execSQL(t, db,
		`CREATE TABLE hosts (id INTEGER PRIMARY KEY, name TEXT NOT NULL, bastion_host_id INTEGER, FOREIGN KEY(bastion_host_id) REFERENCES hosts(id))`,
		`CREATE TABLE tasks (id INTEGER PRIMARY KEY, name TEXT NOT NULL)`,
		`CREATE TABLE task_host (task_id INTEGER NOT NULL, host_id INTEGER NOT NULL, FOREIGN KEY(task_id) REFERENCES tasks(id) ON DELETE CASCADE, FOREIGN KEY(host_id) REFERENCES hosts(id) ON DELETE RESTRICT)`,
		`CREATE TABLE task_group_rel (task_id INTEGER NOT NULL, FOREIGN KEY(task_id) REFERENCES tasks(id) ON DELETE CASCADE)`,
		`CREATE TABLE task_notification_rel (task_id INTEGER NOT NULL, FOREIGN KEY(task_id) REFERENCES tasks(id) ON DELETE CASCADE)`,
		`CREATE TABLE api_key_task_rel (task_id INTEGER NOT NULL, FOREIGN KEY(task_id) REFERENCES tasks(id) ON DELETE CASCADE)`,
		`CREATE TABLE task_log_paths (id INTEGER PRIMARY KEY, task_id INTEGER NOT NULL, host_id INTEGER, FOREIGN KEY(task_id) REFERENCES tasks(id) ON DELETE CASCADE, FOREIGN KEY(host_id) REFERENCES hosts(id) ON DELETE SET NULL)`,
		`CREATE TABLE task_params (id INTEGER PRIMARY KEY, task_id INTEGER NOT NULL, source_task_id INTEGER, FOREIGN KEY(task_id) REFERENCES tasks(id) ON DELETE CASCADE, FOREIGN KEY(source_task_id) REFERENCES tasks(id) ON DELETE SET NULL)`,
		`CREATE TABLE health_checks (id INTEGER PRIMARY KEY, task_id INTEGER, FOREIGN KEY(task_id) REFERENCES tasks(id) ON DELETE SET NULL)`,
		`CREATE TABLE executions (id INTEGER PRIMARY KEY, task_id INTEGER NOT NULL, status TEXT NOT NULL, FOREIGN KEY(task_id) REFERENCES tasks(id))`,
		`CREATE TABLE execution_hosts (id INTEGER PRIMARY KEY, execution_id INTEGER NOT NULL, host_id INTEGER NOT NULL, status TEXT NOT NULL, FOREIGN KEY(execution_id) REFERENCES executions(id) ON DELETE CASCADE, FOREIGN KEY(host_id) REFERENCES hosts(id))`,
		`CREATE TABLE execution_log_chunks (id INTEGER PRIMARY KEY, execution_host_id INTEGER NOT NULL, FOREIGN KEY(execution_host_id) REFERENCES execution_hosts(id) ON DELETE CASCADE)`,
		`CREATE TABLE audit_logs (id INTEGER PRIMARY KEY, user_id INTEGER, action TEXT, target TEXT, detail TEXT)`,
	)
	return db
}

func execSQL(t *testing.T, db *sql.DB, statements ...string) {
	t.Helper()
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("exec %q: %v", statement, err)
		}
	}
}

func assertCount(t *testing.T, db *sql.DB, query string, want int) {
	t.Helper()
	var got int
	if err := db.QueryRow(query).Scan(&got); err != nil {
		t.Fatalf("query %q: %v", query, err)
	}
	if got != want {
		t.Fatalf("query %q count = %d, want %d", query, got, want)
	}
}
