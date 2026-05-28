package main

import (
	"database/sql"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	_ "time/tzdata"

	_ "modernc.org/sqlite"
)

func main() {
	configureLocalTime()
	cfg := loadConfig()
	must(os.MkdirAll(cfg.dataDir, 0755))
	must(os.MkdirAll(cfg.logDir, 0755))

	db, err := sql.Open("sqlite", cfg.dbPath+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	must(err)
	db.SetMaxOpenConns(1)

	a := &app{db: db, jwtSecret: []byte(cfg.jwtSecret), dataDir: cfg.dataDir, logDir: cfg.logDir, secretFile: cfg.secretFile, runs: map[int]*runningExecution{}, healthRuns: map[int]bool{}}
	must(a.initSchema())
	must(a.bootstrapAdmin(cfg.adminUsername, cfg.adminPassword))
	go a.startHealthScheduler()

	srv := &http.Server{Addr: cfg.addr, Handler: a.routes(), ReadHeaderTimeout: 15 * time.Second}
	log.Printf("hp-deploy Go backend listening on %s", cfg.addr)
	log.Fatal(srv.ListenAndServe())
}

func configureLocalTime() {
	tz := getenv("TZ", "Asia/Shanghai")
	loc, err := time.LoadLocation(tz)
	if err != nil {
		log.Printf("load timezone %s failed: %v", tz, err)
		return
	}
	time.Local = loc
	now := time.Now()
	name, offset := now.Zone()
	log.Printf("timezone configured: TZ=%s local_time=%s zone=%s offset=%d", tz, now.Format("2006-01-02 15:04:05"), name, offset)
}

func loadConfig() config {
	dataDir := getenv("HP_DEPLOY_GO_DATA_DIR", "/app/data")
	dbPath := getenv("HP_DEPLOY_GO_DATABASE_PATH", sqlitePathFromURL(getenv("HP_DEPLOY_DATABASE_URL", "sqlite:////app/data/hp-deploy.sqlite3")))
	return config{
		addr:          getenv("HP_DEPLOY_GO_ADDR", ":8000"),
		dbPath:        dbPath,
		dataDir:       dataDir,
		logDir:        getenv("HP_DEPLOY_EXEC_LOG_DIR", filepath.Join(dataDir, "logs")),
		secretFile:    getenv("HP_DEPLOY_SECRET_KEY_FILE", filepath.Join(dataDir, "secret.key")),
		jwtSecret:     getenv("HP_DEPLOY_JWT_SECRET", "change-me-please-use-a-long-random-secret"),
		adminUsername: getenv("HP_DEPLOY_BOOTSTRAP_ADMIN_USERNAME", "xadmin"),
		adminPassword: getenv("HP_DEPLOY_BOOTSTRAP_ADMIN_PASSWORD", "admin123"),
	}
}

func getenv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func sqlitePathFromURL(raw string) string {
	if strings.HasPrefix(raw, "sqlite:///") {
		return strings.TrimPrefix(raw, "sqlite:///")
	}
	return raw
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
