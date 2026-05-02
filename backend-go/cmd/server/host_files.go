package main

import (
	"io"
	"net/http"
	"path"
	"sort"
	"strings"

	"github.com/pkg/sftp"
)

const maxTextFileBytes int64 = 2 * 1024 * 1024
const maxImagePreviewBytes int64 = 20 * 1024 * 1024

var imageContentTypes = map[string]string{
	".apng": "image/apng",
	".avif": "image/avif",
	".bmp":  "image/bmp",
	".gif":  "image/gif",
	".ico":  "image/x-icon",
	".jpeg": "image/jpeg",
	".jpg":  "image/jpeg",
	".png":  "image/png",
	".svg":  "image/svg+xml",
	".webp": "image/webp",
}

func (a *app) hostTest(w http.ResponseWriter, r *http.Request, admin user) {
	hostID := pathInt(r, "id")
	h, err := a.sshHost(hostID)
	if err != nil {
		writeError(w, 404, "Host not found")
		return
	}
	_, closeFn, err := h.dial()
	if err != nil {
		a.audit(&admin.ID, "test_host", "hosts", map[string]any{"host_id": hostID, "ok": false})
		writeJSON(w, 200, map[string]any{"ok": false, "stderr": err.Error()})
		return
	}
	closeFn()
	a.audit(&admin.ID, "test_host", "hosts", map[string]any{"host_id": hostID, "ok": true})
	writeJSON(w, 200, map[string]any{"ok": true, "stdout": "connected", "bastion": h.Bastion != nil})
}

func (a *app) listHostFiles(w http.ResponseWriter, r *http.Request, admin user) {
	sftpClient, closeFn, ok := a.openSFTP(w, pathInt(r, "id"))
	if !ok {
		return
	}
	defer closeFn()
	remoteDir := normalizeRemotePath(r.URL.Query().Get("path"))
	entries, err := sftpClient.ReadDir(remoteDir)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	items := []map[string]any{}
	for _, entry := range entries {
		itemPath := joinRemote(remoteDir, entry.Name())
		itemType := "other"
		if entry.IsDir() {
			itemType = "dir"
		} else if entry.Mode().IsRegular() {
			itemType = "file"
		}
		items = append(items, map[string]any{
			"name":  entry.Name(),
			"path":  itemPath,
			"type":  itemType,
			"size":  entry.Size(),
			"mtime": entry.ModTime().Unix(),
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i]["type"] != items[j]["type"] {
			return items[i]["type"] == "dir"
		}
		return strings.ToLower(items[i]["name"].(string)) < strings.ToLower(items[j]["name"].(string))
	})
	writeJSON(w, 200, items)
}

func (a *app) readHostFile(w http.ResponseWriter, r *http.Request, admin user) {
	sftpClient, closeFn, ok := a.openSFTP(w, pathInt(r, "id"))
	if !ok {
		return
	}
	defer closeFn()
	remoteFile := normalizeRemotePath(r.URL.Query().Get("path"))
	stat, err := sftpClient.Stat(remoteFile)
	if err != nil {
		writeError(w, 404, err.Error())
		return
	}
	if stat.IsDir() {
		writeError(w, 400, "Cannot read directory")
		return
	}
	if stat.Size() > maxTextFileBytes {
		writeError(w, 400, "File too large to edit online")
		return
	}
	f, err := sftpClient.Open(remoteFile)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxTextFileBytes+1))
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	if hasBinaryNUL(raw) {
		writeError(w, 400, "Binary file is not supported")
		return
	}
	writeJSON(w, 200, map[string]any{"path": remoteFile, "size": stat.Size(), "content": string(raw)})
}

func (a *app) previewHostImage(w http.ResponseWriter, r *http.Request, admin user) {
	sftpClient, closeFn, ok := a.openSFTP(w, pathInt(r, "id"))
	if !ok {
		return
	}
	defer closeFn()
	remoteFile := normalizeRemotePath(r.URL.Query().Get("path"))
	contentType := imageContentTypes[strings.ToLower(path.Ext(remoteFile))]
	if contentType == "" {
		writeError(w, 400, "Unsupported image type")
		return
	}
	stat, err := sftpClient.Stat(remoteFile)
	if err != nil {
		writeError(w, 404, err.Error())
		return
	}
	if stat.IsDir() {
		writeError(w, 400, "Cannot preview directory")
		return
	}
	if stat.Size() > maxImagePreviewBytes {
		writeError(w, 400, "Image too large to preview online")
		return
	}
	f, err := sftpClient.Open(remoteFile)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", "inline")
	w.WriteHeader(200)
	_, _ = io.Copy(w, f)
}

