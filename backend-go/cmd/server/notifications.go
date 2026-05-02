package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"time"
)

func (a *app) listNotifications(w http.ResponseWriter, r *http.Request, admin user) {
	ids := queryIDs(a.db, `SELECT id FROM notification_configs ORDER BY id DESC`)
	out := []any{}
	for _, id := range ids {
		out = append(out, a.notificationOut(id))
	}
	writeJSON(w, 200, out)
}

func (a *app) createNotification(w http.ResponseWriter, r *http.Request, admin user) {
	var in map[string]any
	if !decodeJSON(w, r, &in) {
		return
	}
	res, err := a.db.Exec(`INSERT INTO notification_configs(name, provider, hook_url_enc, secret_enc, is_active, description) VALUES(?, ?, ?, ?, ?, ?)`, str(in["name"]), defaultStr(str(in["provider"]), "dingding"), a.encryptSecret(str(in["hook_url"])), a.encryptSecret(str(in["secret"])), boolVal(in["is_active"], true), nullableStr(in["description"]))
	if err != nil {
		writeError(w, 409, err.Error())
		return
	}
	id, _ := res.LastInsertId()
	a.audit(&admin.ID, "create_notification_config", "notification_configs", map[string]any{"name": in["name"]})
	writeJSON(w, 200, a.notificationOut(int(id)))
}

func (a *app) updateNotification(w http.ResponseWriter, r *http.Request, admin user) {
	id := pathInt(r, "id")
	var in map[string]any
	if !decodeJSON(w, r, &in) {
		return
	}
	_, _ = a.db.Exec(`UPDATE notification_configs SET name=COALESCE(?, name), provider=COALESCE(?, provider), hook_url_enc=COALESCE(?, hook_url_enc), secret_enc=COALESCE(?, secret_enc), is_active=COALESCE(?, is_active), description=COALESCE(?, description), updated_at=CURRENT_TIMESTAMP WHERE id=?`, nullableStr(in["name"]), nullableStr(in["provider"]), a.encryptSecret(str(in["hook_url"])), a.encryptSecret(str(in["secret"])), nullableBool(in["is_active"]), nullableStr(in["description"]), id)
	a.audit(&admin.ID, "update_notification_config", "notification_configs", map[string]any{"config_id": id})
	writeJSON(w, 200, a.notificationOut(id))
}

func (a *app) testNotification(w http.ResponseWriter, r *http.Request, admin user) {
	id := pathInt(r, "id")
	row := rowMap(a.db, `SELECT hook_url_enc, secret_enc FROM notification_configs WHERE id=?`, []string{"hook_url_enc", "secret_enc"}, id)
	if row == nil {
		writeError(w, 404, "Notification config not found")
		return
	}
	hookURL := a.decryptSecret(str(row["hook_url_enc"]))
	secret := a.decryptSecret(str(row["secret_enc"]))
	if err := sendDingTalk(hookURL, secret, "HP-Deploy 通知测试：配置验证成功。"); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	a.audit(&admin.ID, "test_notification_config", "notification_configs", map[string]any{"config_id": id})
	writeJSON(w, 200, map[string]any{"ok": true, "message": "测试消息已发送"})
}

