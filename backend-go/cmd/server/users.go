package main

import (
	"net/http"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

func (a *app) listUsers(w http.ResponseWriter, r *http.Request, admin user) {
	ids := queryIDs(a.db, `SELECT id FROM users ORDER BY id DESC`)
	out := []any{}
	for _, id := range ids {
		out = append(out, a.userOut(id))
	}
	writeJSON(w, 200, out)
}

func (a *app) createUser(w http.ResponseWriter, r *http.Request, admin user) {
	var in struct {
		Username     string `json:"username"`
		Password     string `json:"password"`
		Role         string `json:"role"`
		IsActive     bool   `json:"is_active"`
		TaskGroupIDs []int  `json:"task_group_ids"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	res, err := a.db.Exec(`INSERT INTO users(username, password_hash, role, is_active, must_change_password, failed_login_count, locked_until) VALUES(?, ?, ?, ?, 1, 0, NULL)`, strings.TrimSpace(in.Username), string(hash), defaultStr(in.Role, "user"), in.IsActive)
	if err != nil {
		writeError(w, 409, err.Error())
		return
	}
	id, _ := res.LastInsertId()
	a.replaceInts("user_task_group", "user_id", int(id), "task_group_id", in.TaskGroupIDs)
	a.audit(&admin.ID, "create_user", "users", map[string]any{"username": in.Username})
	writeJSON(w, 200, a.userOut(int(id)))
}

func (a *app) updateUser(w http.ResponseWriter, r *http.Request, admin user) {
	id := pathInt(r, "id")
	var in struct {
		Role         *string `json:"role"`
		IsActive     *bool   `json:"is_active"`
		TaskGroupIDs []int   `json:"task_group_ids"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Role != nil {
		if id == admin.ID && *in.Role != "admin" {
			writeError(w, 400, "不可以降低自己的管理员权限")
			return
		}
		_, _ = a.db.Exec(`UPDATE users SET role=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`, *in.Role, id)
	}
	if in.IsActive != nil {
		_, _ = a.db.Exec(`UPDATE users SET is_active=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`, *in.IsActive, id)
	}
	if in.TaskGroupIDs != nil {
		a.replaceInts("user_task_group", "user_id", id, "task_group_id", in.TaskGroupIDs)
	}
	a.audit(&admin.ID, "update_user", "users", map[string]any{"user_id": id})
	writeJSON(w, 200, a.userOut(id))
}

func (a *app) resetPassword(w http.ResponseWriter, r *http.Request, admin user) {
	id := pathInt(r, "id")
	var in struct {
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	_, _ = a.db.Exec(`UPDATE users SET password_hash=?, must_change_password=1, updated_at=CURRENT_TIMESTAMP WHERE id=?`, string(hash), id)
	a.audit(&admin.ID, "reset_password", "users", map[string]any{"user_id": id})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (a *app) deleteUser(w http.ResponseWriter, r *http.Request, admin user) {
	id := pathInt(r, "id")
	if id == admin.ID {
		writeError(w, 400, "不可以删除当前登录用户")
		return
	}
	_, _ = a.db.Exec(`DELETE FROM users WHERE id=?`, id)
	a.audit(&admin.ID, "delete_user", "users", map[string]any{"user_id": id})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (a *app) userOut(id int) map[string]any {
	u, err := a.getUserByID(id)
	if err != nil {
		return map[string]any{}
	}
	return map[string]any{
		"id":                   u.ID,
		"username":             u.Username,
		"role":                 u.Role,
		"is_active":            u.IsActive,
		"must_change_password": u.MustChangePassword,
		"task_groups":          a.userGroups(id),
	}
}

func (a *app) userGroups(userID int) []map[string]any {
	return rowsMap(a.db, `SELECT g.id, g.name, g.description, g.created_at FROM task_groups g JOIN user_task_group ug ON ug.task_group_id=g.id WHERE ug.user_id=? ORDER BY g.name`, []string{"id", "name", "description", "created_at"}, userID)
}
