package main

import "encoding/json"

func (a *app) taskOut(id int) map[string]any {
	row := rowMap(a.db, `SELECT id, name, description, script, work_dir, timeout_sec, run_mode, history_keep_count FROM tasks WHERE id=?`, []string{"id", "name", "description", "script", "work_dir", "timeout_sec", "run_mode", "history_keep_count"}, id)
	if row == nil {
		return map[string]any{}
	}
	row["hosts"] = a.taskHosts(id)
	row["task_groups"] = rowsMap(a.db, `SELECT g.id, g.name, g.description, g.created_at FROM task_groups g JOIN task_group_rel r ON r.task_group_id=g.id WHERE r.task_id=?`, []string{"id", "name", "description", "created_at"}, id)
	row["log_paths"] = a.logPathsOut(id)
	row["params"] = a.paramsOut(id)
	row["notification_configs"] = a.taskNotifications(id)
	return row
}

func (a *app) taskHosts(taskID int) []map[string]any {
	ids := queryIDs(a.db, `SELECT host_id FROM task_host WHERE task_id=?`, taskID)
	out := []map[string]any{}
	for _, id := range ids {
		out = append(out, a.hostOut(id))
	}
	return out
}

func (a *app) taskNotifications(taskID int) []map[string]any {
	ids := queryIDs(a.db, `SELECT notification_config_id FROM task_notification_rel WHERE task_id=?`, taskID)
	out := []map[string]any{}
	for _, id := range ids {
		out = append(out, a.notificationOut(id))
	}
	return out
}

func (a *app) logPathsOut(taskID int) []map[string]any {
	rows := rowsMap(a.db, `SELECT id, host_id, path, alias FROM task_log_paths WHERE task_id=? ORDER BY id`, []string{"id", "host_id", "path", "alias"}, taskID)
	for _, row := range rows {
		if hostID, ok := row["host_id"].(int64); ok && hostID > 0 {
			row["host"] = a.hostOut(int(hostID))
		} else {
			row["host"] = nil
		}
	}
	return rows
}

func (a *app) paramsOut(taskID int) []map[string]any {
	rows := rowsMap(a.db, `SELECT id, key, label, type, source_task_id, required, default_value, options_json, multiple, sort_order FROM task_params WHERE task_id=? ORDER BY sort_order, id`, []string{"id", "key", "label", "type", "source_task_id", "required", "default_value", "options_json", "multiple", "sort_order"}, taskID)
	for _, row := range rows {
		var options []string
		if raw, ok := row["options_json"].(string); ok && raw != "" {
			_ = json.Unmarshal([]byte(raw), &options)
		}
		row["options"] = options
		delete(row, "options_json")
	}
	return rows
}

func (a *app) executionOut(id int) map[string]any {
	row := rowMap(a.db, `SELECT id, task_id, triggered_by, status, started_at, finished_at, exit_code, summary, params_json FROM executions WHERE id=?`, []string{"id", "task_id", "triggered_by", "status", "started_at", "finished_at", "exit_code", "summary", "params_json"}, id)
	if row == nil {
		return map[string]any{}
	}
	row["execution_id"] = row["id"]
	hosts := rowsMap(a.db, `SELECT id, host_id, status, exit_code, started_at, finished_at, log_file_path FROM execution_hosts WHERE execution_id=? ORDER BY id`, []string{"id", "host_id", "status", "exit_code", "started_at", "finished_at", "log_file_path"}, id)
	for _, h := range hosts {
		if hostID, ok := h["host_id"].(int64); ok {
			h["host"] = a.hostOut(int(hostID))
		}
	}
	row["hosts"] = hosts
	return row
}

func (a *app) lastExecution(taskID int) map[string]any {
	var id int
	_ = a.db.QueryRow(`SELECT id FROM executions WHERE task_id=? ORDER BY id DESC LIMIT 1`, taskID).Scan(&id)
	if id == 0 {
		return nil
	}
	return rowMap(a.db, `SELECT id, status, started_at, finished_at FROM executions WHERE id=?`, []string{"id", "status", "started_at", "finished_at"}, id)
}

func (a *app) executionTaskID(executionID int) int {
	var taskID int
	_ = a.db.QueryRow(`SELECT task_id FROM executions WHERE id=?`, executionID).Scan(&taskID)
	return taskID
}
