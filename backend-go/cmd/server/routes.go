package main

import "net/http"

func (a *app) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "backend": "go"})
	})

	mux.HandleFunc("POST /api/auth/login", a.login)
	mux.HandleFunc("POST /api/auth/logout", a.requireUser(a.ok))
	mux.HandleFunc("POST /api/auth/change-password", a.requireUser(a.changePassword))
	mux.HandleFunc("GET /api/auth/me", a.requireUser(func(w http.ResponseWriter, r *http.Request, u user) { writeJSON(w, 200, a.userOut(u.ID)) }))

	mux.HandleFunc("GET /api/users", a.requireAdmin(a.listUsers))
	mux.HandleFunc("POST /api/users", a.requireAdmin(a.createUser))
	mux.HandleFunc("PUT /api/users/{id}", a.requireAdmin(a.updateUser))
	mux.HandleFunc("POST /api/users/{id}/reset-password", a.requireAdmin(a.resetPassword))
	mux.HandleFunc("DELETE /api/users/{id}", a.requireAdmin(a.deleteUser))

	mux.HandleFunc("GET /api/task-groups", a.requireAdmin(a.listTaskGroups))
	mux.HandleFunc("POST /api/task-groups", a.requireAdmin(a.createTaskGroup))
	mux.HandleFunc("PUT /api/task-groups/{id}", a.requireAdmin(a.updateTaskGroup))
	mux.HandleFunc("DELETE /api/task-groups/{id}", a.requireAdmin(a.deleteTaskGroup))

	mux.HandleFunc("GET /api/hosts", a.requireAdmin(a.listHosts))
	mux.HandleFunc("POST /api/hosts", a.requireAdmin(a.createHost))
	mux.HandleFunc("PUT /api/hosts/{id}", a.requireAdmin(a.updateHost))
	mux.HandleFunc("DELETE /api/hosts/{id}", a.requireAdmin(a.deleteHost))
	mux.HandleFunc("POST /api/hosts/{id}/test", a.requireAdmin(a.hostTest))
	mux.HandleFunc("GET /api/hosts/{id}/files/list", a.requireAdmin(a.listHostFiles))
	mux.HandleFunc("GET /api/hosts/{id}/files/read", a.requireAdmin(a.readHostFile))
	mux.HandleFunc("GET /api/hosts/{id}/files/image", a.requireAdmin(a.previewHostImage))
	mux.HandleFunc("PUT /api/hosts/{id}/files/write", a.requireAdmin(a.writeHostFile))
	mux.HandleFunc("POST /api/hosts/{id}/files/upload", a.requireAdmin(a.uploadHostFiles))
	mux.HandleFunc("DELETE /api/hosts/{id}/files", a.requireAdmin(a.deleteHostFile))

	mux.HandleFunc("GET /api/ssh-keys", a.requireAdmin(a.listSSHKeys))
	mux.HandleFunc("POST /api/ssh-keys", a.requireAdmin(a.createSSHKey))
	mux.HandleFunc("POST /api/ssh-keys/generate", a.requireAdmin(a.generateSSHKey))
	mux.HandleFunc("PUT /api/ssh-keys/{id}", a.requireAdmin(a.updateSSHKey))
	mux.HandleFunc("DELETE /api/ssh-keys/{id}", a.requireAdmin(a.deleteSSHKey))

	mux.HandleFunc("GET /api/notification-configs", a.requireAdmin(a.listNotifications))
	mux.HandleFunc("POST /api/notification-configs", a.requireAdmin(a.createNotification))
	mux.HandleFunc("PUT /api/notification-configs/{id}", a.requireAdmin(a.updateNotification))
	mux.HandleFunc("POST /api/notification-configs/{id}/test", a.requireAdmin(a.testNotification))
	mux.HandleFunc("DELETE /api/notification-configs/{id}", a.requireAdmin(a.deleteNotification))

	mux.HandleFunc("GET /api/health-checks", a.requireAdmin(a.listHealthChecks))
	mux.HandleFunc("POST /api/health-checks", a.requireAdmin(a.createHealthCheck))
	mux.HandleFunc("GET /api/health-checks/{id}/records", a.requireAdmin(a.healthCheckRecords))
	mux.HandleFunc("POST /api/health-checks/{id}/run", a.requireAdmin(a.runHealthCheckNow))
	mux.HandleFunc("PUT /api/health-checks/{id}", a.requireAdmin(a.updateHealthCheck))
	mux.HandleFunc("DELETE /api/health-checks/{id}", a.requireAdmin(a.deleteHealthCheck))

	mux.HandleFunc("GET /api/api-keys", a.requireAdmin(a.listAPIKeys))
	mux.HandleFunc("POST /api/api-keys", a.requireAdmin(a.createAPIKey))
	mux.HandleFunc("PUT /api/api-keys/{id}", a.requireAdmin(a.updateAPIKey))
	mux.HandleFunc("DELETE /api/api-keys/{id}", a.requireAdmin(a.deleteAPIKey))

	mux.HandleFunc("GET /api/tasks", a.requireActor(a.listTasks))
	mux.HandleFunc("GET /api/tasks/{id}", a.requireActor(a.getTask))
	mux.HandleFunc("POST /api/tasks", a.requireAdmin(a.createTask))
	mux.HandleFunc("PUT /api/tasks/{id}", a.requireAdmin(a.updateTask))
	mux.HandleFunc("DELETE /api/tasks/{id}", a.requireAdmin(a.deleteTask))
	mux.HandleFunc("POST /api/tasks/{id}/copy", a.requireAdmin(a.copyTask))
	mux.HandleFunc("GET /api/tasks/{id}/params", a.requireActor(a.taskParams))
	mux.HandleFunc("PUT /api/tasks/{id}/params", a.requireAdmin(a.saveTaskParams))
	mux.HandleFunc("POST /api/tasks/{id}/run", a.requireActor(a.runTask))
	mux.HandleFunc("GET /api/tasks/{id}/executions", a.requireActor(a.taskExecutions))
	mux.HandleFunc("GET /api/tasks/{id}/log-paths/{lpID}/list", a.requireActor(a.listRemoteLogs))
	mux.HandleFunc("GET /api/tasks/{id}/log-paths/{lpID}/preview", a.requireActor(a.previewRemoteLog))
	mux.HandleFunc("GET /api/tasks/{id}/log-paths/{lpID}/stat", a.requireActor(a.statRemoteLog))
	mux.HandleFunc("POST /api/tasks/{id}/log-paths/{lpID}/clear", a.requireAdmin(a.clearRemoteLog))
	mux.HandleFunc("DELETE /api/tasks/{id}/log-paths/{lpID}/file", a.requireAdmin(a.deleteRemoteLog))
	mux.HandleFunc("GET /api/tasks/{id}/log-paths/{lpID}/download", a.requireActor(a.downloadRemoteLog))

	mux.HandleFunc("GET /api/executions/{id}", a.requireActor(a.getExecution))
	mux.HandleFunc("POST /api/executions/{id}/cancel", a.requireActor(a.cancelExecution))
	mux.HandleFunc("GET /api/executions/{id}/log/{hostID}", a.requireActor(a.executionLog))
	mux.HandleFunc("GET /api/executions/{id}/log/{hostID}/preview", a.requireActor(a.executionLog))

	mux.HandleFunc("GET /api/settings", a.requireAdmin(a.getSettings))
	mux.HandleFunc("PUT /api/settings", a.requireAdmin(a.updateSettings))
	mux.HandleFunc("GET /api/system/settings", a.requireUser(a.getSettings))
	mux.HandleFunc("PUT /api/system/settings", a.requireAdmin(a.updateSettings))
	mux.HandleFunc("GET /api/overview", a.requireUser(a.overview))
	mux.HandleFunc("GET /api/system/overview", a.requireUser(a.overview))
	mux.HandleFunc("GET /api/audit-logs", a.requireAdmin(a.listAuditLogs))

	mux.HandleFunc("GET /ws/executions/{id}", a.executionWS)
	mux.HandleFunc("GET /ws/tasks/{id}/log-paths/{lpID}/tail", a.tailLogWS)
	mux.HandleFunc("GET /ws/hosts/{id}/terminal", a.terminalWS)
	return withCORS(mux)
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-HP-Deploy-Key")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
