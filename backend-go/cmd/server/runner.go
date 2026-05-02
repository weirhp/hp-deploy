package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

type taskRuntime struct {
	ID         int
	Script     string
	WorkDir    string
	TimeoutSec int
	RunMode    string
}

func (a *app) loadTaskRuntime(taskID int) (taskRuntime, error) {
	var t taskRuntime
	var workDir *string
	err := a.db.QueryRow(`SELECT id, script, work_dir, timeout_sec, run_mode FROM tasks WHERE id=?`, taskID).Scan(&t.ID, &t.Script, &workDir, &t.TimeoutSec, &t.RunMode)
	if workDir != nil {
		t.WorkDir = *workDir
	}
	if t.TimeoutSec <= 0 {
		t.TimeoutSec = 1800
	}
	return t, err
}

func (a *app) runExecution(taskID int, executionID int, params map[string]any) {
	run := &runningExecution{cancel: make(chan struct{})}
	a.registerRun(executionID, run)
	defer a.unregisterRun(executionID)
	task, err := a.loadTaskRuntime(taskID)
	if err != nil {
		a.failExecution(executionID, fmt.Sprintf("load task failed: %v", err))
		return
	}
	now := nowString()
	_, _ = a.db.Exec(`UPDATE executions SET status='running', started_at=? WHERE id=?`, now, executionID)
	a.notifyExecution(executionID, "开始执行")
	hostIDs := queryIDs(a.db, `SELECT host_id FROM task_host WHERE task_id=?`, taskID)
	if len(hostIDs) == 0 {
		_, _ = a.db.Exec(`UPDATE executions SET status='failed', finished_at=?, exit_code=1, summary='任务没有绑定主机' WHERE id=?`, nowString(), executionID)
		a.notifyExecution(executionID, "执行完成")
		a.startQueuedExecutions()
		return
	}

	success := 0
	for _, hostID := range hostIDs {
		select {
		case <-run.cancel:
			_, _ = a.db.Exec(`UPDATE executions SET status='canceled', finished_at=?, exit_code=1 WHERE id=?`, nowString(), executionID)
			a.notifyExecution(executionID, "执行完成")
			a.startQueuedExecutions()
			return
		default:
		}
		if a.runExecutionHost(executionID, hostID, task, params, run.cancel) {
			success++
		}
	}
	status := "failed"
	exitCode := 1
	if success == len(hostIDs) {
		status = "success"
		exitCode = 0
	}
	_, _ = a.db.Exec(`UPDATE executions SET status=?, finished_at=?, exit_code=? WHERE id=?`, status, nowString(), exitCode, executionID)
	a.notifyExecution(executionID, "执行完成")
	a.pruneTaskHistory(taskID)
	a.startQueuedExecutions()
}

