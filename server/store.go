package main

import (
	"database/sql"

	_ "modernc.org/sqlite"
)

type store struct{ *sql.DB }

const schema = `
CREATE TABLE IF NOT EXISTS cars (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, token TEXT NOT NULL UNIQUE, created INTEGER NOT NULL, seen INTEGER NOT NULL DEFAULT 0, app TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS pos (car INTEGER NOT NULL, run TEXT NOT NULL, n INTEGER NOT NULL, t INTEGER NOT NULL, lat INTEGER NOT NULL, lon INTEGER NOT NULL, PRIMARY KEY (car, run, n)) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS pos_t ON pos (car, t);
CREATE TABLE IF NOT EXISTS raw (car INTEGER NOT NULL, run TEXT NOT NULL, n INTEGER NOT NULL, t INTEGER NOT NULL, live BLOB, more BLOB, settings BLOB, PRIMARY KEY (car, run, n)) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS raw_t ON raw (car, t);
CREATE TABLE IF NOT EXISTS runs (car INTEGER NOT NULL, run TEXT NOT NULL, first INTEGER NOT NULL, last INTEGER NOT NULL, app TEXT NOT NULL DEFAULT '', view_quiet INTEGER NOT NULL DEFAULT 0, PRIMARY KEY (car, run)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS dests (id INTEGER PRIMARY KEY AUTOINCREMENT, car INTEGER NOT NULL, name TEXT NOT NULL, lat INTEGER NOT NULL, lon INTEGER NOT NULL, created INTEGER NOT NULL, state TEXT NOT NULL DEFAULT 'waiting', changed INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS fields (car INTEGER NOT NULL, key TEXT NOT NULL, block TEXT NOT NULL, at INTEGER NOT NULL, type TEXT NOT NULL, scale REAL NOT NULL, plus REAL NOT NULL, PRIMARY KEY (car, key)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS sessions (token TEXT PRIMARY KEY, created INTEGER NOT NULL) WITHOUT ROWID;
`

func openStore(path string) (*store, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // one household: simple, and never "database is locked"
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return &store{db}, nil
}

// tidy forgets what is older than this, but never the last known of a car that has not been driven for long
func (s *store) tidy(before int64) error {
	for _, table := range []string{"pos", "raw"} {
		if _, err := s.Exec("DELETE FROM "+table+" WHERE t < ?1 AND t < (SELECT MAX(t) FROM "+table+" AS x WHERE x.car = "+table+".car) - 86400", before); err != nil {
			return err
		}
	}
	for _, q := range []string{"DELETE FROM runs WHERE last < ?", "DELETE FROM dests WHERE changed < ? AND state != 'waiting'", "DELETE FROM sessions WHERE created < ?"} {
		if _, err := s.Exec(q, before); err != nil {
			return err
		}
	}
	return nil
}

type point struct {
	T   int64 `json:"t"`
	Lat int64 `json:"lat"` // millionths of a degree, as everywhere here
	Lon int64 `json:"lon"`
}

func (s *store) points(car, from, to int64) ([]point, error) {
	rows, err := s.Query("SELECT t, lat, lon FROM pos WHERE car = ? AND t BETWEEN ? AND ? ORDER BY t, run, n", car, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []point
	for rows.Next() {
		var p point
		if err := rows.Scan(&p.T, &p.Lat, &p.Lon); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// last gives the time of the last position; 0: there is none
func (s *store) last(car int64) (t int64, err error) {
	err = s.QueryRow("SELECT COALESCE(MAX(t), 0) FROM pos WHERE car = ?", car).Scan(&t)
	return
}
