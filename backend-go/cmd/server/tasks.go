package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

func (a *app) listTasks(w http.ResponseWriter, r *http.Request, actor actor) {
	page := queryInt(r, "page", 1)
	pageSize := queryInt(r, "page_size", 10)
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 10
	}
	where := []string{"1=1"}
	args := []any{}
	visibleWhere, visibleArgs := a.visibleTaskWhere(actor)
	where = appendWhere(where, visibleWhere)
	args = append(args, visibleArgs...)
	if q := strings.TrimSpace(r.URL.Query().Get("q")); q != "" {
		where = append(where, "(name LIKE ? OR description LIKE ?)")
		args = append(args, "%"+q+"%", "%"+q+"%")
	}
	if groupID := queryInt(r, "group_id", 0); groupID > 0 {
		where = append(where, "id IN (SELECT task_id FROM task_group_rel WHERE task_group_id=?)")
		args = append(args, groupID)
	}
	whereSQL := strings.Join(where, " AND ")
	var total int
	_ = a.db.QueryRow("SELECT COUNT(*) FROM tasks WHERE "+whereSQL, args...).Scan(&total)
	args = append(args, pageSize, (page-1)*pageSize)
	ids := queryIDs(a.db, "SELECT id FROM tasks WHERE "+whereSQL+" ORDER BY id DESC LIMIT ? OFFSET ?", args...)
	items := []any{}
	for _, id := range ids {
		row := a.taskOut(id)
		row["last_execution"] = a.lastExecution(id)
		items = append(items, row)
	}
	writeJSON(w, 200, map[string]any{"items": items, "total": total, "page": page, "page_size": pageSize})
}

func (a *app) getTask(w http.ResponseWriter, r *http.Request, actor actor) {
	id := pathInt(r, "id")
	if !a.ensureTaskVisible(actor, id) {
		writeError(w, 404, "Task not found")
		return
	}
	writeJSON(w, 200, a.taskOut(id))
}

func (a *app) createTask(w http.ResponseWriter, r *http.Request, admin user) {
	var in map[string]any
	if !decodeJSON(w, r, &in) {
		return
	}
	res, err := a.db.Exec(`INSERT INTO tasks(name, description, script, work_dir, timeout_sec, run_mode, history_keep_count, created_by) VALUES(?, ?, ?, ?, ?, ?, ?, ?)`, str(in["name"]), nullableStr(in["description"]), str(in["script"]), nullableStr(in["work_dir"]), intVal(in["timeout_sec"], 1800), defaultStr(str(in["run_mode"]), "parallel"), intVal(in["history_keep_count"], 200), admin.ID)
	if err != nil {
		writeError(w, 409, err.Error())
		return
	}
	id64, _ := res.LastInsertId()
	id := int(id64)
	a.saveTaskRelations(id, in)
	a.audit(&admin.ID, "create_task", "tasks", map[string]any{"name": in["name"]})
	writeJSON(w, 200, a.taskOut(id))
}

func (a *app) updateTask(w http.ResponseWriter, r *http.Request, admin user) {
	id := pathInt(r, "id")
	var in map[string]any
	if !decodeJSON(w, r, &in) {
		return
	}
	_, _ = a.db.Exec(`UPDATE tasks SET name=COALESCE(?, name), description=COALESCE(?, description), script=COALESCE(?, script), work_dir=COALESCE(?, work_dir), timeout_sec=COALESCE(?, timeout_sec), run_mode=COALESCE(?, run_mode), history_keep_count=COALESCE(?, history_keep_count), updated_at=CURRENT_TIMESTAMP WHERE id=?`, nullableStr(in["name"]), nullableStr(in["description"]), nullableStr(in["script"]), nullableStr(in["work_dir"]), nullableInt(in["timeout_sec"]), nullableStr(in["run_mode"]), nullableInt(in["history_keep_count"]), id)
	a.saveTaskRelations(id, in)
	a.audit(&admin.ID, "update_task", "tasks", map[string]any{"task_id": id})
	writeJSON(w, 200, a.taskOut(id))
}