func (a *app) runExecutionHost(executionID, hostID int, task taskRuntime, params map[string]any, cancel <-chan struct{}) bool {
	now := nowString()
	logFile := filepath.Join(a.logDir, fmt.Sprintf("execution-%d-host-%d.log", executionID, hostID))
	_ = os.MkdirAll(filepath.Dir(logFile), 0755)
	res, _ := a.db.Exec(`INSERT INTO execution_hosts(execution_id, host_id, status, started_at, log_file_path) VALUES(?, ?, 'running', ?, ?)`, executionID, hostID, now, logFile)
	exHostID, _ := res.LastInsertId()

	logHandle, openErr := os.OpenFile(logFile, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if openErr != nil {
		_, _ = a.db.Exec(`UPDATE execution_hosts SET status='failed', exit_code=1, finished_at=? WHERE id=?`, nowString(), exHostID)
		return false
	}
	writer := &executionChunkWriter{db: a.db, executionHostID: int(exHostID), hostID: hostID, file: logHandle}
	output, exitCode, err := a.executeRemote(hostID, task, params, writer, cancel)
	_ = logHandle.Close()
	status := "success"
	select {
	case <-cancel:
		status = "canceled"
		exitCode = 1
	default:
	}
	if err != nil || exitCode != 0 {
		if status != "canceled" {
			status = "failed"
		}
		if err != nil {
			writer.Write([]byte("\n[hp-deploy] " + err.Error() + "\n"))
		}
	}
	_, _ = a.db.Exec(`UPDATE execution_hosts SET status=?, exit_code=?, finished_at=? WHERE id=?`, status, exitCode, nowString(), exHostID)
	if strings.TrimSpace(output) == "" {
		_, _ = a.db.Exec(`INSERT INTO execution_log_chunks(execution_host_id, seq, stream, content) VALUES(?, ?, 'combined', ?)`, exHostID, writer.NextSeq(), "")
	}
	return status == "success"
}

func (a *app) executeRemote(hostID int, task taskRuntime, params map[string]any, writer io.Writer, cancel <-chan struct{}) (string, int, error) {
	host, err := a.sshHost(hostID)
	if err != nil {
		return "", 1, err
	}
	client, closeFn, err := host.dial()
	if err != nil {
		return "", 1, err
	}
	defer closeFn()
	session, err := client.NewSession()
	if err != nil {
		return "", 1, err
	}
	defer session.Close()

	var output bytes.Buffer
	session.Stdout = io.MultiWriter(&output, writer)
	session.Stderr = io.MultiWriter(&output, writer)
	command := buildRemoteCommand(task, params)
	if err := session.Start(command); err != nil {
		return output.String(), 1, err
	}
	done := make(chan error, 1)
	go func() { done <- session.Wait() }()
	timeout := time.Duration(task.TimeoutSec) * time.Second
	select {
	case err := <-done:
		if err == nil {
			return output.String(), 0, nil
		}
		if exitErr, ok := err.(*ssh.ExitError); ok {
			return output.String(), exitErr.ExitStatus(), err
		}
		return output.String(), 1, err
	case <-time.After(timeout):
		_ = session.Signal(ssh.SIGKILL)
		return output.String(), 124, fmt.Errorf("execution timeout after %s", timeout)
	case <-cancel:
		_ = session.Signal(ssh.SIGKILL)
		_ = client.Close()
		return output.String(), 1, fmt.Errorf("execution canceled")
	}
}

func buildRemoteCommand(task taskRuntime, params map[string]any) string {
	lines := []string{"set -e"}
	if task.WorkDir != "" {
		lines = append(lines, "cd "+shellQuote(task.WorkDir))
	}
	for key, value := range params {
		if !isShellName(key) {
			continue
		}
		lines = append(lines, fmt.Sprintf("export %s=%s", key, shellQuote(paramToString(value))))
	}
	lines = append(lines, task.Script)
	script := strings.Join(lines, "\n")
	return "bash -lc " + shellQuote(script)
}

func isShellName(value string) bool {
	if value == "" {
		return false
	}
	for i, r := range value {
		if !(r == '_' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || i > 0 && r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

func paramToString(value any) string {
	switch v := value.(type) {
	case string:
		return v
	default:
		raw, _ := json.Marshal(v)
		return string(raw)
	}
}

func (a *app) failExecution(executionID int, summary string) {
	_, _ = a.db.Exec(`UPDATE executions SET status='failed', finished_at=?, exit_code=1, summary=? WHERE id=?`, nowString(), summary, executionID)
	var taskID int
	_ = a.db.QueryRow(`SELECT task_id FROM executions WHERE id=?`, executionID).Scan(&taskID)
	a.notifyExecution(executionID, "执行完成")
	if taskID > 0 {
		a.pruneTaskHistory(taskID)
	}
	a.startQueuedExecutions()
}

func (a *app) registerRun(executionID int, run *runningExecution) {
	a.runsMu.Lock()
	defer a.runsMu.Unlock()
	a.runs[executionID] = run
}

func (a *app) unregisterRun(executionID int) {
	a.runsMu.Lock()
	defer a.runsMu.Unlock()
	delete(a.runs, executionID)
}

func (a *app) cancelRun(executionID int) bool {
	a.runsMu.Lock()
	run := a.runs[executionID]
	a.runsMu.Unlock()
	if run == nil {
		return false
	}
	select {
	case <-run.cancel:
	default:
		close(run.cancel)
	}
	return true
}

type executionChunkWriter struct {
	db interface {
		Exec(string, ...any) (sql.Result, error)
	}
	executionHostID int
	hostID          int
	file            *os.File
	mu              sync.Mutex
	seq             int
}

func (w *executionChunkWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n, err := w.file.Write(p)
	w.seq++
	_, _ = w.db.Exec(`INSERT INTO execution_log_chunks(execution_host_id, seq, stream, content) VALUES(?, ?, 'combined', ?)`, w.executionHostID, w.seq, string(p))
	return n, err
}

func (w *executionChunkWriter) NextSeq() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.seq++
	return w.seq
}