func (a *app) writeHostFile(w http.ResponseWriter, r *http.Request, admin user) {
	sftpClient, closeFn, ok := a.openSFTP(w, pathInt(r, "id"))
	if !ok {
		return
	}
	defer closeFn()
	var in struct {
		Content string `json:"content"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if int64(len([]byte(in.Content))) > maxTextFileBytes {
		writeError(w, 400, "Content too large")
		return
	}
	remoteFile := normalizeRemotePath(r.URL.Query().Get("path"))
	f, err := sftpClient.Create(remoteFile)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	if _, err := f.Write([]byte(in.Content)); err != nil {
		_ = f.Close()
		writeError(w, 400, err.Error())
		return
	}
	_ = f.Close()
	hostID := pathInt(r, "id")
	a.audit(&admin.ID, "write_host_file", "hosts", map[string]any{"host_id": hostID, "path": remoteFile})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (a *app) uploadHostFiles(w http.ResponseWriter, r *http.Request, admin user) {
	sftpClient, closeFn, ok := a.openSFTP(w, pathInt(r, "id"))
	if !ok {
		return
	}
	defer closeFn()
	remoteDir := normalizeRemotePath(r.URL.Query().Get("path"))
	stat, err := sftpClient.Stat(remoteDir)
	if err != nil {
		writeError(w, 404, "Target directory not found")
		return
	}
	if !stat.IsDir() {
		writeError(w, 400, "Target path is not a directory")
		return
	}
	if err := r.ParseMultipartForm(128 << 20); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	files := r.MultipartForm.File["files"]
	if len(files) == 0 {
		writeError(w, 400, "No files uploaded")
		return
	}
	uploaded := []map[string]any{}
	for _, header := range files {
		filename := safeUploadName(header.Filename)
		if filename == "" {
			writeError(w, 400, "Invalid upload filename")
			return
		}
		src, err := header.Open()
		if err != nil {
			writeError(w, 400, err.Error())
			return
		}
		remoteFile := joinRemote(remoteDir, filename)
		dst, err := sftpClient.Create(remoteFile)
		if err != nil {
			_ = src.Close()
			writeError(w, 400, err.Error())
			return
		}
		size, err := io.Copy(dst, src)
		_ = src.Close()
		_ = dst.Close()
		if err != nil {
			writeError(w, 400, err.Error())
			return
		}
		uploaded = append(uploaded, map[string]any{"name": filename, "path": remoteFile, "size": size})
	}
	hostID := pathInt(r, "id")
	a.audit(&admin.ID, "upload_host_files", "hosts", map[string]any{"host_id": hostID, "path": remoteDir, "count": len(uploaded)})
	writeJSON(w, 200, map[string]any{"ok": true, "files": uploaded})
}

func (a *app) deleteHostFile(w http.ResponseWriter, r *http.Request, admin user) {
	sftpClient, closeFn, ok := a.openSFTP(w, pathInt(r, "id"))
	if !ok {
		return
	}
	defer closeFn()
	remotePath := normalizeRemotePath(r.URL.Query().Get("path"))
	if isCriticalRemotePath(remotePath) {
		writeError(w, 400, "Refuse to delete critical system directory")
		return
	}
	stat, err := sftpClient.Stat(remotePath)
	if err != nil {
		writeError(w, 404, err.Error())
		return
	}
	if stat.IsDir() {
		err = sftpClient.RemoveDirectory(remotePath)
	} else {
		err = sftpClient.Remove(remotePath)
	}
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	hostID := pathInt(r, "id")
	a.audit(&admin.ID, "delete_host_file", "hosts", map[string]any{"host_id": hostID, "path": remotePath})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (a *app) openSFTP(w http.ResponseWriter, hostID int) (*sftp.Client, func(), bool) {
	h, err := a.sshHost(hostID)
	if err != nil {
		writeError(w, 404, "Host not found")
		return nil, nil, false
	}
	sshClient, sshClose, err := h.dial()
	if err != nil {
		writeError(w, 400, err.Error())
		return nil, nil, false
	}
	sftpClient, err := sftp.NewClient(sshClient)
	if err != nil {
		sshClose()
		writeError(w, 400, err.Error())
		return nil, nil, false
	}
	return sftpClient, func() {
		_ = sftpClient.Close()
		sshClose()
	}, true
}

func normalizeRemotePath(raw string) string {
	if raw == "" {
		return "/"
	}
	clean := path.Clean(strings.ReplaceAll(raw, "\\", "/"))
	if !strings.HasPrefix(clean, "/") {
		clean = "/" + clean
	}
	return clean
}

func joinRemote(dir, name string) string {
	if dir == "/" {
		return "/" + name
	}
	return strings.TrimRight(dir, "/") + "/" + name
}

func hasBinaryNUL(raw []byte) bool {
	limit := len(raw)
	if limit > 4096 {
		limit = 4096
	}
	for i := 0; i < limit; i++ {
		if raw[i] == 0 {
			return true
		}
	}
	return false
}

func safeUploadName(raw string) string {
	raw = strings.ReplaceAll(raw, "\\", "/")
	name := path.Base(raw)
	if name == "." || name == "/" || name == ".." || strings.ContainsRune(name, 0) {
		return ""
	}
	return name
}

func isCriticalRemotePath(p string) bool {
	switch p {
	case "/", "/bin", "/boot", "/dev", "/etc", "/home", "/lib", "/lib64", "/proc", "/root", "/sbin", "/sys", "/usr", "/var":
		return true
	default:
		return false
	}
}
