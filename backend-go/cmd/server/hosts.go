package main

import "net/http"

func (a *app) listHosts(w http.ResponseWriter, r *http.Request, admin user) {
	ids := queryIDs(a.db, `SELECT id FROM hosts ORDER BY id DESC`)
	out := []any{}
	for _, id := range ids {
		out = append(out, a.hostOut(id))
	}
	writeJSON(w, 200, out)
}

func (a *app) createHost(w http.ResponseWriter, r *http.Request, admin user) {
	var in map[string]any
	if !decodeJSON(w, r, &in) {
		return
	}
	res, err := a.db.Exec(`INSERT INTO hosts(name, address, port, username, auth_type, credential_id, password_enc, private_key_enc, description) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		str(in["name"]), str(in["address"]), intVal(in["port"], 22), str(in["username"]), defaultStr(str(in["auth_type"]), "password"), nullableInt(in["credential_id"]), a.encryptSecret(str(in["password"])), a.encryptSecret(str(in["private_key"])), nullableStr(in["description"]))
	if err != nil {
		writeError(w, 409, err.Error())
		return
	}
	id, _ := res.LastInsertId()
	a.audit(&admin.ID, "create_host", "hosts", map[string]any{"name": in["name"]})
	writeJSON(w, 200, a.hostOut(int(id)))
}

func (a *app) updateHost(w http.ResponseWriter, r *http.Request, admin user) {
	id := pathInt(r, "id")
	var in map[string]any
	if !decodeJSON(w, r, &in) {
		return
	}
	_, _ = a.db.Exec(`UPDATE hosts SET name=COALESCE(?, name), address=COALESCE(?, address), port=COALESCE(?, port), username=COALESCE(?, username), auth_type=COALESCE(?, auth_type), credential_id=?, description=COALESCE(?, description), updated_at=CURRENT_TIMESTAMP WHERE id=?`,
		nullableStr(in["name"]), nullableStr(in["address"]), nullableInt(in["port"]), nullableStr(in["username"]), nullableStr(in["auth_type"]), nullableInt(in["credential_id"]), nullableStr(in["description"]), id)
	if v := str(in["password"]); v != "" {
		_, _ = a.db.Exec(`UPDATE hosts SET password_enc=? WHERE id=?`, a.encryptSecret(v), id)
	}
	if v := str(in["private_key"]); v != "" {
		_, _ = a.db.Exec(`UPDATE hosts SET private_key_enc=? WHERE id=?`, a.encryptSecret(v), id)
	}
	a.audit(&admin.ID, "update_host", "hosts", map[string]any{"host_id": id})
	writeJSON(w, 200, a.hostOut(id))
}

func (a *app) deleteHost(w http.ResponseWriter, r *http.Request, admin user) {
	id := pathInt(r, "id")
	_, _ = a.db.Exec(`DELETE FROM hosts WHERE id=?`, id)
	a.audit(&admin.ID, "delete_host", "hosts", map[string]any{"host_id": id})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (a *app) hostOut(id int) map[string]any {
	row := rowMap(a.db, `SELECT id, name, address, port, username, auth_type, credential_id, description FROM hosts WHERE id=?`, []string{"id", "name", "address", "port", "username", "auth_type", "credential_id", "description"}, id)
	if row == nil {
		return map[string]any{}
	}
	if credID, ok := row["credential_id"].(int64); ok && credID > 0 {
		row["credential"] = rowMap(a.db, `SELECT id, name, public_key, fingerprint, description, created_at FROM ssh_keys WHERE id=?`, []string{"id", "name", "public_key", "fingerprint", "description", "created_at"}, credID)
	} else {
		row["credential"] = nil
	}
	return row
}
