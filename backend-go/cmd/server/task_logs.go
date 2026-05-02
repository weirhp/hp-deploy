package main

import (
	"fmt"
	"io"
	"net/http"
	"path"
	"sort"
	"strings"
)

type taskLogPath struct {
	ID     int
	TaskID int
	HostID int
	Path   string
}

func (a *app) logPath(taskID, lpID int) (taskLogPath, error) {
	var lp taskLogPath
	var hostID *int
	err := a.db.QueryRow(`SELECT id, task_id, host_id, path FROM task_log_paths WHERE id=? AND task_id=?`, lpID, taskID).Scan(&lp.ID, &lp.TaskID, &hostID, &lp.Path)
	if err != nil {
		return lp, err
	}
	if hostID != nil {
		lp.HostID = *hostID
	} else {
		_ = a.db.QueryRow(`SELECT host_id FROM task_host WHERE task_id=? ORDER BY host_id LIMIT 1`, taskID).Scan(&lp.HostID)
	}
	if lp.HostID == 0 {
		return lp, fmt.Errorf("No host available")
	}
	return lp, nil
}

func safeLogJoin(base, name string) (string, error) {
	clean := path.Clean(strings.ReplaceAll(name, "\\", "/"))
	if clean == "." {
		return strings.TrimRight(base, "/"), nil
	}
	if strings.HasPrefix(clean, "../") || clean == ".." || strings.HasPrefix(clean, "/") {
		return "", fmt.Errorf("Invalid path")
	}
	return strings.TrimRight(base, "/") + "/" + clean, nil
}

func (a *app) listRemoteLogs(w http.ResponseWriter, r *http.Request, actor actor) {
	if !a.ensureTaskVisible(actor, pathInt(r, "id")) {
		writeError(w, 404, "Task not found")
		return
	}
	lp, err := a.logPath(pathInt(r, "id"), pathInt(r, "lpID"))
	if err != nil {
		writeError(w, 404, err.Error())
		return
	}
	rel := r.URL.Query().Get("path")
	if rel == "" {
		rel = "."
	}
	remoteDir, err := safeLogJoin(lp.Path, rel)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	sftpClient, closeFn, ok := a.openSFTP(w, lp.HostID)
	if !ok {
		return
	}
	defer closeFn()
	entries, err := sftpClient.ReadDir(remoteDir)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	items := []map[string]any{}
	for _, entry := range entries {
		itemType := "file"
		if entry.IsDir() {
			itemType = "dir"
		}
		itemRel := entry.Name()
		if rel != "." {
			itemRel = strings.TrimRight(rel, "/") + "/" + entry.Name()
		}
		items = append(items, map[string]any{"name": entry.Name(), "path": itemRel, "size": entry.Size(), "mtime": entry.ModTime().Unix(), "type": itemType})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i]["type"] != items[j]["type"] {
			return items[i]["type"] == "dir"
		}
		return strings.ToLower(items[i]["name"].(string)) < strings.ToLower(items[j]["name"].(string))
	})
	writeJSON(w, 200, items)
}

