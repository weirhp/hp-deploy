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
	isBastion := boolVal(in["is_bastion"], false)
	bastionID := nullableInt(in["bastion_host_id"])
	if isBastion {
		bastionID = nil
	}
	if err := a.validateBastionSettings(0, isBastion, bastionID); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	res, err := a.db.Exec(`INSERT INTO hosts(name, address, port, username, auth_type, credential_id, password_enc, private_key_enc, is_bastion, bastion_host_id, description) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		str(in["name"]), str(in["address"]), intVal(in["port"], 22), str(in["username"]), defaultStr(str(in["auth_type"]), "password"), nullableInt(in["credential_id"]), a.encryptSecret(str(in["password"])), a.encryptSecret(str(in["private_key"])), isBastion, bastionID, nullableStr(in["description"]))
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
	isBastion, bastionID := a.hostBastionSettings(id)
	if _, ok := in["is_bastion"]; ok {
		isBastion = boolVal(in["is_bastion"], false)
	}
	if _, ok := in["bastion_host_id"]; ok {
		bastionID = nullableInt(in["bastion_host_id"])
	}
	if isBastion {
		bastionID = nil
	}
	if err := a.validateBastionSettings(id, isBastion, bastionID); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	_, _ = a.db.Exec(`UPDATE hosts SET name=COALESCE(?, name), address=COALESCE(?, address), port=COALESCE(?, port), username=COALESCE(?, username), auth_type=COALESCE(?, auth_type), description=COALESCE(?, description), updated_at=CURRENT_TIMESTAMP WHERE id=?`,
		nullableStr(in["name"]), nullableStr(in["address"]), nullableInt(in["port"]), nullableStr(in["username"]), nullableStr(in["auth_type"]), nullableStr(in["description"]), id)
	if _, ok := in["credential_id"]; ok {
		_, _ = a.db.Exec(`UPDATE hosts SET credential_id=? WHERE id=?`, nullableInt(in["credential_id"]), id)
	}
	if _, ok := in["is_bastion"]; ok {
		_, _ = a.db.Exec(`UPDATE hosts SET is_bastion=? WHERE id=?`, isBastion, id)
	}
	if _, ok := in["bastion_host_id"]; ok {
		_, _ = a.db.Exec(`UPDATE hosts SET bastion_host_id=? WHERE id=?`, bastionID, id)
	}
	_, _ = a.db.Exec(`UPDATE hosts SET bastion_host_id=NULL WHERE id=? AND is_bastion=1`, id)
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
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, 500, "删除主机失败: "+err.Error())
		return
	}
	defer func() { _ = tx.Rollback() }()

	var exists int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM hosts WHERE id=?`, id).Scan(&exists); err != nil {
		writeError(w, 500, "删除主机失败: "+err.Error())
		return
	}
	if exists == 0 {
		writeError(w, 404, "主机不存在")
		return
	}
	var referenced int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM hosts WHERE bastion_host_id=?`, id).Scan(&referenced); err != nil {
		writeError(w, 500, "删除主机失败: "+err.Error())
		return
	}
	if referenced > 0 {
		writeError(w, 409, "该主机正被其他主机用作堡垒机，请先解除引用")
		return
	}
	var active int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM execution_hosts WHERE host_id=? AND status IN ('pending','running')`, id).Scan(&active); err != nil {
		writeError(w, 500, "删除主机失败: "+err.Error())
		return
	}
	if active > 0 {
		writeError(w, 409, "主机上有任务正在执行，请先取消执行后再删除")
		return
	}
	statements := []string{
		`UPDATE task_log_paths SET host_id=NULL WHERE host_id=?`,
		`DELETE FROM task_host WHERE host_id=?`,
		`DELETE FROM execution_log_chunks WHERE execution_host_id IN (SELECT id FROM execution_hosts WHERE host_id=?)`,
		`DELETE FROM execution_hosts WHERE host_id=?`,
	}
	for _, statement := range statements {
		if _, err := tx.Exec(statement, id); err != nil {
			writeError(w, 500, "删除主机失败: "+err.Error())
			return
		}
	}
	result, err := tx.Exec(`DELETE FROM hosts WHERE id=?`, id)
	if err != nil {
		writeError(w, 500, "删除主机失败: "+err.Error())
		return
	}
	if !oneRowAffected(result) {
		writeError(w, 404, "主机不存在")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, 500, "删除主机失败: "+err.Error())
		return
	}
	a.audit(&admin.ID, "delete_host", "hosts", map[string]any{"host_id": id})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (a *app) hostOut(id int) map[string]any {
	row := rowMap(a.db, `SELECT id, name, address, port, username, auth_type, credential_id, is_bastion, bastion_host_id, description FROM hosts WHERE id=?`, []string{"id", "name", "address", "port", "username", "auth_type", "credential_id", "is_bastion", "bastion_host_id", "description"}, id)
	if row == nil {
		return map[string]any{}
	}
	row["is_bastion"] = boolVal(row["is_bastion"], false)
	if credID, ok := row["credential_id"].(int64); ok && credID > 0 {
		row["credential"] = rowMap(a.db, `SELECT id, name, public_key, fingerprint, description, created_at FROM ssh_keys WHERE id=?`, []string{"id", "name", "public_key", "fingerprint", "description", "created_at"}, credID)
	} else {
		row["credential"] = nil
	}
	if bastionID, ok := row["bastion_host_id"].(int64); ok && bastionID > 0 {
		bastion := rowMap(a.db, `SELECT id, name, address, port, username, is_bastion FROM hosts WHERE id=?`, []string{"id", "name", "address", "port", "username", "is_bastion"}, bastionID)
		if bastion != nil {
			bastion["is_bastion"] = boolVal(bastion["is_bastion"], false)
		}
		row["bastion_host"] = bastion
	} else {
		row["bastion_host"] = nil
	}
	return row
}

func (a *app) hostBastionSettings(id int) (bool, *int) {
	var isBastion bool
	var bastionID *int
	_ = a.db.QueryRow(`SELECT is_bastion, bastion_host_id FROM hosts WHERE id=?`, id).Scan(&isBastion, &bastionID)
	return isBastion, bastionID
}

func (a *app) validateBastionSettings(hostID int, isBastion bool, bastionID *int) error {
	if isBastion && bastionID != nil {
		return httpError("Bastion hosts cannot use another bastion")
	}
	if bastionID == nil {
		return nil
	}
	if hostID > 0 && *bastionID == hostID {
		return httpError("Host cannot use itself as bastion")
	}
	var count int
	_ = a.db.QueryRow(`SELECT COUNT(*) FROM hosts WHERE id=? AND is_bastion=1 AND bastion_host_id IS NULL`, *bastionID).Scan(&count)
	if count == 0 {
		return httpError("Selected host is not an available bastion")
	}
	return nil
}
