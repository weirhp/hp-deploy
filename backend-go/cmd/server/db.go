package main

import "golang.org/x/crypto/bcrypt"

func (a *app) initSchema() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS users (id INTEGER PRIMARY KEY, username TEXT UNIQUE NOT NULL, password_hash TEXT NOT NULL, role TEXT DEFAULT 'user', is_active BOOLEAN DEFAULT 1, must_change_password BOOLEAN DEFAULT 0, failed_login_count INTEGER DEFAULT 0, locked_until DATETIME, created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE IF NOT EXISTS task_groups (id INTEGER PRIMARY KEY, name TEXT UNIQUE NOT NULL, description TEXT, created_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE IF NOT EXISTS user_task_group (user_id INTEGER NOT NULL, task_group_id INTEGER NOT NULL, PRIMARY KEY(user_id, task_group_id))`,
		`CREATE TABLE IF NOT EXISTS ssh_keys (id INTEGER PRIMARY KEY, name TEXT UNIQUE NOT NULL, private_key_enc TEXT NOT NULL, passphrase_enc TEXT, public_key TEXT NOT NULL, fingerprint TEXT, description TEXT, created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE IF NOT EXISTS hosts (id INTEGER PRIMARY KEY, name TEXT UNIQUE NOT NULL, address TEXT NOT NULL, port INTEGER DEFAULT 22, username TEXT NOT NULL, auth_type TEXT DEFAULT 'password', credential_id INTEGER, password_enc TEXT, private_key_enc TEXT, is_bastion BOOLEAN DEFAULT 0, bastion_host_id INTEGER, description TEXT, created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE IF NOT EXISTS notification_configs (id INTEGER PRIMARY KEY, name TEXT UNIQUE NOT NULL, provider TEXT DEFAULT 'dingding', hook_url_enc TEXT NOT NULL, secret_enc TEXT, is_active BOOLEAN DEFAULT 1, description TEXT, created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE IF NOT EXISTS api_keys (id INTEGER PRIMARY KEY, name TEXT UNIQUE NOT NULL, key_hash TEXT UNIQUE NOT NULL, key_prefix TEXT NOT NULL, is_active BOOLEAN DEFAULT 1, description TEXT, last_used_at DATETIME, created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE IF NOT EXISTS tasks (id INTEGER PRIMARY KEY, name TEXT UNIQUE NOT NULL, description TEXT, script TEXT NOT NULL, work_dir TEXT, timeout_sec INTEGER DEFAULT 1800, run_mode TEXT DEFAULT 'parallel', history_keep_count INTEGER DEFAULT 200, created_by INTEGER, created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE IF NOT EXISTS task_host (task_id INTEGER NOT NULL, host_id INTEGER NOT NULL, PRIMARY KEY(task_id, host_id))`,
		`CREATE TABLE IF NOT EXISTS task_group_rel (task_id INTEGER NOT NULL, task_group_id INTEGER NOT NULL, PRIMARY KEY(task_id, task_group_id))`,
		`CREATE TABLE IF NOT EXISTS task_notification_rel (task_id INTEGER NOT NULL, notification_config_id INTEGER NOT NULL, PRIMARY KEY(task_id, notification_config_id))`,
		`CREATE TABLE IF NOT EXISTS api_key_task_rel (api_key_id INTEGER NOT NULL, task_id INTEGER NOT NULL, PRIMARY KEY(api_key_id, task_id))`,
		`CREATE TABLE IF NOT EXISTS task_log_paths (id INTEGER PRIMARY KEY, task_id INTEGER NOT NULL, host_id INTEGER, path TEXT NOT NULL, alias TEXT)`,
		`CREATE TABLE IF NOT EXISTS task_params (id INTEGER PRIMARY KEY, task_id INTEGER NOT NULL, key TEXT NOT NULL, label TEXT NOT NULL, type TEXT DEFAULT 'text', source_task_id INTEGER, required BOOLEAN DEFAULT 0, default_value TEXT, options_json TEXT, multiple BOOLEAN DEFAULT 0, sort_order INTEGER DEFAULT 0)`,
		`CREATE TABLE IF NOT EXISTS executions (id INTEGER PRIMARY KEY, task_id INTEGER NOT NULL, triggered_by INTEGER, status TEXT DEFAULT 'pending', started_at DATETIME, finished_at DATETIME, exit_code INTEGER, summary TEXT, params_json TEXT)`,
		`CREATE TABLE IF NOT EXISTS execution_hosts (id INTEGER PRIMARY KEY, execution_id INTEGER NOT NULL, host_id INTEGER NOT NULL, status TEXT DEFAULT 'pending', exit_code INTEGER, started_at DATETIME, finished_at DATETIME, log_file_path TEXT)`,
		`CREATE TABLE IF NOT EXISTS execution_log_chunks (id INTEGER PRIMARY KEY, execution_host_id INTEGER NOT NULL, seq INTEGER NOT NULL, ts DATETIME DEFAULT CURRENT_TIMESTAMP, stream TEXT, content TEXT)`,
		`CREATE TABLE IF NOT EXISTS health_checks (id INTEGER PRIMARY KEY, name TEXT UNIQUE NOT NULL, url TEXT NOT NULL, expected_content TEXT, enabled BOOLEAN DEFAULT 1, interval_seconds INTEGER DEFAULT 60, timeout_seconds INTEGER DEFAULT 10, confirmation_delay_seconds INTEGER DEFAULT 10, task_id INTEGER, status TEXT DEFAULT 'unknown', last_checked_at DATETIME, last_success_at DATETIME, last_failure_at DATETIME, last_error TEXT, last_http_code INTEGER, last_latency_ms INTEGER, last_failure_notified_at DATETIME, last_recovery_notified_at DATETIME, repeat_notify_interval_seconds INTEGER DEFAULT 1800, notify_on_recovery BOOLEAN DEFAULT 1, created_by INTEGER, created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE IF NOT EXISTS health_check_notification_rel (health_check_id INTEGER NOT NULL, notification_config_id INTEGER NOT NULL, PRIMARY KEY(health_check_id, notification_config_id))`,
		`CREATE TABLE IF NOT EXISTS health_check_records (id INTEGER PRIMARY KEY, health_check_id INTEGER NOT NULL, status TEXT NOT NULL, http_code INTEGER, latency_ms INTEGER, error_message TEXT, matched BOOLEAN DEFAULT 0, checked_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE INDEX IF NOT EXISTS idx_health_check_records_checked_at ON health_check_records(checked_at)`,
		`CREATE TABLE IF NOT EXISTS system_settings (key TEXT PRIMARY KEY, value TEXT, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE IF NOT EXISTS audit_logs (id INTEGER PRIMARY KEY, user_id INTEGER, action TEXT NOT NULL, target TEXT, detail TEXT, created_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE INDEX IF NOT EXISTS idx_audit_logs_created_at ON audit_logs(created_at)`,
	}
	for _, stmt := range stmts {
		if _, err := a.db.Exec(stmt); err != nil {
			return err
		}
	}
	if err := a.ensureHostBastionColumns(); err != nil {
		return err
	}
	if _, err := a.db.Exec(`UPDATE users SET failed_login_count=0 WHERE failed_login_count IS NULL`); err != nil {
		return err
	}
	if _, err := a.db.Exec(`INSERT OR IGNORE INTO system_settings(key, value) VALUES('max_concurrent_executions', '2')`); err != nil {
		return err
	}
	if _, err := a.db.Exec(`INSERT OR IGNORE INTO system_settings(key, value) VALUES('health_check_history_retention_days', '3')`); err != nil {
		return err
	}
	_, err := a.db.Exec(`INSERT OR IGNORE INTO system_settings(key, value) VALUES('audit_log_retention_days', '30')`)
	return err
}

func (a *app) ensureHostBastionColumns() error {
	if !a.columnExists("hosts", "is_bastion") {
		if _, err := a.db.Exec(`ALTER TABLE hosts ADD COLUMN is_bastion BOOLEAN DEFAULT 0`); err != nil {
			return err
		}
	}
	if !a.columnExists("hosts", "bastion_host_id") {
		if _, err := a.db.Exec(`ALTER TABLE hosts ADD COLUMN bastion_host_id INTEGER`); err != nil {
			return err
		}
	}
	return nil
}

func (a *app) columnExists(table, column string) bool {
	rows, err := a.db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, typ string
		var notNull int
		var defaultValue any
		var pk int
		if rows.Scan(&cid, &name, &typ, &notNull, &defaultValue, &pk) == nil && name == column {
			return true
		}
	}
	return false
}

func (a *app) bootstrapAdmin(username, password string) error {
	var count int
	if err := a.db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = a.db.Exec(`INSERT INTO users(username, password_hash, role, is_active, must_change_password, failed_login_count, locked_until) VALUES(?, ?, 'admin', 1, 1, 0, NULL)`, username, string(hash))
	return err
}