func (a *app) deleteTask(w http.ResponseWriter, r *http.Request, admin user) {
	id := pathInt(r, "id")
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, 500, "删除任务失败: "+err.Error())
		return
	}
	defer func() { _ = tx.Rollback() }()

	var exists int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM tasks WHERE id=?`, id).Scan(&exists); err != nil {
		writeError(w, 500, "删除任务失败: "+err.Error())
		return
	}
	if exists == 0 {
		writeError(w, 404, "任务不存在")
		return
	}

	var active int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM executions WHERE task_id=? AND status IN ('queued','pending','running')`, id).Scan(&active); err != nil {
		writeError(w, 500, "删除任务失败: "+err.Error())
		return
	}
	if active > 0 {
		writeError(w, 409, "任务正在排队或执行中，请先取消执行后再删除")
		return
	}

	statements := []string{
		`UPDATE task_params SET source_task_id=NULL WHERE source_task_id=?`,
		`UPDATE health_checks SET task_id=NULL WHERE task_id=?`,
		`DELETE FROM execution_log_chunks WHERE execution_host_id IN (SELECT eh.id FROM execution_hosts eh JOIN executions e ON e.id=eh.execution_id WHERE e.task_id=?)`,
		`DELETE FROM execution_hosts WHERE execution_id IN (SELECT id FROM executions WHERE task_id=?)`,
		`DELETE FROM executions WHERE task_id=?`,
		`DELETE FROM task_host WHERE task_id=?`,
		`DELETE FROM task_group_rel WHERE task_id=?`,
		`DELETE FROM task_notification_rel WHERE task_id=?`,
		`DELETE FROM api_key_task_rel WHERE task_id=?`,
		`DELETE FROM task_log_paths WHERE task_id=?`,
		`DELETE FROM task_params WHERE task_id=?`,
	}
	for _, statement := range statements {
		if _, err := tx.Exec(statement, id); err != nil {
			writeError(w, 500, "删除任务失败: "+err.Error())
			return
		}
	}
	result, err := tx.Exec(`DELETE FROM tasks WHERE id=?`, id)
	if err != nil {
		writeError(w, 500, "删除任务失败: "+err.Error())
		return
	}
	if !oneRowAffected(result) {
		writeError(w, 404, "任务不存在")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, 500, "删除任务失败: "+err.Error())
		return
	}
	a.audit(&admin.ID, "delete_task", "tasks", map[string]any{"task_id": id})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func oneRowAffected(result sql.Result) bool {
	rows, err := result.RowsAffected()
	return err == nil && rows == 1
}

func (a *app) copyTask(w http.ResponseWriter, r *http.Request, admin user) {
	id := pathInt(r, "id")
	source := rowMap(a.db, `SELECT name, description, script, work_dir, timeout_sec, run_mode, history_keep_count FROM tasks WHERE id=?`, []string{"name", "description", "script", "work_dir", "timeout_sec", "run_mode", "history_keep_count"}, id)
	if source == nil {
		writeError(w, 404, "Task not found")
		return
	}
	name := fmt.Sprintf("%s - 副本", source["name"])
	res, err := a.db.Exec(`INSERT INTO tasks(name, description, script, work_dir, timeout_sec, run_mode, history_keep_count, created_by) VALUES(?, ?, ?, ?, ?, ?, ?, ?)`, name, source["description"], source["script"], source["work_dir"], source["timeout_sec"], source["run_mode"], source["history_keep_count"], admin.ID)
	if err != nil {
		writeError(w, 409, err.Error())
		return
	}
	newID64, _ := res.LastInsertId()
	newID := int(newID64)
	copyRelations(a.db, "task_host", "task_id", id, newID, "host_id")
	copyRelations(a.db, "task_group_rel", "task_id", id, newID, "task_group_id")
	a.audit(&admin.ID, "copy_task", "tasks", map[string]any{"source_task_id": id, "new_name": name})
	writeJSON(w, 200, a.taskOut(newID))
}

func (a *app) taskParams(w http.ResponseWriter, r *http.Request, actor actor) {
	id := pathInt(r, "id")
	if !a.ensureTaskVisible(actor, id) {
		writeError(w, 404, "Task not found")
		return
	}
	writeJSON(w, 200, a.paramsOut(id))
}

func (a *app) saveTaskParams(w http.ResponseWriter, r *http.Request, admin user) {
	id := pathInt(r, "id")
	var in []map[string]any
	if !decodeJSON(w, r, &in) {
		return
	}
	a.replaceTaskParams(id, in)
	a.audit(&admin.ID, "save_task_params", "tasks", map[string]any{"task_id": id})
	writeJSON(w, 200, a.paramsOut(id))
}

