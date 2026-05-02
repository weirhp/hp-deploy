package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
)

func (a *app) getSettings(w http.ResponseWriter, r *http.Request, admin user) {
	writeJSON(w, 200, map[string]any{"max_concurrent_executions": a.maxConcurrent()})
}

func (a *app) updateSettings(w http.ResponseWriter, r *http.Request, admin user) {
	var in struct {
		MaxConcurrentExecutions int `json:"max_concurrent_executions"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.MaxConcurrentExecutions < 1 {
		in.MaxConcurrentExecutions = 1
	}
	_, _ = a.db.Exec(`INSERT INTO system_settings(key, value, updated_at) VALUES('max_concurrent_executions', ?, CURRENT_TIMESTAMP) ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=CURRENT_TIMESTAMP`, strconv.Itoa(in.MaxConcurrentExecutions))
	a.audit(&admin.ID, "update_system_settings", "system", map[string]any{"max_concurrent_executions": in.MaxConcurrentExecutions})
	writeJSON(w, 200, map[string]any{"max_concurrent_executions": in.MaxConcurrentExecutions})
}

func (a *app) overview(w http.ResponseWriter, r *http.Request, u user) {
	var taskTotal int
	_ = a.db.QueryRow(`SELECT COUNT(*) FROM tasks`).Scan(&taskTotal)

	executionStats := map[string]int{}
	rows, err := a.db.Query(`SELECT status, COUNT(*) FROM executions GROUP BY status`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var status string
			var count int
			if rows.Scan(&status, &count) == nil {
				executionStats[status] = count
			}
		}
	}

	maxConcurrent := a.maxConcurrent()
	running := executionStats["pending"] + executionStats["running"]
	queuedItems := rowsMap(a.db, `SELECT e.id, e.task_id, t.name, e.status, e.started_at FROM executions e JOIN tasks t ON t.id=e.task_id WHERE e.status='queued' ORDER BY e.id ASC`, []string{"id", "task_id", "task_name", "status", "created_at"})
	availableSlots := maxConcurrent - running
	if availableSlots < 0 {
		availableSlots = 0
	}
	writeJSON(w, 200, map[string]any{
		"tasks":      map[string]any{"total": taskTotal},
		"executions": executionStats,
		"queue": map[string]any{
			"max_concurrent_executions": maxConcurrent,
			"running":                   running,
			"queued":                    len(queuedItems),
			"available_slots":           availableSlots,
			"items":                     queuedItems,
		},
	})
}

func (a *app) listAuditLogs(w http.ResponseWriter, r *http.Request, admin user) {
	offset := queryInt(r, "offset", 0)
	limit := queryInt(r, "limit", 200)
	rows, err := a.db.Query(`SELECT a.id, a.user_id, u.username, a.action, a.target, a.detail, a.created_at FROM audit_logs a LEFT JOIN users u ON u.id=a.user_id ORDER BY a.id DESC LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id int
		var userID sql.NullInt64
		var username, target, detail, createdAt sql.NullString
		var action string
		_ = rows.Scan(&id, &userID, &username, &action, &target, &detail, &createdAt)
		out = append(out, map[string]any{"id": id, "user_id": nullInt(userID), "user_username": nullString(username), "action": action, "target": nullString(target), "detail": nullString(detail), "created_at": nullString(createdAt)})
	}
	writeJSON(w, 200, out)
}

func (a *app) unsupported(w http.ResponseWriter, r *http.Request) {
	writeError(w, 501, "Go 后端当前未实现该强交互接口")
}

func (a *app) maxConcurrent() int {
	var raw string
	if err := a.db.QueryRow(`SELECT value FROM system_settings WHERE key='max_concurrent_executions'`).Scan(&raw); err != nil {
		return 2
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 {
		return 2
	}
	return value
}

func (a *app) audit(userID *int, action, target string, detail any) {
	raw, _ := json.Marshal(detail)
	_, _ = a.db.Exec(`INSERT INTO audit_logs(user_id, action, target, detail) VALUES(?, ?, ?, ?)`, userID, action, target, string(raw))
}

func nullString(v sql.NullString) any {
	if v.Valid {
		return v.String
	}
	return nil
}

func nullInt(v sql.NullInt64) any {
	if v.Valid {
		return v.Int64
	}
	return nil
}
