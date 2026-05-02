package main

import (
	"fmt"
	"strings"
)

func (a *app) visibleTaskWhere(actor actor) (string, []any) {
	if actor.apiKey != nil {
		return `id IN (SELECT task_id FROM api_key_task_rel WHERE api_key_id=?)`, []any{*actor.apiKey}
	}
	if actor.user != nil && actor.user.Role != "admin" {
		return `id IN (
			SELECT r.task_id
			FROM task_group_rel r
			JOIN user_task_group ug ON ug.task_group_id = r.task_group_id
			WHERE ug.user_id = ?
		)`, []any{actor.user.ID}
	}
	return "1=1", nil
}

func (a *app) ensureTaskVisible(actor actor, taskID int) bool {
	where, args := a.visibleTaskWhere(actor)
	args = append(args, taskID)
	var count int
	_ = a.db.QueryRow("SELECT COUNT(*) FROM tasks WHERE "+where+" AND id=?", args...).Scan(&count)
	return count > 0
}

func appendWhere(base []string, extra string) []string {
	if strings.TrimSpace(extra) == "" {
		return base
	}
	return append(base, fmt.Sprintf("(%s)", extra))
}
