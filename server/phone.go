package main

import (
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---- signing in: one password for the household, and a cookie for each phone

const cookieName = "vra"

type limiter struct {
	sync.Mutex
	from  time.Time
	wrong int
}

// blocked: ten wrong passwords in a minute, and nobody may try until it is over
func (l *limiter) blocked(now time.Time) bool {
	l.Lock()
	defer l.Unlock()
	if now.Sub(l.from) > time.Minute {
		l.from, l.wrong = now, 0
	}
	return l.wrong >= 10
}
func (l *limiter) miss() { l.Lock(); l.wrong++; l.Unlock() }

// session: with the password in it, a new password ends all of them
func (s *server) session(token string) string { return hash(token + "\n" + s.password) }

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	var q struct{ Password string }
	if json.NewDecoder(r.Body).Decode(&q) != nil {
		fail(w, 400, "This cannot be read.")
		return
	}
	if s.logins.blocked(s.now()) {
		fail(w, 429, "Too many tries. Wait a minute.")
		return
	}
	if subtle.ConstantTimeCompare([]byte(hash(q.Password)), []byte(hash(s.password))) != 1 {
		s.logins.miss()
		fail(w, 403, "That is not the password.")
		return
	}
	token := newToken()
	if _, err := s.db.Exec("INSERT INTO sessions VALUES (?, ?)", s.session(token), s.now().Unix()); err != nil {
		broken(w, err)
		return
	}
	secure := r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", MaxAge: 365 * 86400, HttpOnly: true, Secure: secure, SameSite: http.SameSiteStrictMode})
	reply(w, 200, map[string]any{"ok": true})
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	c, _ := r.Cookie(cookieName)
	if _, err := s.db.Exec("DELETE FROM sessions WHERE token = ?", s.session(c.Value)); err != nil {
		broken(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Path: "/", MaxAge: -1})
	reply(w, 200, map[string]any{"ok": true})
}

func (s *server) owner(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(cookieName); err == nil {
			var one int
			err := s.db.QueryRow("SELECT 1 FROM sessions WHERE token = ?", s.session(c.Value)).Scan(&one)
			if err == nil {
				next(w, r)
				return
			}
			if !errors.Is(err, sql.ErrNoRows) {
				broken(w, err)
				return
			}
		}
		fail(w, 401, "Sign in first.")
	}
}

// carID gives the car in the address, 0 after having answered that there is none
func (s *server) carID(w http.ResponseWriter, r *http.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var got int64
	err := s.db.QueryRow("SELECT id FROM cars WHERE id = ?", id).Scan(&got)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404, "There is no such car.")
	} else if err != nil {
		broken(w, err)
	}
	return got
}

// ---- the car now

type value struct {
	V float64 `json:"v"`
	T int64   `json:"t"`
}

type dest struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Lat  int64  `json:"lat"`
	Lon  int64  `json:"lon"`
}

type carView struct {
	ID     int64            `json:"id"`
	Name   string           `json:"name"`
	Seen   int64            `json:"seen"` // when it last reported
	App    string           `json:"app"`
	Pos    *point           `json:"pos"`
	Since  int64            `json:"since"` // parked since, or under way since
	Moving bool             `json:"moving"`
	Values map[string]value `json:"values"`
	Miles  *bool            `json:"miles"` // what the car is set to, if it is known
	Dest   *dest            `json:"dest"`  // waits for the car
	Told   *told            `json:"told"`  // what became of the one before
}

type told struct {
	Name  string `json:"name"`
	State string `json:"state"`
	T     int64  `json:"t"`
}

func (s *server) waitingDest(car int64) (*dest, error) {
	var d dest
	err := s.db.QueryRow("SELECT id, name, lat, lon FROM dests WHERE car = ? AND state = 'waiting' ORDER BY id DESC LIMIT 1", car).Scan(&d.ID, &d.Name, &d.Lat, &d.Lon)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &d, err
}

