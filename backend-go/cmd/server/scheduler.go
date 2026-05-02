package main

import "encoding/json"

func (a *app) runningExecutionCount() int {
	var count int
	_ = a.db.QueryRow(`SELECT COUNT(*) FROM executions WHERE status IN ('pending','running')`).Scan(&count)
	return count
}

func (a *app) startQueuedExecutions() {
	for a.runningExecutionCount() < a.maxConcurrent() {
		var id, taskID int
		var raw string
		err := a.db.QueryRow(`SELECT id, task_id, params_json FROM executions WHERE status='queued' ORDER BY id ASC LIMIT 1`).Scan(&id, &taskID, &raw)
		if err != nil || id == 0 {
			return
		}
		_, _ = a.db.Exec(`UPDATE executions SET status='pending' WHERE id=? AND status='queued'`, id)
		params := map[string]any{}
		_ = json.Unmarshal([]byte(raw), &params)
		go a.runExecution(taskID, id, params)
	}
}

func (a *app) pruneTaskHistory(taskID int) {
	var keep int
	if err := a.db.QueryRow(`SELECT history_keep_count FROM tasks WHERE id=?`, taskID).Scan(&keep); err != nil {
		keep = 200
	}
	if keep < 0 {
		return
	}
	ids := queryIDs(a.db, `SELECT id FROM executions WHERE task_id=? ORDER BY id DESC LIMIT -1 OFFSET ?`, taskID, keep)
	for _, id := range ids {
		_, _ = a.db.Exec(`DELETE FROM executions WHERE id=?`, id)
	}
}
