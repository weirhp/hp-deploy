package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type emailNotificationConfig struct {
	SMTPHost string   `json:"smtp_host"`
	SMTPPort int      `json:"smtp_port"`
	Username string   `json:"username"`
	From     string   `json:"from"`
	To       []string `json:"to"`
	TLSMode  string   `json:"tls_mode"`
}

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
	provider := normalizeNotificationProvider(defaultStr(str(in["provider"]), "dingding"))
	hookPayload, err := notificationHookPayload(provider, in)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	res, err := a.db.Exec(`INSERT INTO notification_configs(name, provider, hook_url_enc, secret_enc, is_active, description) VALUES(?, ?, ?, ?, ?, ?)`, str(in["name"]), provider, a.encryptSecret(hookPayload), a.encryptSecret(str(in["secret"])), boolVal(in["is_active"], true), nullableStr(in["description"]))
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
	current := rowMap(a.db, `SELECT provider FROM notification_configs WHERE id=?`, []string{"provider"}, id)
	if current == nil {
		writeError(w, 404, "Notification config not found")
		return
	}
	provider := ""
	if value := str(in["provider"]); value != "" {
		provider = normalizeNotificationProvider(value)
	}
	var hookEnc *string
	if _, ok := in["hook_url"]; ok {
		hookPayload, err := notificationHookPayload(defaultStr(provider, "dingding"), in)
		if err != nil {
			writeError(w, 400, err.Error())
			return
		}
		hookEnc = a.encryptSecret(hookPayload)
	} else if _, ok := in["email"]; ok {
		hookPayload, err := notificationHookPayload(defaultStr(provider, "email"), in)
		if err != nil {
			writeError(w, 400, err.Error())
			return
		}
		hookEnc = a.encryptSecret(hookPayload)
	}
	if provider != "" && provider != normalizeNotificationProvider(str(current["provider"])) && hookEnc == nil {
		writeError(w, 400, "切换渠道类型时必须填写对应通知配置")
		return
	}
	_, _ = a.db.Exec(`UPDATE notification_configs SET name=COALESCE(?, name), provider=COALESCE(?, provider), hook_url_enc=COALESCE(?, hook_url_enc), secret_enc=COALESCE(?, secret_enc), is_active=COALESCE(?, is_active), description=COALESCE(?, description), updated_at=CURRENT_TIMESTAMP WHERE id=?`, nullableStr(in["name"]), nullableStr(provider), hookEnc, a.encryptSecret(str(in["secret"])), nullableBool(in["is_active"]), nullableStr(in["description"]), id)
	a.audit(&admin.ID, "update_notification_config", "notification_configs", map[string]any{"config_id": id})
	writeJSON(w, 200, a.notificationOut(id))
}

func (a *app) testNotification(w http.ResponseWriter, r *http.Request, admin user) {
	id := pathInt(r, "id")
	row := rowMap(a.db, `SELECT provider, hook_url_enc, secret_enc FROM notification_configs WHERE id=?`, []string{"provider", "hook_url_enc", "secret_enc"}, id)
	if row == nil {
		writeError(w, 404, "Notification config not found")
		return
	}
	hookURL := a.decryptSecret(str(row["hook_url_enc"]))
	secret := a.decryptSecret(str(row["secret_enc"]))
	if err := sendNotification(normalizeNotificationProvider(str(row["provider"])), hookURL, secret, "HP-Deploy 通知测试", "HP-Deploy 通知测试：配置验证成功。"); err != nil {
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
	row := rowMap(a.db, `SELECT id, name, provider, hook_url_enc, secret_enc, is_active, description, created_at FROM notification_configs WHERE id=?`, []string{"id", "name", "provider", "hook_url_enc", "secret_enc", "is_active", "description", "created_at"}, id)
	if row == nil {
		return map[string]any{}
	}
	provider := normalizeNotificationProvider(str(row["provider"]))
	row["provider"] = provider
	row["hook_url_masked"] = notificationTargetMasked(provider, a.decryptSecret(str(row["hook_url_enc"])))
	row["secret_set"] = row["secret_enc"] != nil && row["secret_enc"] != ""
	if provider == "email" {
		if cfg, err := parseEmailNotificationConfig(a.decryptSecret(str(row["hook_url_enc"]))); err == nil {
			row["email"] = map[string]any{
				"smtp_host": cfg.SMTPHost,
				"smtp_port": cfg.SMTPPort,
				"username":  cfg.Username,
				"from":      cfg.From,
				"to":        strings.Join(cfg.To, "\n"),
				"tls_mode":  cfg.TLSMode,
			}
		}
	}
	delete(row, "secret_enc")
	delete(row, "hook_url_enc")
	return row
}

func normalizeNotificationProvider(provider string) string {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "dingtalk":
		return "dingding"
	case "feishu", "lark":
		return "feishu"
	case "email", "mail":
		return "email"
	default:
		return "dingding"
	}
}