func (a *app) deleteNotification(w http.ResponseWriter, r *http.Request, admin user) {
	id := pathInt(r, "id")
	_, _ = a.db.Exec(`DELETE FROM notification_configs WHERE id=?`, id)
	a.audit(&admin.ID, "delete_notification_config", "notification_configs", map[string]any{"config_id": id})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (a *app) notificationOut(id int) map[string]any {
	row := rowMap(a.db, `SELECT id, name, provider, secret_enc, is_active, description, created_at FROM notification_configs WHERE id=?`, []string{"id", "name", "provider", "secret_enc", "is_active", "description", "created_at"}, id)
	if row == nil {
		return map[string]any{}
	}
	row["hook_url_masked"] = "已配置"
	row["secret_set"] = row["secret_enc"] != nil && row["secret_enc"] != ""
	delete(row, "secret_enc")
	return row
}

func sendDingTalk(hookURL, secret, text string) error {
	if hookURL == "" {
		return fmt.Errorf("hookUrl 不能为空")
	}
	return postDingTalk(hookURL, secret, map[string]any{"msgtype": "text", "text": map[string]any{"content": text}})
}

func (a *app) notifyExecution(executionID int, stage string) {
	row := rowMap(a.db, `SELECT e.id, e.task_id, e.status, e.started_at, e.finished_at, e.summary, t.name FROM executions e JOIN tasks t ON t.id=e.task_id WHERE e.id=?`, []string{"id", "task_id", "status", "started_at", "finished_at", "summary", "task_name"}, executionID)
	if row == nil {
		return
	}
	taskID := intVal(row["task_id"], 0)
	configIDs := queryIDs(a.db, `SELECT notification_config_id FROM task_notification_rel WHERE task_id=?`, taskID)
	if len(configIDs) == 0 {
		return
	}
	title := fmt.Sprintf("HP-Deploy %s: %v", stage, row["task_name"])
	content := fmt.Sprintf("### %s\n\n- 任务: %v\n\n- 执行 ID: %v\n\n- 状态: %v\n\n- 开始时间: %v", title, row["task_name"], row["id"], row["status"], row["started_at"])
	if row["finished_at"] != nil {
		content += fmt.Sprintf("\n\n- 结束时间: %v", row["finished_at"])
	}
	if row["summary"] != nil {
		content += fmt.Sprintf("\n\n- 摘要: %v", row["summary"])
	}
	for _, id := range configIDs {
		cfg := rowMap(a.db, `SELECT provider, hook_url_enc, secret_enc, is_active FROM notification_configs WHERE id=?`, []string{"provider", "hook_url_enc", "secret_enc", "is_active"}, id)
		if cfg == nil || !boolVal(cfg["is_active"], false) {
			continue
		}
		provider := str(cfg["provider"])
		if provider == "dingding" || provider == "dingtalk" {
			if err := sendDingTalkMarkdown(a.decryptSecret(str(cfg["hook_url_enc"])), a.decryptSecret(str(cfg["secret_enc"])), title, content); err != nil {
				log.Printf("notification execution=%d config=%d failed: %v", executionID, id, err)
				a.audit(nil, "notification_failed", "notification_configs", map[string]any{"execution_id": executionID, "config_id": id, "error": err.Error()})
			}
		}
	}
}

func sendDingTalkMarkdown(hookURL, secret, title, markdown string) error {
	if hookURL == "" {
		return fmt.Errorf("hookUrl 不能为空")
	}
	return postDingTalk(hookURL, secret, map[string]any{"msgtype": "markdown", "markdown": map[string]any{"title": title, "text": markdown}})
}

func postDingTalk(hookURL, secret string, payload map[string]any) error {
	target := signedDingTalkURL(hookURL, secret)
	body, _ := json.Marshal(payload)
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Post(target, "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("钉钉返回 HTTP %d: %s", resp.StatusCode, string(raw))
	}
	var result struct {
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if len(raw) > 0 && json.Unmarshal(raw, &result) == nil && result.ErrCode != 0 {
		return fmt.Errorf("钉钉返回 errcode=%d errmsg=%s", result.ErrCode, result.ErrMsg)
	}
	return nil
}

func signedDingTalkURL(hookURL, secret string) string {
	if secret == "" {
		return hookURL
	}
	ts := time.Now().UnixMilli()
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(fmt.Sprintf("%d\n%s", ts, secret)))
	sign := url.QueryEscape(base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	sep := "?"
	if bytes.Contains([]byte(hookURL), []byte("?")) {
		sep = "&"
	}
	return fmt.Sprintf("%s%stimestamp=%d&sign=%s", hookURL, sep, ts, sign)
}
