package main

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
)

func (a *app) listAPIKeys(w http.ResponseWriter, r *http.Request, admin user) {
	ids := queryIDs(a.db, `SELECT id FROM api_keys ORDER BY id DESC`)
	out := []any{}
	for _, id := range ids {
		out = append(out, a.apiKeyOut(id))
	}
	writeJSON(w, 200, out)
}

func (a *app) createAPIKey(w http.ResponseWriter, r *http.Request, admin user) {
	var in struct {
		Name        string `json:"name"`
		IsActive    bool   `json:"is_active"`
		Description string `json:"description"`
		TaskIDs     []int  `json:"task_ids"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	key := "hpd_" + randomHex(32)
	hash := sha256.Sum256([]byte(key))
	res, err := a.db.Exec(`INSERT INTO api_keys(name, key_hash, key_prefix, is_active, description) VALUES(?, ?, ?, ?, ?)`, in.Name, hex.EncodeToString(hash[:]), key[:12], in.IsActive, nullableStr(in.Description))
	if err != nil {
		writeError(w, 409, err.Error())
		return
	}
	id, _ := res.LastInsertId()
	a.replaceInts("api_key_task_rel", "api_key_id", int(id), "task_id", in.TaskIDs)
	a.audit(&admin.ID, "create_api_key", "api_keys", map[string]any{"name": in.Name, "task_ids": in.TaskIDs})
	writeJSON(w, 200, map[string]any{"api_key": a.apiKeyOut(int(id)), "key": key})
}

func (a *app) updateAPIKey(w http.ResponseWriter, r *http.Request, admin user) {
	id := pathInt(r, "id")
	var in struct {
		Name        *string `json:"name"`
		IsActive    *bool   `json:"is_active"`
		Description *string `json:"description"`
		TaskIDs     []int   `json:"task_ids"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	_, _ = a.db.Exec(`UPDATE api_keys SET name=COALESCE(?, name), is_active=COALESCE(?, is_active), description=COALESCE(?, description), updated_at=CURRENT_TIMESTAMP WHERE id=?`, in.Name, in.IsActive, in.Description, id)
	if in.TaskIDs != nil {
		a.replaceInts("api_key_task_rel", "api_key_id", id, "task_id", in.TaskIDs)
	}
	a.audit(&admin.ID, "update_api_key", "api_keys", map[string]any{"api_key_id": id})
	writeJSON(w, 200, a.apiKeyOut(id))
}

func (a *app) deleteAPIKey(w http.ResponseWriter, r *http.Request, admin user) {
	id := pathInt(r, "id")
	_, _ = a.db.Exec(`DELETE FROM api_keys WHERE id=?`, id)
	a.audit(&admin.ID, "delete_api_key", "api_keys", map[string]any{"api_key_id": id})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (a *app) apiKeyOut(id int) map[string]any {
	row := rowMap(a.db, `SELECT id, name, key_prefix, is_active, description, last_used_at, created_at FROM api_keys WHERE id=?`, []string{"id", "name", "key_prefix", "is_active", "description", "last_used_at", "created_at"}, id)
	if row == nil {
		return map[string]any{}
	}
	row["tasks"] = rowsMap(a.db, `SELECT t.id, t.name FROM tasks t JOIN api_key_task_rel r ON r.task_id=t.id WHERE r.api_key_id=? ORDER BY t.name`, []string{"id", "name"}, id)
	return row
}