func notificationHookPayload(provider string, in map[string]any) (string, error) {
	if provider == "email" {
		cfg, err := emailConfigFromInput(in)
		if err != nil {
			return "", err
		}
		raw, _ := json.Marshal(cfg)
		return string(raw), nil
	}
	hookURL := strings.TrimSpace(str(in["hook_url"]))
	if hookURL == "" {
		return "", fmt.Errorf("hookUrl 不能为空")
	}
	return hookURL, nil
}

func notificationTargetMasked(provider, payload string) string {
	if payload == "" {
		return "未配置"
	}
	if provider == "email" {
		cfg, err := parseEmailNotificationConfig(payload)
		if err != nil || len(cfg.To) == 0 {
			return "已配置"
		}
		return maskEmailList(cfg.To)
	}
	return "已配置"
}

func sendNotification(provider, payload, secret, title, markdown string) error {
	switch normalizeNotificationProvider(provider) {
	case "feishu":
		return sendFeishu(payload, secret, plainNotificationText(title, markdown))
	case "email":
		return sendEmailNotification(payload, secret, title, markdown)
	default:
		return sendDingTalkMarkdown(payload, secret, title, markdown)
	}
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
		if err := sendNotification(str(cfg["provider"]), a.decryptSecret(str(cfg["hook_url_enc"])), a.decryptSecret(str(cfg["secret_enc"])), title, content); err != nil {
			log.Printf("notification execution=%d config=%d failed: %v", executionID, id, err)
			a.audit(nil, "notification_failed", "notification_configs", map[string]any{"execution_id": executionID, "config_id": id, "error": err.Error()})
		}
	}
}

func sendDingTalkMarkdown(hookURL, secret, title, markdown string) error {
	if hookURL == "" {
		return fmt.Errorf("hookUrl 不能为空")
	}
	return postDingTalk(hookURL, secret, map[string]any{"msgtype": "markdown", "markdown": map[string]any{"title": title, "text": markdown}})
}

func sendFeishu(hookURL, secret, text string) error {
	if hookURL == "" {
		return fmt.Errorf("hookUrl 不能为空")
	}
	payload := map[string]any{"msg_type": "text", "content": map[string]any{"text": text}}
	if secret != "" {
		ts := time.Now().Unix()
		payload["timestamp"] = strconv.FormatInt(ts, 10)
		payload["sign"] = signedFeishuValue(ts, secret)
	}
	body, _ := json.Marshal(payload)
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Post(hookURL, "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("飞书返回 HTTP %d: %s", resp.StatusCode, string(raw))
	}
	var result struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if len(raw) > 0 && json.Unmarshal(raw, &result) == nil && result.Code != 0 {
		return fmt.Errorf("飞书返回 code=%d msg=%s", result.Code, result.Msg)
	}
	return nil
}

func signedFeishuValue(timestamp int64, secret string) string {
	key := fmt.Sprintf("%d\n%s", timestamp, secret)
	mac := hmac.New(sha256.New, []byte(key))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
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

func emailConfigFromInput(in map[string]any) (emailNotificationConfig, error) {
	source, _ := in["email"].(map[string]any)
	if source == nil {
		source = in
	}
	cfg := emailNotificationConfig{
		SMTPHost: strings.TrimSpace(str(source["smtp_host"])),
		SMTPPort: intVal(source["smtp_port"], 587),
		Username: strings.TrimSpace(str(source["username"])),
		From:     strings.TrimSpace(str(source["from"])),
		To:       parseEmailRecipients(source["to"]),
		TLSMode:  defaultStr(strings.ToLower(strings.TrimSpace(str(source["tls_mode"]))), "starttls"),
	}
	if cfg.SMTPHost == "" {
		return cfg, fmt.Errorf("SMTP 主机不能为空")
	}
	if cfg.SMTPPort < 1 || cfg.SMTPPort > 65535 {
		return cfg, fmt.Errorf("SMTP 端口不合法")
	}
	if cfg.From == "" {
		return cfg, fmt.Errorf("发件人不能为空")
	}
	if len(cfg.To) == 0 {
		return cfg, fmt.Errorf("收件人不能为空")
	}
	if cfg.TLSMode != "none" && cfg.TLSMode != "starttls" && cfg.TLSMode != "ssl" {
		return cfg, fmt.Errorf("SMTP 加密方式不合法")
	}
	return cfg, nil
}

func parseEmailNotificationConfig(raw string) (emailNotificationConfig, error) {
	var cfg emailNotificationConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return cfg, err
	}
	if cfg.SMTPPort == 0 {
		cfg.SMTPPort = 587
	}
	if cfg.TLSMode == "" {
		cfg.TLSMode = "starttls"
	}
	return cfg, nil
}

