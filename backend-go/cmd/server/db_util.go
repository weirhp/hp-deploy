package main

import (
	"database/sql"
	"net/http"
	"time"
)

func rowMap(db *sql.DB, query string, cols []string, args ...any) map[string]any {
	rows := rowsMap(db, query, cols, args...)
	if len(rows) == 0 {
		return nil
	}
	return rows[0]
}

func rowsMap(db *sql.DB, query string, cols []string, args ...any) []map[string]any {
	rows, err := db.Query(query, args...)
	if err != nil {
		return []map[string]any{}
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		values := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			continue
		}
		row := map[string]any{}
		for i, col := range cols {
			row[col] = normalizeSQL(values[i])
		}
		out = append(out, row)
	}
	return out
}

func writeRows(w http.ResponseWriter, db *sql.DB, query string, cols []string, args ...any) {
	writeJSON(w, 200, rowsMap(db, query, cols, args...))
}

func writeOne(w http.ResponseWriter, db *sql.DB, query string, cols []string, args ...any) {
	row := rowMap(db, query, cols, args...)
	if row == nil {
		writeError(w, 404, "Not found")
		return
	}
	writeJSON(w, 200, row)
}

func normalizeSQL(v any) any {
	switch x := v.(type) {
	case nil:
		return nil
	case []byte:
		return string(x)
	case time.Time:
		return x.Format("2006-01-02 15:04:05")
	default:
		return x
	}
}

func queryIDs(db *sql.DB, query string, args ...any) []int {
	rows, err := db.Query(query, args...)
	if err != nil {
		return []int{}
	}
	defer rows.Close()
	out := []int{}
	for rows.Next() {
		var id int
		_ = rows.Scan(&id)
		out = append(out, id)
	}
	return out
}
