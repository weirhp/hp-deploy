package main

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const healthCheckConfirmDelay = 10 * time.Second

type healthProbeResult struct {
	OK        bool
	HTTPCode  *int
	LatencyMS int64
	Error     string
	Matched   bool
}

func (a *app) listHealthChecks(w http.ResponseWriter, r *http.Request, admin user) {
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
	if q := strings.TrimSpace(r.URL.Query().Get("q")); q != "" {
		where = append(where, "(name LIKE ? OR url LIKE ? OR expected_content LIKE ?)")
		like := "%" + q + "%"
		args = append(args, like, like, like)
	}
	if enabled := strings.TrimSpace(r.URL.Query().Get("enabled")); enabled != "" {
		where = append(where, "enabled=?")
		args = append(args, boolVal(enabled, false))
	}
	whereSQL := strings.Join(where, " AND ")
	var total int
	_ = a.db.QueryRow("SELECT COUNT(*) FROM health_checks WHERE "+whereSQL, args...).Scan(&total)
	queryArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	ids := queryIDs(a.db, "SELECT id FROM health_checks WHERE "+whereSQL+" ORDER BY id DESC LIMIT ? OFFSET ?", queryArgs...)
	out := []any{}
	for _, id := range ids {
		out = append(out, a.healthCheckOut(id))
	}
	writeJSON(w, 200, map[string]any{"items": out, "total": total, "page": page, "page_size": pageSize})
}

