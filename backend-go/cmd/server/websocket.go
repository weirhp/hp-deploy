package main

import (
	"bufio"
	"io"
	"net/http"
	"time"

	"github.com/gorilla/websocket"
)

var wsUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

func (a *app) executionWS(w http.ResponseWriter, r *http.Request) {
	u, err := a.userFromRequest(r)
	if err != nil {
		http.Error(w, "not authenticated", http.StatusUnauthorized)
		return
	}
	executionID := pathInt(r, "id")
	taskID := a.executionTaskID(executionID)
	if taskID == 0 || !a.ensureTaskVisible(actor{user: &u}, taskID) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	lastChunkID := 0
	lastStatus := ""
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()
	for {
		<-ticker.C
		rows, err := a.db.Query(`SELECT c.id, eh.host_id, c.stream, c.content FROM execution_log_chunks c JOIN execution_hosts eh ON eh.id=c.execution_host_id WHERE eh.execution_id=? AND c.id>? ORDER BY c.id`, executionID, lastChunkID)
		if err == nil {
			for rows.Next() {
				var id, hostID int
				var stream, content string
				_ = rows.Scan(&id, &hostID, &stream, &content)
				lastChunkID = id
				if err := conn.WriteJSON(map[string]any{"type": "line", "host_id": hostID, "stream": stream, "content": content}); err != nil {
					_ = rows.Close()
					return
				}
			}
			_ = rows.Close()
		}
		var status string
		_ = a.db.QueryRow(`SELECT status FROM executions WHERE id=?`, executionID).Scan(&status)
		if status != "" && status != lastStatus {
			lastStatus = status
			if err := conn.WriteJSON(map[string]any{"type": "status", "status": status}); err != nil {
				return
			}
			if status == "success" || status == "failed" || status == "canceled" {
				return
			}
		}
	}
}

func (a *app) tailLogWS(w http.ResponseWriter, r *http.Request) {
	u, err := a.userFromRequest(r)
	if err != nil {
		http.Error(w, "not authenticated", http.StatusUnauthorized)
		return
	}
	if !a.ensureTaskVisible(actor{user: &u}, pathInt(r, "id")) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	lp, err := a.logPath(pathInt(r, "id"), pathInt(r, "lpID"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	remoteFile, err := safeLogJoin(lp.Path, r.URL.Query().Get("file"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	sftpClient, closeFn, ok := a.openSFTP(w, lp.HostID)
	if !ok {
		return
	}
	if err := ensureNoLogSymlink(sftpClient, lp.Path, r.URL.Query().Get("file")); err != nil {
		closeFn()
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	closeFn()
	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	host, err := a.sshHost(lp.HostID)
	if err != nil {
		_ = conn.WriteJSON(map[string]any{"type": "error", "message": err.Error()})
		return
	}
	client, closeFn, err := host.dial()
	if err != nil {
		_ = conn.WriteJSON(map[string]any{"type": "error", "message": err.Error()})
		return
	}
	defer closeFn()
	session, err := client.NewSession()
	if err != nil {
		_ = conn.WriteJSON(map[string]any{"type": "error", "message": err.Error()})
		return
	}
	defer session.Close()
	stdout, err := session.StdoutPipe()
	if err != nil {
		_ = conn.WriteJSON(map[string]any{"type": "error", "message": err.Error()})
		return
	}
	stderr, _ := session.StderrPipe()
	if err := session.Start("tail -F " + shellQuote(remoteFile)); err != nil {
		_ = conn.WriteJSON(map[string]any{"type": "error", "message": err.Error()})
		return
	}
	if err := conn.WriteJSON(map[string]any{"type": "status", "status": "connected"}); err != nil {
		return
	}
	done := make(chan struct{})
	closed := make(chan struct{})
	go func() {
		defer close(done)
		reader := bufio.NewReader(io.MultiReader(stdout, stderr))
		buf := make([]byte, 4096)
		for {
			n, err := reader.Read(buf)
			if n > 0 {
				if writeErr := conn.WriteJSON(map[string]any{"type": "data", "content": string(buf[:n])}); writeErr != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
	go func() {
		defer close(closed)
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()
	select {
	case <-done:
	case <-closed:
		_ = session.Signal("KILL")
	}
}

func (a *app) terminalWS(w http.ResponseWriter, r *http.Request) {
	u, err := a.userFromRequest(r)
	if err != nil {
		http.Error(w, "not authenticated", http.StatusUnauthorized)
		return
	}
	if u.Role != "admin" {
		http.Error(w, "admin required", http.StatusForbidden)
		return
	}
	hostID := pathInt(r, "id")
	host, err := a.sshHost(hostID)
	if err != nil {
		http.Error(w, "host not found", http.StatusNotFound)
		return
	}
	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	client, closeFn, err := host.dial()
	if err != nil {
		_ = conn.WriteMessage(websocket.TextMessage, []byte(err.Error()))
		return
	}
	defer closeFn()
	session, err := client.NewSession()
	if err != nil {
		_ = conn.WriteMessage(websocket.TextMessage, []byte(err.Error()))
		return
	}
	defer session.Close()
	modes := sshTerminalModes()
	_ = session.RequestPty("xterm", 32, 120, modes)
	stdin, _ := session.StdinPipe()
	stdout, _ := session.StdoutPipe()
	stderr, _ := session.StderrPipe()
	if err := session.Shell(); err != nil {
		_ = conn.WriteMessage(websocket.TextMessage, []byte(err.Error()))
		return
	}
	a.audit(&u.ID, "open_terminal", "hosts", map[string]any{"host_id": hostID})
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = io.Copy(&wsTextWriter{conn: conn}, io.MultiReader(stdout, stderr))
	}()
terminalLoop:
	for {
		var msg struct {
			Type string `json:"type"`
			Data string `json:"data"`
			Cols int    `json:"cols"`
			Rows int    `json:"rows"`
		}
		if err := conn.ReadJSON(&msg); err != nil {
			break
		}
		switch msg.Type {
		case "input":
			_, _ = io.WriteString(stdin, msg.Data)
		case "resize":
			if msg.Cols > 0 && msg.Rows > 0 {
				_ = session.WindowChange(msg.Rows, msg.Cols)
			}
		case "close":
			_ = session.Signal("KILL")
			break terminalLoop
		}
		select {
		case <-done:
			break terminalLoop
		default:
		}
	}
	a.audit(&u.ID, "close_terminal", "hosts", map[string]any{"host_id": hostID})
}

type wsTextWriter struct {
	conn *websocket.Conn
}

func (w *wsTextWriter) Write(p []byte) (int, error) {
	err := w.conn.WriteMessage(websocket.TextMessage, p)
	return len(p), err
}

func sshTerminalModes() map[uint8]uint32 {
	return map[uint8]uint32{
		1:   3,     // VINTR = Ctrl+C
		3:   127,   // VERASE = Backspace
		53:  1,     // ECHO
		128: 14400, // TTY_OP_ISPEED
		129: 14400, // TTY_OP_OSPEED
	}
}