func parseEmailRecipients(v any) []string {
	switch x := v.(type) {
	case []any:
		out := make([]string, 0, len(x))
		for _, item := range x {
			if s := strings.TrimSpace(str(item)); s != "" {
				out = append(out, s)
			}
		}
		return out
	case []string:
		out := make([]string, 0, len(x))
		for _, item := range x {
			if s := strings.TrimSpace(item); s != "" {
				out = append(out, s)
			}
		}
		return out
	default:
		parts := strings.FieldsFunc(str(v), func(r rune) bool {
			return r == ',' || r == ';' || r == '\n' || r == '\r'
		})
		out := make([]string, 0, len(parts))
		for _, item := range parts {
			if s := strings.TrimSpace(item); s != "" {
				out = append(out, s)
			}
		}
		return out
	}
}

func sendEmailNotification(rawConfig, password, subject, markdown string) error {
	cfg, err := parseEmailNotificationConfig(rawConfig)
	if err != nil {
		return fmt.Errorf("邮件配置解析失败: %w", err)
	}
	if cfg.SMTPHost == "" || cfg.From == "" || len(cfg.To) == 0 {
		return fmt.Errorf("邮件配置不完整")
	}
	addr := net.JoinHostPort(cfg.SMTPHost, strconv.Itoa(cfg.SMTPPort))
	message := buildEmailMessage(cfg.From, cfg.To, subject, plainNotificationText(subject, markdown))
	var auth smtp.Auth
	if cfg.Username != "" {
		auth = smtp.PlainAuth("", cfg.Username, password, cfg.SMTPHost)
	}
	switch cfg.TLSMode {
	case "ssl":
		return sendEmailImplicitTLS(addr, cfg.SMTPHost, auth, cfg.From, cfg.To, message)
	case "none":
		return smtp.SendMail(addr, auth, cfg.From, cfg.To, message)
	default:
		return sendEmailStartTLS(addr, cfg.SMTPHost, auth, cfg.From, cfg.To, message)
	}
}

func sendEmailStartTLS(addr, serverName string, auth smtp.Auth, from string, to []string, message []byte) error {
	conn, err := net.DialTimeout("tcp", addr, 8*time.Second)
	if err != nil {
		return err
	}
	client, err := smtp.NewClient(conn, serverName)
	if err != nil {
		return err
	}
	defer client.Close()
	if ok, _ := client.Extension("STARTTLS"); !ok {
		return fmt.Errorf("SMTP 服务器不支持 STARTTLS")
	}
	if err := client.StartTLS(&tls.Config{ServerName: serverName, MinVersion: tls.VersionTLS12}); err != nil {
		return err
	}
	return sendEmailWithClient(client, auth, from, to, message)
}

func sendEmailImplicitTLS(addr, serverName string, auth smtp.Auth, from string, to []string, message []byte) error {
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 8 * time.Second}, "tcp", addr, &tls.Config{ServerName: serverName, MinVersion: tls.VersionTLS12})
	if err != nil {
		return err
	}
	client, err := smtp.NewClient(conn, serverName)
	if err != nil {
		return err
	}
	defer client.Close()
	return sendEmailWithClient(client, auth, from, to, message)
}

func sendEmailWithClient(client *smtp.Client, auth smtp.Auth, from string, to []string, message []byte) error {
	if auth != nil {
		if err := client.Auth(auth); err != nil {
			return err
		}
	}
	if err := client.Mail(from); err != nil {
		return err
	}
	for _, recipient := range to {
		if err := client.Rcpt(recipient); err != nil {
			return err
		}
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := writer.Write(message); err != nil {
		_ = writer.Close()
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	return client.Quit()
}

func buildEmailMessage(from string, to []string, subject, body string) []byte {
	headers := []string{
		"From: " + from,
		"To: " + strings.Join(to, ", "),
		"Subject: " + encodeMailHeader(subject),
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"Content-Transfer-Encoding: 8bit",
	}
	return []byte(strings.Join(headers, "\r\n") + "\r\n\r\n" + body)
}

func encodeMailHeader(value string) string {
	if value == "" {
		return ""
	}
	return "=?UTF-8?B?" + base64.StdEncoding.EncodeToString([]byte(value)) + "?="
}

func plainNotificationText(title, markdown string) string {
	text := strings.ReplaceAll(markdown, "\r\n", "\n")
	text = strings.ReplaceAll(text, "### ", "")
	text = strings.ReplaceAll(text, "\n\n- ", "\n- ")
	text = strings.TrimSpace(text)
	if text == "" {
		return title
	}
	return text
}

func maskEmailList(items []string) string {
	masked := make([]string, 0, len(items))
	for _, item := range items {
		parts := strings.Split(item, "@")
		if len(parts) != 2 || parts[0] == "" {
			masked = append(masked, "已配置")
			continue
		}
		name := []rune(parts[0])
		prefix := string(name[0])
		if len(name) > 2 {
			prefix = string(name[:2])
		}
		masked = append(masked, prefix+"***@"+parts[1])
	}
	return strings.Join(masked, ", ")
}