func (a *app) createHealthCheck(w http.ResponseWriter, r *http.Request, admin user) {
	var in map[string]any
	if !decodeJSON(w, r, &in) {
		return
	}
	name := strings.TrimSpace(str(in["name"]))
	targetURL := strings.TrimSpace(str(in["url"]))
	if name == "" {
		writeError(w, 400, "名称不能为空")
		return
	}
	if !validHealthURL(targetURL) {
		writeError(w, 400, "检查地址 URL 只支持 http:// 或 https://")
		return
	}
	res, err := a.db.Exec(`INSERT INTO health_checks(name, url, expected_content, enabled, interval_seconds, timeout_seconds, task_id, repeat_notify_interval_seconds, notify_on_recovery, created_by) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		name, targetURL, nullableStr(in["expected_content"]), boolVal(in["enabled"], true), boundedInt(in["interval_seconds"], 60, 10, 86400), boundedInt(in["timeout_seconds"], 10, 1, 300), nullableInt(in["task_id"]), boundedInt(in["repeat_notify_interval_seconds"], 1800, 60, 86400), boolVal(in["notify_on_recovery"], true), admin.ID)
	if err != nil {
		writeError(w, 409, err.Error())
		return
	}
	id64, _ := res.LastInsertId()
	id := int(id64)
	a.replaceHealthCheckNotifications(id, in)
	a.audit(&admin.ID, "create_health_check", "health_checks", map[string]any{"health_check_id": id, "name": name})
	writeJSON(w, 200, a.healthCheckOut(id))
}

func (a *app) updateHealthCheck(w http.ResponseWriter, r *http.Request, admin user) {
	id := pathInt(r, "id")
	var in map[string]any
	if !decodeJSON(w, r, &in) {
		return
	}
	if value, ok := in["url"]; ok && !validHealthURL(strings.TrimSpace(str(value))) {
		writeError(w, 400, "检查地址 URL 只支持 http:// 或 https://")
		return
	}
	_, _ = a.db.Exec(`UPDATE health_checks SET name=COALESCE(?, name), url=COALESCE(?, url), expected_content=?, enabled=COALESCE(?, enabled), interval_seconds=COALESCE(?, interval_seconds), timeout_seconds=COALESCE(?, timeout_seconds), task_id=?, repeat_notify_interval_seconds=COALESCE(?, repeat_notify_interval_seconds), notify_on_recovery=COALESCE(?, notify_on_recovery), updated_at=CURRENT_TIMESTAMP WHERE id=?`,
		nullableStr(in["name"]), nullableStr(in["url"]), nullableStr(in["expected_content"]), nullableBool(in["enabled"]), nullableBoundedInt(in["interval_seconds"], 10, 86400), nullableBoundedInt(in["timeout_seconds"], 1, 300), nullableInt(in["task_id"]), nullableBoundedInt(in["repeat_notify_interval_seconds"], 60, 86400), nullableBool(in["notify_on_recovery"]), id)
	a.replaceHealthCheckNotifications(id, in)
	a.audit(&admin.ID, "update_health_check", "health_checks", map[string]any{"health_check_id": id})
	writeJSON(w, 200, a.healthCheckOut(id))
}

func (a *app) deleteHealthCheck(w http.ResponseWriter, r *http.Request, admin user) {
	id := pathInt(r, "id")
	_, _ = a.db.Exec(`DELETE FROM health_check_notification_rel WHERE health_check_id=?`, id)
	_, _ = a.db.Exec(`DELETE FROM health_check_records WHERE health_check_id=?`, id)
	_, _ = a.db.Exec(`DELETE FROM health_checks WHERE id=?`, id)
	a.audit(&admin.ID, "delete_health_check", "health_checks", map[string]any{"health_check_id": id})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (a *app) runHealthCheckNow(w http.ResponseWriter, r *http.Request, admin user) {
	id := pathInt(r, "id")
	if a.healthCheckOut(id) == nil {
		writeError(w, 404, "Health check not found")
		return
	}
	a.evaluateHealthCheck(id)
	a.audit(&admin.ID, "run_health_check", "health_checks", map[string]any{"health_check_id": id})
	writeJSON(w, 200, a.healthCheckOut(id))
}

func (a *app) healthCheckRecords(w http.ResponseWriter, r *http.Request, admin user) {
	id := pathInt(r, "id")
	limit := queryInt(r, "limit", 100)
	if limit < 1 || limit > 500 {
		limit = 100
	}
	writeRows(w, a.db, `SELECT id, health_check_id, status, http_code, latency_ms, error_message, matched, checked_at FROM health_check_records WHERE health_check_id=? ORDER BY id DESC LIMIT ?`, []string{"id", "health_check_id", "status", "http_code", "latency_ms", "error_message", "matched", "checked_at"}, id, limit)
}

func (a *app) healthCheckOut(id int) map[string]any {
	row := rowMap(a.db, `SELECT id, name, url, expected_content, enabled, interval_seconds, timeout_seconds, task_id, status, last_checked_at, last_success_at, last_failure_at, last_error, last_http_code, last_latency_ms, repeat_notify_interval_seconds, notify_on_recovery, created_at, updated_at FROM health_checks WHERE id=?`, []string{"id", "name", "url", "expected_content", "enabled", "interval_seconds", "timeout_seconds", "task_id", "status", "last_checked_at", "last_success_at", "last_failure_at", "last_error", "last_http_code", "last_latency_ms", "repeat_notify_interval_seconds", "notify_on_recovery", "created_at", "updated_at"}, id)
	if row == nil {
		return nil
	}
	if taskID := intVal(row["task_id"], 0); taskID > 0 {
		row["task"] = rowMap(a.db, `SELECT id, name FROM tasks WHERE id=?`, []string{"id", "name"}, taskID)
	}
	row["notification_configs"] = rowsMap(a.db, `SELECT n.id, n.name, n.provider FROM notification_configs n JOIN health_check_notification_rel r ON r.notification_config_id=n.id WHERE r.health_check_id=? ORDER BY n.name`, []string{"id", "name", "provider"}, id)
	return row
}

func (a *app) replaceHealthCheckNotifications(id int, in map[string]any) {
	if ids, ok := ints(in["notification_config_ids"]); ok {
		a.replaceInts("health_check_notification_rel", "health_check_id", id, "notification_config_id", ids)
	}
}

func (a *app) startHealthScheduler() {
	time.Sleep(2 * time.Second)
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	lastCleanup := time.Time{}
	for {
		if time.Since(lastCleanup) >= 6*time.Hour {
			a.cleanupHealthCheckRecords()
			a.cleanupAuditLogs()
			lastCleanup = time.Now()
		}
		a.runDueHealthChecks()
		<-ticker.C
	}
}

func (a *app) runDueHealthChecks() {
	rows := rowsMap(a.db, `SELECT id, interval_seconds, last_checked_at FROM health_checks WHERE enabled=1 ORDER BY id`, []string{"id", "interval_seconds", "last_checked_at"})
	now := time.Now()
	for _, row := range rows {
		id := intVal(row["id"], 0)
		interval := time.Duration(boundedInt(row["interval_seconds"], 60, 10, 86400)) * time.Second
		last, ok := parseDBTime(row["last_checked_at"])
		if id > 0 && (!ok || now.Sub(last) >= interval) {
			a.evaluateHealthCheck(id)
		}
	}
}

func (a *app) cleanupHealthCheckRecords() {
	const batchSize = 2000
	const maxBatches = 5
	retentionDays := a.healthCheckHistoryRetentionDays()
	cutoff := time.Now().AddDate(0, 0, -retentionDays).Format("2006-01-02 15:04:05")
	for i := 0; i < maxBatches; i++ {
		res, err := a.db.Exec(`
			DELETE FROM health_check_records
			WHERE id IN (
				SELECT id
				FROM health_check_records
				WHERE checked_at < ?
				ORDER BY checked_at
				LIMIT ?
			)`, cutoff, batchSize)
		if err != nil {
			log.Printf("cleanup health check records failed: %v", err)
			return
		}
		affected, _ := res.RowsAffected()
		if affected < batchSize {
			return
		}
	}
}

func (a *app) cleanupAuditLogs() {
	const batchSize = 2000
	const maxBatches = 5
	retentionDays := a.auditLogRetentionDays()
	cutoff := time.Now().AddDate(0, 0, -retentionDays).Format("2006-01-02 15:04:05")
	for i := 0; i < maxBatches; i++ {
		res, err := a.db.Exec(`
			DELETE FROM audit_logs
			WHERE id IN (
				SELECT id
				FROM audit_logs
				WHERE created_at < ?
				ORDER BY created_at
				LIMIT ?
			)`, cutoff, batchSize)
		if err != nil {
			log.Printf("cleanup audit logs failed: %v", err)
			return
		}
		affected, _ := res.RowsAffected()
		if affected < batchSize {
			return
		}
	}
}

func (a *app) evaluateHealthCheck(id int) {
	if !a.beginHealthCheckRun(id) {
		return
	}
	defer a.endHealthCheckRun(id)
	row := rowMap(a.db, `SELECT id, name, url, expected_content, timeout_seconds, status, notify_on_recovery, repeat_notify_interval_seconds, last_failure_notified_at, last_failure_at FROM health_checks WHERE id=?`, []string{"id", "name", "url", "expected_content", "timeout_seconds", "status", "notify_on_recovery", "repeat_notify_interval_seconds", "last_failure_notified_at", "last_failure_at"}, id)
	if row == nil {
		return
	}
	current := defaultStr(str(row["status"]), "unknown")
	result := runHealthProbe(str(row["url"]), str(row["expected_content"]), boundedInt(row["timeout_seconds"], 10, 1, 300))
	a.saveHealthProbeResult(id, result)

	if result.OK {
		if current == "abnormal" {
			time.Sleep(healthCheckConfirmDelay)
			confirm := runHealthProbe(str(row["url"]), str(row["expected_content"]), boundedInt(row["timeout_seconds"], 10, 1, 300))
			a.saveHealthProbeResult(id, confirm)
			if confirm.OK {
				_, _ = a.db.Exec(`UPDATE health_checks SET status='normal', last_recovery_notified_at=? WHERE id=?`, nowString(), id)
				if boolVal(row["notify_on_recovery"], true) {
					a.notifyHealthCheck(id, "recovery", confirm)
				}
			}
			return
		}
		_, _ = a.db.Exec(`UPDATE health_checks SET status='normal' WHERE id=?`, id)
		return
	}

	if current == "abnormal" {
		if shouldRepeatHealthNotify(row["last_failure_notified_at"], boundedInt(row["repeat_notify_interval_seconds"], 1800, 60, 86400)) {
			_, _ = a.db.Exec(`UPDATE health_checks SET last_failure_notified_at=? WHERE id=?`, nowString(), id)
			a.notifyHealthCheck(id, "failure_repeat", result)
		}
		return
	}

	time.Sleep(healthCheckConfirmDelay)
	confirm := runHealthProbe(str(row["url"]), str(row["expected_content"]), boundedInt(row["timeout_seconds"], 10, 1, 300))
	a.saveHealthProbeResult(id, confirm)
	if !confirm.OK {
		_, _ = a.db.Exec(`UPDATE health_checks SET status='abnormal', last_failure_notified_at=? WHERE id=?`, nowString(), id)
		a.notifyHealthCheck(id, "failure", confirm)
		return
	}
	_, _ = a.db.Exec(`UPDATE health_checks SET status='normal' WHERE id=?`, id)
}

func runHealthProbe(targetURL, expected string, timeoutSeconds int) healthProbeResult {
	start := time.Now()
	client := &http.Client{Timeout: time.Duration(timeoutSeconds) * time.Second}
	resp, err := client.Get(targetURL)
	result := healthProbeResult{LatencyMS: time.Since(start).Milliseconds()}
	if err != nil {
		result.Error = err.Error()
		return result
	}
	defer resp.Body.Close()
	code := resp.StatusCode
	result.HTTPCode = &code
	statusOK := code >= 200 && code < 300
	expected = strings.TrimSpace(expected)
	if expected == "" {
		result.Matched = statusOK
		result.OK = statusOK
		if !statusOK {
			result.Error = fmt.Sprintf("HTTP %d", code)
		}
		return result
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	result.Matched = strings.Contains(string(body), expected)
	result.OK = statusOK && result.Matched
	if !statusOK {
		result.Error = fmt.Sprintf("HTTP %d", code)
	} else if !result.Matched {
		result.Error = "响应内容不匹配"
	}
	return result
}

func (a *app) saveHealthProbeResult(id int, result healthProbeResult) {
	status := "normal"
	if !result.OK {
		status = "abnormal"
	}
	now := nowString()
	var code any
	if result.HTTPCode != nil {
		code = *result.HTTPCode
	}
	_, _ = a.db.Exec(`INSERT INTO health_check_records(health_check_id, status, http_code, latency_ms, error_message, matched, checked_at) VALUES(?, ?, ?, ?, ?, ?, ?)`, id, status, code, result.LatencyMS, nullableStr(result.Error), result.Matched, now)
	if result.OK {
		_, _ = a.db.Exec(`UPDATE health_checks SET last_checked_at=?, last_success_at=?, last_error=NULL, last_http_code=?, last_latency_ms=? WHERE id=?`, now, now, code, result.LatencyMS, id)
		return
	}
	_, _ = a.db.Exec(`UPDATE health_checks SET last_checked_at=?, last_failure_at=?, last_error=?, last_http_code=?, last_latency_ms=? WHERE id=?`, now, now, result.Error, code, result.LatencyMS, id)
}

func (a *app) notifyHealthCheck(id int, stage string, result healthProbeResult) {
	row := a.healthCheckOut(id)
	if row == nil {
		return
	}
	titleStatus := map[string]string{"failure": "异常", "failure_repeat": "持续异常", "recovery": "恢复"}[stage]
	title := fmt.Sprintf("HP-Deploy 健康检查%s：%v", titleStatus, row["name"])
	statusText := "正常"
	if stage != "recovery" {
		statusText = "异常"
	}
	code := "-"
	if result.HTTPCode != nil {
		code = fmt.Sprintf("%d", *result.HTTPCode)
	}
	content := fmt.Sprintf("### %s\n\n- 名称: %v\n\n- 地址: %v\n\n- 状态: %s\n\n- HTTP Code: %s\n\n- 耗时: %dms\n\n- 检查时间: %s", title, row["name"], row["url"], statusText, code, result.LatencyMS, nowString())
	if result.Error != "" {
		content += fmt.Sprintf("\n\n- 原因: %s", result.Error)
	}
	if task, ok := row["task"].(map[string]any); ok && task != nil {
		content += fmt.Sprintf("\n\n- 关联任务: %v", task["name"])
	}
	configIDs := queryIDs(a.db, `SELECT notification_config_id FROM health_check_notification_rel WHERE health_check_id=?`, id)
	for _, cfgID := range configIDs {
		cfg := rowMap(a.db, `SELECT provider, hook_url_enc, secret_enc, is_active FROM notification_configs WHERE id=?`, []string{"provider", "hook_url_enc", "secret_enc", "is_active"}, cfgID)
		if cfg == nil || !boolVal(cfg["is_active"], false) {
			continue
		}
		provider := str(cfg["provider"])
		if provider == "dingding" || provider == "dingtalk" {
			if err := sendDingTalkMarkdown(a.decryptSecret(str(cfg["hook_url_enc"])), a.decryptSecret(str(cfg["secret_enc"])), title, content); err != nil {
				log.Printf("health notification check=%d config=%d failed: %v", id, cfgID, err)
				a.audit(nil, "health_notification_failed", "health_checks", map[string]any{"health_check_id": id, "config_id": cfgID, "error": err.Error()})
			}
		}
	}
}

func validHealthURL(raw string) bool {
	u, err := url.ParseRequestURI(raw)
	if err != nil {
		return false
	}
	return u.Scheme == "http" || u.Scheme == "https"
}

func parseDBTime(v any) (time.Time, bool) {
	s := str(v)
	if s == "" {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation("2006-01-02 15:04:05", s, time.Local)
	return t, err == nil
}

func shouldRepeatHealthNotify(last any, intervalSeconds int) bool {
	t, ok := parseDBTime(last)
	if !ok {
		return true
	}
	return time.Since(t) >= time.Duration(intervalSeconds)*time.Second
}

func boundedInt(v any, fallback, min, max int) int {
	n := intVal(v, fallback)
	if n < min {
		return min
	}
	if n > max {
		return max
	}
	return n
}

func nullableBoundedInt(v any, min, max int) *int {
	if v == nil {
		return nil
	}
	n := boundedInt(v, min, min, max)
	return &n
}

func (a *app) beginHealthCheckRun(id int) bool {
	a.healthMu.Lock()
	defer a.healthMu.Unlock()
	if a.healthRuns[id] {
		return false
	}
	a.healthRuns[id] = true
	return true
}

func (a *app) endHealthCheckRun(id int) {
	a.healthMu.Lock()
	defer a.healthMu.Unlock()
	delete(a.healthRuns, id)
}
