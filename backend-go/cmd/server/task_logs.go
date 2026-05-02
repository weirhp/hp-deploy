package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"sort"
	"strings"

	"github.com/pkg/sftp"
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
	clean, err := cleanLogRel(name)
	if err != nil {
		return "", err
	}
	if clean == "." {
		root := strings.TrimRight(base, "/")
		if root == "" {
			root = "/"
		}
		return root, nil
	}
	return strings.TrimRight(base, "/") + "/" + clean, nil
}

func cleanLogRel(name string) (string, error) {
	clean := path.Clean(strings.ReplaceAll(name, "\\", "/"))
	if clean == "." {
		return ".", nil
	}
	if strings.HasPrefix(clean, "../") || clean == ".." || strings.HasPrefix(clean, "/") {
		return "", fmt.Errorf("Invalid path")
	}
	return clean, nil
}

func ensureNoLogSymlink(sftpClient *sftp.Client, base, name string) error {
	clean, err := cleanLogRel(name)
	if err != nil {
		return err
	}
	current := strings.TrimRight(base, "/")
	if current == "" {
		current = "/"
	}
	if err := rejectSymlinkAt(sftpClient, current); err != nil {
		return err
	}
	if clean == "." {
		return nil
	}
	for _, part := range strings.Split(clean, "/") {
		if current == "/" {
			current = "/" + part
		} else {
			current = strings.TrimRight(current, "/") + "/" + part
		}
		if err := rejectSymlinkAt(sftpClient, current); err != nil {
			return err
		}
	}
	return nil
}

func rejectSymlinkAt(sftpClient *sftp.Client, remotePath string) error {
	info, err := sftpClient.Lstat(remotePath)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("Symlink log paths are not allowed")
	}
	return nil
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
	if err := ensureNoLogSymlink(sftpClient, lp.Path, rel); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	entries, err := sftpClient.ReadDir(remoteDir)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	items := []map[string]any{}
	for _, entry := range entries {
		itemType := "file"
		if entry.Mode()&os.ModeSymlink != 0 {
			itemType = "symlink"
		} else if entry.IsDir() {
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
	file := r.URL.Query().Get("file")
	sftpClient, closeFn, ok := a.openSFTP(w, lp.HostID)
	if !ok {
		return
	}
	if err := ensureNoLogSymlink(sftpClient, lp.Path, file); err != nil {
		closeFn()
		writeError(w, 400, err.Error())
		return
	}
	closeFn()
	host, err := a.sshHost(lp.HostID)
	if err != nil {
		writeError(w, 404, err.Error())
		return
	}
	client, closeFn, err := host.dial()
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	defer closeFn()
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
	if err := ensureNoLogSymlink(sftpClient, lp.Path, r.URL.Query().Get("file")); err != nil {
		writeError(w, 400, err.Error())
		return
	}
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
	sftpClient, closeFn, ok := a.openSFTP(w, lp.HostID)
	if !ok {
		return
	}
	if err := ensureNoLogSymlink(sftpClient, lp.Path, r.URL.Query().Get("file")); err != nil {
		closeFn()
		writeError(w, 400, err.Error())
		return
	}
	closeFn()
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
	if err := ensureNoLogSymlink(sftpClient, lp.Path, r.URL.Query().Get("file")); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	stat, err := sftpClient.Lstat(remoteFile)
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
	if err := ensureNoLogSymlink(sftpClient, lp.Path, r.URL.Query().Get("file")); err != nil {
		writeError(w, 400, err.Error())
		return
	}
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
	client, closeFn, err := host.dial()
	if err != nil {
		return err
	}
	defer closeFn()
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