func (a *app) previewRemoteLog(w http.ResponseWriter, r *http.Request, actor actor) {
	if !a.ensureTaskVisible(actor, pathInt(r, "id")) {
		writeError(w, 404, "Task not found")
		return
	}
	lp, err := a.logPath(pathInt(r, "id"), pathInt(r, "lpID"))
	if err != nil {
		writeError(w, 404, err.Error())
		return
	}
	remoteFile, err := safeLogJoin(lp.Path, r.URL.Query().Get("file"))
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	host, err := a.sshHost(lp.HostID)
	if err != nil {
		writeError(w, 404, err.Error())
		return
	}
	client, err := host.dial()
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	defer client.Close()
	cmd := "tail -n " + shellQuote(fmt.Sprintf("%d", queryInt(r, "lines", 300))) + " " + shellQuote(remoteFile)
	if start := queryInt(r, "start", 0); start > 0 {
		end := queryInt(r, "end", start)
		if end < start || end-start > 5000 {
			writeError(w, 400, "Invalid line range")
			return
		}
		cmd = fmt.Sprintf("sed -n %d,%dp %s", start, end, shellQuote(remoteFile))
	}
	session, err := client.NewSession()
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	defer session.Close()
	out, err := session.CombinedOutput(cmd)
	if err != nil {
		writeError(w, 400, string(out)+err.Error())
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(200)
	_, _ = w.Write(out)
}

func (a *app) statRemoteLog(w http.ResponseWriter, r *http.Request, actor actor) {
	if !a.ensureTaskVisible(actor, pathInt(r, "id")) {
		writeError(w, 404, "Task not found")
		return
	}
	lp, err := a.logPath(pathInt(r, "id"), pathInt(r, "lpID"))
	if err != nil {
		writeError(w, 404, err.Error())
		return
	}
	remoteFile, err := safeLogJoin(lp.Path, r.URL.Query().Get("file"))
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	sftpClient, closeFn, ok := a.openSFTP(w, lp.HostID)
	if !ok {
		return
	}
	defer closeFn()
	stat, err := sftpClient.Stat(remoteFile)
	if err != nil {
		writeError(w, 404, err.Error())
		return
	}
	itemType := "file"
	if stat.IsDir() {
		itemType = "dir"
	}
	writeJSON(w, 200, map[string]any{"size": stat.Size(), "mtime": stat.ModTime().Unix(), "type": itemType})
}

func (a *app) clearRemoteLog(w http.ResponseWriter, r *http.Request, admin user) {
	lp, err := a.logPath(pathInt(r, "id"), pathInt(r, "lpID"))
	if err != nil {
		writeError(w, 404, err.Error())
		return
	}
	remoteFile, err := safeLogJoin(lp.Path, r.URL.Query().Get("file"))
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	if err := a.runSimpleSSH(lp.HostID, ": > "+shellQuote(remoteFile)); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	a.audit(&admin.ID, "clear_log_file", "logs", map[string]any{"task_id": lp.TaskID, "log_path_id": lp.ID, "file": r.URL.Query().Get("file")})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (a *app) deleteRemoteLog(w http.ResponseWriter, r *http.Request, admin user) {
	lp, err := a.logPath(pathInt(r, "id"), pathInt(r, "lpID"))
	if err != nil {
		writeError(w, 404, err.Error())
		return
	}
	remoteFile, err := safeLogJoin(lp.Path, r.URL.Query().Get("file"))
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	sftpClient, closeFn, ok := a.openSFTP(w, lp.HostID)
	if !ok {
		return
	}
	defer closeFn()
	stat, err := sftpClient.Stat(remoteFile)
	if err != nil {
		writeError(w, 404, err.Error())
		return
	}
	if stat.IsDir() {
		writeError(w, 400, "Cannot delete directory")
		return
	}
	if err := sftpClient.Remove(remoteFile); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	a.audit(&admin.ID, "delete_log_file", "logs", map[string]any{"task_id": lp.TaskID, "log_path_id": lp.ID, "file": r.URL.Query().Get("file")})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (a *app) downloadRemoteLog(w http.ResponseWriter, r *http.Request, actor actor) {
	if !a.ensureTaskVisible(actor, pathInt(r, "id")) {
		writeError(w, 404, "Task not found")
		return
	}
	lp, err := a.logPath(pathInt(r, "id"), pathInt(r, "lpID"))
	if err != nil {
		writeError(w, 404, err.Error())
		return
	}
	remoteFile, err := safeLogJoin(lp.Path, r.URL.Query().Get("file"))
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	sftpClient, closeFn, ok := a.openSFTP(w, lp.HostID)
	if !ok {
		return
	}
	defer closeFn()
	f, err := sftpClient.Open(remoteFile)
	if err != nil {
		writeError(w, 404, err.Error())
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment; filename="+path.Base(remoteFile))
	w.WriteHeader(200)
	_, _ = io.Copy(w, f)
}

func (a *app) runSimpleSSH(hostID int, cmd string) error {
	host, err := a.sshHost(hostID)
	if err != nil {
		return err
	}
	client, err := host.dial()
	if err != nil {
		return err
	}
	defer client.Close()
	session, err := client.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()
	out, err := session.CombinedOutput(cmd)
	if err != nil {
		return fmt.Errorf("%s%s", string(out), err.Error())
	}
	return nil
}
