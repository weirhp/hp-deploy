package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"
)

func nowString() string { return time.Now().Format("2006-01-02 15:04:05") }

func randomHex(n int) string {
	buf := make([]byte, n)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

func str(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case fmt.Stringer:
		return x.String()
	default:
		return ""
	}
}

func defaultStr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

func intVal(v any, fallback int) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	case int64:
		return int(x)
	case string:
		i, err := strconv.Atoi(x)
		if err == nil {
			return i
		}
	}
	return fallback
}

func boolVal(v any, fallback bool) bool {
	switch x := v.(type) {
	case bool:
		return x
	case float64:
		return x != 0
	case int:
		return x != 0
	case int64:
		return x != 0
	case string:
		return x == "1" || strings.EqualFold(x, "true") || strings.EqualFold(x, "yes")
	}
	return fallback
}

func nullableStr(v any) *string {
	s := str(v)
	if s == "" {
		return nil
	}
	return &s
}

func nullableInt(v any) *int {
	switch x := v.(type) {
	case nil:
		return nil
	case float64:
		i := int(x)
		return &i
	case int:
		return &x
	case int64:
		i := int(x)
		return &i
	}
	return nil
}

func nullableBool(v any) *bool {
	if b, ok := v.(bool); ok {
		return &b
	}
	return nil
}

func ints(v any) ([]int, bool) {
	list, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := make([]int, 0, len(list))
	for _, item := range list {
		out = append(out, intVal(item, 0))
	}
	return out, true
}

func maps(v any) ([]map[string]any, bool) {
	list, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := []map[string]any{}
	for _, item := range list {
		if row, ok := item.(map[string]any); ok {
			out = append(out, row)
		}
	}
	return out, true
}

func anyList(v any) []any {
	if list, ok := v.([]any); ok {
		return list
	}
	return []any{}
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}