func (s *server) fields(car int64) ([]field, error) {
	rows, err := s.db.Query("SELECT key, block, at, type, scale, plus FROM fields WHERE car = ? ORDER BY key", car)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []field{}
	for rows.Next() {
		var f field
		if err := rows.Scan(&f.Key, &f.Block, &f.At, &f.Type, &f.Scale, &f.Plus); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// latest gives the last known content of each block, and when that was
func (s *server) latest(car int64) (map[string][]byte, map[string]int64, error) {
	b, t := map[string][]byte{}, map[string]int64{}
	for name := range blockSize {
		var data []byte
		var at int64
		err := s.db.QueryRow("SELECT "+name+", t FROM raw WHERE car = ? AND "+name+" IS NOT NULL ORDER BY t DESC, n DESC LIMIT 1", car).Scan(&data, &at)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		b[name], t[name] = data, at
	}
	return b, t, nil
}

func (s *server) fill(c *carView) error {
	now := s.now().Unix()
	last, err := s.db.last(c.ID)
	if err != nil {
		return err
	}
	if last > 0 {
		ps, err := s.db.points(c.ID, last-3*86400, last)
		if err != nil {
			return err
		}
		p := ps[len(ps)-1]
		c.Pos, c.Since = &p, p.T
		if ts := findTrips(ps, now); len(ts) > 0 {
			t := ts[len(ts)-1]
			if c.Moving = t.Open; t.Open {
				c.Since = t.From.T
			} else {
				c.Since = t.To.T
			}
		}
	}
	fs, err := s.fields(c.ID)
	if err != nil {
		return err
	}
	c.Values = map[string]value{}
	b, t, err := s.latest(c.ID)
	if err != nil {
		return err
	}
	c.Miles = inMiles(b["live"])
	for k, v := range known(b) {
		block := "more"
		if k == "range" || strings.HasPrefix(k, "tyre_") {
			block = "live"
		}
		c.Values[k] = value{v, t[block]}
	}
	for _, f := range fs {
		if v, ok := f.read(b[f.Block]); ok {
			c.Values[f.Key] = value{v, t[f.Block]}
		}
	}
	if c.Dest, err = s.waitingDest(c.ID); err != nil {
		return err
	}
	var d told
	err = s.db.QueryRow("SELECT name, state, changed FROM dests WHERE car = ? AND state IN ('started', 'dismissed') AND changed > ? ORDER BY id DESC LIMIT 1", c.ID, now-86400).Scan(&d.Name, &d.State, &d.T)
	if err == nil {
		c.Told = &d
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return nil
}

func (s *server) cars(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query("SELECT id, name, seen, app FROM cars ORDER BY id")
	if err != nil {
		broken(w, err)
		return
	}
	out := []*carView{}
	for rows.Next() {
		c := &carView{}
		if err = rows.Scan(&c.ID, &c.Name, &c.Seen, &c.App); err != nil {
			break
		}
		out = append(out, c)
	}
	rows.Close() // before the next question: there is one connection
	if err == nil {
		err = rows.Err()
	}
	for _, c := range out {
		if err == nil {
			err = s.fill(c)
		}
	}
	if err != nil {
		broken(w, err)
		return
	}
	reply(w, 200, map[string]any{"now": s.now().Unix(), "version": version, "tiles": s.tiles, "credit": s.credit, "cars": out})
}

func (s *server) rename(w http.ResponseWriter, r *http.Request) {
	id := s.carID(w, r)
	if id == 0 {
		return
	}
	var q struct{ Name string }
	if json.NewDecoder(r.Body).Decode(&q) != nil || cleanName(q.Name, "") == "" {
		fail(w, 400, "It needs a name.")
		return
	}
	if _, err := s.db.Exec("UPDATE cars SET name = ? WHERE id = ?", cleanName(q.Name, ""), id); err != nil {
		broken(w, err)
		return
	}
	reply(w, 200, map[string]any{"ok": true})
}

func (s *server) remove(w http.ResponseWriter, r *http.Request) {
	id := s.carID(w, r)
	if id == 0 {
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		broken(w, err)
		return
	}
	defer tx.Rollback()
	for _, q := range []string{"DELETE FROM pos WHERE car = ?", "DELETE FROM raw WHERE car = ?", "DELETE FROM runs WHERE car = ?", "DELETE FROM dests WHERE car = ?", "DELETE FROM fields WHERE car = ?", "DELETE FROM cars WHERE id = ?"} {
		if _, err = tx.Exec(q, id); err != nil {
			broken(w, err)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		broken(w, err)
		return
	}
	reply(w, 200, map[string]any{"ok": true})
}

// ---- trips

func number(r *http.Request, key string, dflt int64) int64 {
	if v, err := strconv.ParseInt(r.URL.Query().Get(key), 10, 64); err == nil {
		return v
	}
	return dflt
}

// trips gives those of a month, newest first; before: the end of that month
func (s *server) trips(w http.ResponseWriter, r *http.Request) {
	id := s.carID(w, r)
	if id == 0 {
		return
	}
	now := s.now().Unix()
	before := number(r, "before", now)
	from := before - 31*86400
	ps, err := s.db.points(id, from, before)
	if err != nil {
		broken(w, err)
		return
	}
	var older int
	if err := s.db.QueryRow("SELECT EXISTS (SELECT 1 FROM pos WHERE car = ? AND t < ?)", id, from).Scan(&older); err != nil {
		broken(w, err)
		return
	}
	ts := findTrips(ps, now)
	slices.Reverse(ts)
	if ts == nil {
		ts = []trip{}
	}
	reply(w, 200, map[string]any{"trips": ts, "from": from, "older": older == 1})
}

func (s *server) track(w http.ResponseWriter, r *http.Request) {
	id := s.carID(w, r)
	if id == 0 {
		return
	}
	from, to := number(r, "from", 0), number(r, "to", 0)
	if to-from > 3*86400 {
		fail(w, 400, "That is too long.")
		return
	}
	ps, err := s.db.points(id, from, to)
	if err != nil {
		broken(w, err)
		return
	}
	if ps == nil {
		ps = []point{}
	}
	reply(w, 200, map[string]any{"points": ps})
}

// runs tells for each start of the app how long it went on, and how long after the car last moved: what is possible while it is parked hangs on that
func (s *server) runs(w http.ResponseWriter, r *http.Request) {
	id := s.carID(w, r)
	if id == 0 {
		return
	}
	type run struct {
		First  int64  `json:"first"`
		Last   int64  `json:"last"`
		App    string `json:"app"`
		Quiet  int64  `json:"quiet"`  // the longest time without a sign of the screen's program
		Parked int64  `json:"parked"` // when the car last stopped in this run; 0: it did not move, or is moving
	}
	rows, err := s.db.Query("SELECT first, last, app, view_quiet FROM runs WHERE car = ? ORDER BY last DESC LIMIT 30", id)
	if err != nil {
		broken(w, err)
		return
	}
	out := []run{}
	for rows.Next() {
		var x run
		if err = rows.Scan(&x.First, &x.Last, &x.App, &x.Quiet); err != nil {
			break
		}
		out = append(out, x)
	}
	rows.Close()
	if err == nil {
		err = rows.Err()
	}
	for i := range out {
		var ps []point
		if err == nil {
			ps, err = s.db.points(id, max(out[i].First, out[i].Last-3*86400), out[i].Last)
		}
		if ts := findTrips(ps, s.now().Unix()); len(ts) > 0 && !ts[len(ts)-1].Open {
			out[i].Parked = ts[len(ts)-1].To.T
		}
	}
	if err != nil {
		broken(w, err)
		return
	}
	reply(w, 200, map[string]any{"runs": out})
}

// ---- finding out which value is which

func (s *server) raw(w http.ResponseWriter, r *http.Request) {
	id := s.carID(w, r)
	if id == 0 {
		return
	}
	b, t, err := s.latest(id)
	if err != nil {
		broken(w, err)
		return
	}
	fs, err := s.fields(id)
	if err != nil {
		broken(w, err)
		return
	}
	type one struct {
		Name string `json:"name"`
		Hex  string `json:"hex"`
		T    int64  `json:"t"`
	}
	blocks := []one{}
	for _, name := range []string{"live", "more", "settings"} {
		if b[name] != nil {
			blocks = append(blocks, one{name, hex.EncodeToString(b[name]), t[name]})
		}
	}
	reply(w, 200, map[string]any{"now": s.now().Unix(), "blocks": blocks, "fields": fs})
}

func (s *server) rawHistory(w http.ResponseWriter, r *http.Request) {
	id := s.carID(w, r)
	if id == 0 {
		return
	}
	q := r.URL.Query()
	f := field{Key: "speed", Block: q.Get("block"), At: int(number(r, "at", -1)), Type: q.Get("type"), Scale: 1}
	if v, err := strconv.ParseFloat(q.Get("scale"), 64); err == nil {
		f.Scale = v
	}
	if v, err := strconv.ParseFloat(q.Get("plus"), 64); err == nil {
		f.Plus = v
	}
	if !f.valid() {
		fail(w, 400, "There is no such value.")
		return
	}
	to := number(r, "to", s.now().Unix())
	rows, err := s.db.Query("SELECT t, "+f.Block+" FROM raw WHERE car = ? AND t BETWEEN ? AND ? AND "+f.Block+" IS NOT NULL ORDER BY t, n", id, to-7*86400, to) // the block's name has been checked
	if err != nil {
		broken(w, err)
		return
	}
	defer rows.Close()
	out := []value{}
	last := math.Inf(1)
	for rows.Next() {
		var t int64
		var b []byte
		if err := rows.Scan(&t, &b); err != nil {
			broken(w, err)
			return
		}
		if v, ok := f.read(b); ok && v != last {
			out = append(out, value{v, t})
			last = v
		}
	}
	if err := rows.Err(); err != nil {
		broken(w, err)
		return
	}
	if len(out) > 500 {
		out = out[len(out)-500:]
	}
	reply(w, 200, map[string]any{"changes": out})
}

func (s *server) setFields(w http.ResponseWriter, r *http.Request) {
	id := s.carID(w, r)
	if id == 0 {
		return
	}
	var q struct{ Fields []field }
	if json.NewDecoder(r.Body).Decode(&q) != nil {
		fail(w, 400, "This cannot be read.")
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		broken(w, err)
		return
	}
	defer tx.Rollback()
	_, err = tx.Exec("DELETE FROM fields WHERE car = ?", id)
	for _, f := range q.Fields {
		if !f.valid() {
			fail(w, 400, "There is no such value.")
			return
		}
		if err == nil {
			_, err = tx.Exec("INSERT OR REPLACE INTO fields VALUES (?, ?, ?, ?, ?, ?, ?)", id, f.Key, f.Block, f.At, f.Type, f.Scale, f.Plus)
		}
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		broken(w, err)
		return
	}
	reply(w, 200, map[string]any{"ok": true})
}

// ---- a destination for the car

func (s *server) destNew(w http.ResponseWriter, r *http.Request) {
	id := s.carID(w, r)
	if id == 0 {
		return
	}
	var q dest
	if json.NewDecoder(r.Body).Decode(&q) != nil || q.Lat < -90e6 || q.Lat > 90e6 || q.Lon < -180e6 || q.Lon > 180e6 || (q.Lat == 0 && q.Lon == 0) {
		fail(w, 400, "This is no place.")
		return
	}
	now := s.now().Unix()
	_, err := s.db.Exec("UPDATE dests SET state = 'replaced', changed = ? WHERE car = ? AND state = 'waiting'", now, id)
	if err == nil {
		_, err = s.db.Exec("INSERT INTO dests (car, name, lat, lon, created, changed) VALUES (?, ?, ?, ?, ?, ?)", id, cleanName(q.Name, "Place on the map"), q.Lat, q.Lon, now, now)
	}
	if err != nil {
		broken(w, err)
		return
	}
	reply(w, 200, map[string]any{"ok": true})
}

func (s *server) destCancel(w http.ResponseWriter, r *http.Request) {
	id := s.carID(w, r)
	if id == 0 {
		return
	}
	if _, err := s.db.Exec("UPDATE dests SET state = 'cancelled', changed = ? WHERE car = ? AND state = 'waiting'", s.now().Unix(), id); err != nil {
		broken(w, err)
		return
	}
	reply(w, 200, map[string]any{"ok": true})
}
