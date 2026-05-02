package main

import "net/http"

func (a *app) listTaskGroups(w http.ResponseWriter, r *http.Request, admin user) {
	writeRows(w, a.db, `SELECT id, name, description, created_at FROM task_groups ORDER BY id DESC`, []string{"id", "name", "description", "created_at"})
}

func (a *app) createTaskGroup(w http.ResponseWriter, r *http.Request, admin user) {
	var in struct {
		Name        string  `json:"name"`
		Description *string `json:"description"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	res, err := a.db.Exec(`INSERT INTO task_groups(name, description) VALUES(?, ?)`, in.Name, in.Description)
	if err != nil {
		writeError(w, 409, err.Error())
		return
	}
	id, _ := res.LastInsertId()
	a.audit(&admin.ID, "create_task_group", "task_groups", map[string]any{"name": in.Name})
	writeOne(w, a.db, `SELECT id, name, description, created_at FROM task_groups WHERE id=?`, []string{"id", "name", "description", "created_at"}, id)
}

func (a *app) updateTaskGroup(w http.ResponseWriter, r *http.Request, admin user) {
	id := pathInt(r, "id")
	var in struct {
		Name        string  `json:"name"`
		Description *string `json:"description"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	_, _ = a.db.Exec(`UPDATE task_groups SET name=COALESCE(?, name), description=? WHERE id=?`, nullableStr(in.Name), in.Description, id)
	a.audit(&admin.ID, "update_task_group", "task_groups", map[string]any{"group_id": id})
	writeOne(w, a.db, `SELECT id, name, description, created_at FROM task_groups WHERE id=?`, []string{"id", "name", "description", "created_at"}, id)
}

func (a *app) deleteTaskGroup(w http.ResponseWriter, r *http.Request, admin user) {
	id := pathInt(r, "id")
	_, _ = a.db.Exec(`DELETE FROM task_groups WHERE id=?`, id)
	a.audit(&admin.ID, "delete_task_group", "task_groups", map[string]any{"group_id": id})
	writeJSON(w, 200, map[string]any{"ok": true})
}