func (a *app) runTask(w http.ResponseWriter, r *http.Request, actor actor) {
	taskID := pathInt(r, "id")
	if !a.ensureTaskVisible(actor, taskID) {
		writeError(w, 404, "Task not found")
		return
	}
	var existingID int
	var existingStatus string
	_ = a.db.QueryRow(`SELECT id, status FROM executions WHERE task_id=? AND status IN ('queued','pending','running') ORDER BY id DESC LIMIT 1`, taskID).Scan(&existingID, &existingStatus)
	if existingID > 0 {
		writeJSON(w, 200, map[string]any{"execution_id": existingID, "id": existingID, "status": existingStatus})
		return
	}
	var in struct {
		Params map[string]any `json:"params"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	status := "pending"
	if a.runningExecutionCount() >= a.maxConcurrent() {
		status = "queued"
	}
	res, err := a.db.Exec(`INSERT INTO executions(task_id, triggered_by, status, params_json) VALUES(?, ?, ?, '{}')`, taskID, actor.userIDPtr(), status)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	exID64, _ := res.LastInsertId()
	exID := int(exID64)
	resolved := resolveDynamicParams(in.Params, taskID, exID, actor)
	params, _ := json.Marshal(resolved)
	_, _ = a.db.Exec(`UPDATE executions SET params_json=? WHERE id=?`, string(params), exID)
	a.audit(actor.userIDPtr(), "run_task", "tasks", map[string]any{"task_id": taskID, "execution_id": exID})
	if status == "pending" {
		go a.runExecution(taskID, exID, resolved)
	}
	writeJSON(w, 200, map[string]any{"execution_id": exID, "id": exID, "status": status})
}

func (a *app) taskExecutions(w http.ResponseWriter, r *http.Request, actor actor) {
	taskID := pathInt(r, "id")
	if !a.ensureTaskVisible(actor, taskID) {
		writeError(w, 404, "Task not found")
		return
	}
	ids := queryIDs(a.db, `SELECT id FROM executions WHERE task_id=? ORDER BY id DESC LIMIT 200`, taskID)
	out := []any{}
	for _, id := range ids {
		out = append(out, a.executionOut(id))
	}
	writeJSON(w, 200, out)
}

func (a *app) getExecution(w http.ResponseWriter, r *http.Request, actor actor) {
	id := pathInt(r, "id")
	taskID := a.executionTaskID(id)
	if taskID == 0 || !a.ensureTaskVisible(actor, taskID) {
		writeError(w, 404, "Execution not found")
		return
	}
	writeJSON(w, 200, a.executionOut(id))
}

func (a *app) cancelExecution(w http.ResponseWriter, r *http.Request, actor actor) {
	id := pathInt(r, "id")
	taskID := a.executionTaskID(id)
	if taskID == 0 || !a.ensureTaskVisible(actor, taskID) {
		writeError(w, 404, "Execution not found")
		return
	}
	a.cancelRun(id)
	_, _ = a.db.Exec(`UPDATE executions SET status='canceled', finished_at=?, exit_code=1 WHERE id=? AND status IN ('queued','pending','running')`, nowString(), id)
	_, _ = a.db.Exec(`UPDATE execution_hosts SET status='canceled', finished_at=?, exit_code=1 WHERE execution_id=? AND status IN ('pending','running')`, nowString(), id)
	a.audit(actor.userIDPtr(), "cancel_execution", "executions", map[string]any{"execution_id": id})
	a.startQueuedExecutions()
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (a *app) executionLog(w http.ResponseWriter, r *http.Request, actor actor) {
	exID := pathInt(r, "id")
	taskID := a.executionTaskID(exID)
	if taskID == 0 || !a.ensureTaskVisible(actor, taskID) {
		writeError(w, 404, "Execution not found")
		return
	}
	hostID := pathInt(r, "hostID")
	var path string
	if err := a.db.QueryRow(`SELECT log_file_path FROM execution_hosts WHERE execution_id=? AND host_id=?`, exID, hostID).Scan(&path); err == nil && path != "" {
		http.ServeFile(w, r, path)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(200)
}

func resolveDynamicParams(params map[string]any, taskID, executionID int, actor actor) map[string]any {
	now := nowString()
	values := map[string]string{
		"{{now}}":          now,
		"{{date}}":         now[:10],
		"{{time}}":         now[11:],
		"{{timestamp}}":    fmt.Sprintf("%d", time.Now().Unix()),
		"{{timestamp_ms}}": fmt.Sprintf("%d", time.Now().UnixMilli()),
		"{{uuid}}":         randomHex(16),
		"{{task_id}}":      fmt.Sprintf("%d", taskID),
		"{{execution_id}}": fmt.Sprintf("%d", executionID),
	}
	if actor.user != nil {
		values["{{user}}"] = actor.user.Username
	} else {
		values["{{user}}"] = "api-key"
	}
	out := map[string]any{}
	for key, value := range params {
		if s, ok := value.(string); ok {
			for token, replacement := range values {
				s = strings.ReplaceAll(s, token, replacement)
			}
			out[key] = s
		} else {
			out[key] = value
		}
	}
	return out
}
