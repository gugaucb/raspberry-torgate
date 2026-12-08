package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func (a *App) db(sql string, asJSON bool) ([]byte, error) {
	args := []string{}
	if asJSON {
		args = append(args, "-json")
	}
	args = append(args, filepath.Join(a.cfg.DataDir, "metrics.sqlite"), sql)
	return exec.Command("sqlite3", args...).CombinedOutput()
}
func (a *App) initDB() {
	_, err := a.db("PRAGMA busy_timeout=2000; CREATE TABLE IF NOT EXISTS metric(at INTEGER PRIMARY KEY,down REAL NOT NULL,up REAL NOT NULL); CREATE TABLE IF NOT EXISTS event(at TEXT NOT NULL,kind TEXT NOT NULL,message TEXT NOT NULL);", false)
	if err != nil {
		log.Printf("Histórico SQLite indisponível: %v", err)
	}
}
func (a *App) persistDB(s Sample) {
	sql := fmt.Sprintf("PRAGMA busy_timeout=2000; BEGIN; INSERT OR REPLACE INTO metric(at,down,up) VALUES(%d,%.8f,%.8f); DELETE FROM metric WHERE at < %d; COMMIT;", s.At, s.Down, s.Up, time.Now().Add(-7*24*time.Hour).Unix())
	if b, err := a.db(sql, false); err != nil {
		log.Printf("Falha SQLite: %v (%s)", err, strings.TrimSpace(string(b)))
	}
}
func (a *App) loadDB() {
	a.initDB()
	b, err := a.db("SELECT at,down,up FROM metric ORDER BY at ASC LIMIT 11000;", true)
	if err == nil {
		var samples []Sample
		if json.Unmarshal(b, &samples) == nil {
			a.st.History = samples
		}
	}
	b, err = a.db("SELECT at,kind,message FROM event ORDER BY at DESC LIMIT 100;", true)
	if err == nil {
		var events []Event
		if json.Unmarshal(b, &events) == nil {
			a.st.Events = events
		}
	}
}
func quoteSQL(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
func (a *App) eventDB(e Event) {
	sql := fmt.Sprintf("PRAGMA busy_timeout=2000; BEGIN; INSERT INTO event(at,kind,message) VALUES(%s,%s,%s); DELETE FROM event WHERE rowid NOT IN (SELECT rowid FROM event ORDER BY at DESC LIMIT 100); COMMIT;", quoteSQL(e.At), quoteSQL(e.Kind), quoteSQL(e.Message))
	if _, err := a.db(sql, false); err != nil {
		log.Printf("Falha ao persistir evento: %v", err)
	}
}
