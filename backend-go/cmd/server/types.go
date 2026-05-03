package main

import (
	"database/sql"
	"sync"
)

type app struct {
	db          *sql.DB
	jwtSecret   []byte
	dataDir     string
	logDir      string
	secretFile  string
	runs        map[int]*runningExecution
	runsMu      sync.Mutex
	healthRuns  map[int]bool
	healthMu    sync.Mutex
	secretBytes []byte
}

type config struct {
	addr          string
	dbPath        string
	dataDir       string
	logDir        string
	secretFile    string
	jwtSecret     string
	adminUsername string
	adminPassword string
}

type user struct {
	ID                 int    `json:"id"`
	Username           string `json:"username"`
	Role               string `json:"role"`
	IsActive           bool   `json:"is_active"`
	MustChangePassword bool   `json:"must_change_password"`
}

type actor struct {
	user   *user
	apiKey *int
}

type runningExecution struct {
	cancel chan struct{}
}

func (a actor) userIDPtr() *int {
	if a.user == nil {
		return nil
	}
	return &a.user.ID
}
