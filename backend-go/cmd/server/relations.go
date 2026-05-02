package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
)

func (a *app) replaceInts(table, ownerCol string, ownerID int, itemCol string, ids []int) {
	_, _ = a.db.Exec(fmt.Sprintf("DELETE FROM %s WHERE %s=?", table, ownerCol), ownerID)
	for _, id := range ids {
		_, _ = a.db.Exec(fmt.Sprintf("INSERT OR IGNORE INTO %s(%s, %s) VALUES(?, ?)", table, ownerCol, itemCol), ownerID, id)
	}
}

func (a *app) saveTaskRelations(taskID int, in map[string]any) {
	if ids, ok := ints(in["host_ids"]); ok {
		a.replaceInts("task_host", "task_id", taskID, "host_id", ids)
	}
	if ids, ok := ints(in["task_group_ids"]); ok {
		a.replaceInts("task_group_rel", "task_id", taskID, "task_group_id", ids)
	}
	if ids, ok := ints(in["notification_config_ids"]); ok {
		a.replaceInts("task_notification_rel", "task_id", taskID, "notification_config_id", ids)
	}
	if list, ok := maps(in["log_paths"]); ok {
		a.replaceLogPaths(taskID, list)
	}
	if list, ok := maps(in["params"]); ok {
		a.replaceTaskParams(taskID, list)
	}
}

func (a *app) replaceLogPaths(taskID int, list []map[string]any) {
	_, _ = a.db.Exec(`DELETE FROM task_log_paths WHERE task_id=?`, taskID)
	for i, item := range list {
		alias := nullableStr(item["alias"])
		if alias == nil {
			v := fmt.Sprintf("日志%d", i+1)
			alias = &v
		}
		_, _ = a.db.Exec(`INSERT INTO task_log_paths(task_id, host_id, path, alias) VALUES(?, ?, ?, ?)`, taskID, nullableInt(item["host_id"]), str(item["path"]), alias)
	}
}

func (a *app) replaceTaskParams(taskID int, list []map[string]any) {
	_, _ = a.db.Exec(`DELETE FROM task_params WHERE task_id=?`, taskID)
	for i, item := range list {
		options, _ := json.Marshal(anyList(item["options"]))
		_, _ = a.db.Exec(`INSERT INTO task_params(task_id, key, label, type, source_task_id, required, default_value, options_json, multiple, sort_order) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			taskID, str(item["key"]), defaultStr(str(item["label"]), str(item["key"])), defaultStr(str(item["type"]), "text"), nullableInt(item["source_task_id"]), boolVal(item["required"], false), nullableStr(item["default_value"]), string(options), boolVal(item["multiple"], false), intVal(item["sort_order"], i))
	}
}

func copyRelations(db *sql.DB, table, ownerCol string, oldID, newID int, itemCol string) {
	rows, err := db.Query(fmt.Sprintf("SELECT %s FROM %s WHERE %s=?", itemCol, table, ownerCol), oldID)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var item int
		_ = rows.Scan(&item)
		_, _ = db.Exec(fmt.Sprintf("INSERT OR IGNORE INTO %s(%s, %s) VALUES(?, ?)", table, ownerCol, itemCol), newID, item)
	}
}
