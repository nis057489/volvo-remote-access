package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"
)

// ---- pairing: the phone asks for a code of eight digits, and the car trades it for a token of its own

const codeLife = 10 * time.Minute

type pairing struct {
	sync.Mutex
	code, name string
	until      time.Time
	wrong      int
	paired     int64 // the car that has used the last code
}

func newToken() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func hash(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

func cleanName(s, dflt string) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return -1
		}
		return r
	}, s))
	for len(s) > 50 { // the car has room for 59 bytes
		r := []rune(s)
		s = string(r[:len(r)-1])
	}
	if s == "" {
		return dflt
	}
	return s
}

func (s *server) pairBegin(w http.ResponseWriter, r *http.Request) {
	var q struct{ Name string }
	if json.NewDecoder(r.Body).Decode(&q) != nil {
		fail(w, 400, "This cannot be read.")
		return
	}
	n, err := rand.Int(rand.Reader, big.NewInt(100000000))
	if err != nil {
		broken(w, err)
		return
	}
	p := &s.pairing
	p.Lock()
	defer p.Unlock()
	p.code, p.name, p.until, p.wrong, p.paired = fmt.Sprintf("%08d", n), cleanName(q.Name, "My Volvo"), s.now().Add(codeLife), 0, 0
	reply(w, 200, map[string]any{"ok": true, "code": p.code, "until": p.until.Unix()})
}

func (s *server) pairState(w http.ResponseWriter, r *http.Request) {
	p := &s.pairing
	p.Lock()
	defer p.Unlock()
	reply(w, 200, map[string]any{"waiting": p.code != "" && s.now().Before(p.until), "paired": p.paired})
}

func (s *server) carPair(w http.ResponseWriter, r *http.Request) {
	var q struct{ Code string }
	if json.NewDecoder(r.Body).Decode(&q) != nil {
		fail(w, 400, "This cannot be read.")
		return
	}
	p := &s.pairing
	p.Lock()
	defer p.Unlock()
	if p.code == "" || !s.now().Before(p.until) || subtle.ConstantTimeCompare([]byte(q.Code), []byte(p.code)) != 1 {
		if p.wrong++; p.wrong >= 5 { // nobody gets to try them all
			p.code = ""
		}
		fail(w, 403, "The code is wrong or too old.")
		return
	}
	token := newToken()
	res, err := s.db.Exec("INSERT INTO cars (name, token, created) VALUES (?, ?, ?)", p.name, hash(token), s.now().Unix())
	if err != nil {
		broken(w, err)
		return
	}
	p.paired, _ = res.LastInsertId()
	p.code = ""
	log.Printf("car %d is paired", p.paired)
	reply(w, 200, map[string]any{"ok": true, "token": token, "name": p.name})
}

// ---- reports

type item struct {
	Run  string `json:"b"`
	N    int64  `json:"n"`
	T    int64  `json:"t"`
	Kind string `json:"k"`
	Lat  int64  `json:"lat"`
	Lon  int64  `json:"lon"`
	Live string `json:"live"`
	More string `json:"more"`
	Set  string `json:"set"`
	App  string `json:"app"`
	View int64  `json:"view"`
	ID   int64  `json:"id"`
	Go   bool   `json:"go"`
}

func block(name, text string) any {
	b, err := hex.DecodeString(text)
	if err != nil || len(b) != blockSize[name] {
		return nil
	}
	return b
}

func (s *server) carReport(w http.ResponseWriter, r *http.Request) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	var car int64
	if ok {
		err := s.db.QueryRow("SELECT id FROM cars WHERE token = ?", hash(token)).Scan(&car)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			broken(w, err)
			return
		}
	}
	if car == 0 {
		fail(w, 401, "This car is not known here.")
		return
	}
	var q struct {
		App   string
		Now   int64
		Items []json.RawMessage
	}
	if json.NewDecoder(r.Body).Decode(&q) != nil {
		fail(w, 400, "This cannot be read.")
		return
	}
	now := s.now().Unix()
	wrong := now - q.Now // the car's clock may be; it was so too when it noted all this
	if q.Now == 0 || (wrong > -5 && wrong < 5) {
		wrong = 0
	}
	tx, err := s.db.Begin()
	if err != nil {
		broken(w, err)
		return
	}
	defer tx.Rollback()
	for _, text := range q.Items {
		var i item
		// one that makes no sense is passed over: refused, the car would send it again for ever, and nothing after it
		if json.Unmarshal(text, &i) != nil || i.Run == "" || len(i.Run) > 16 || i.N <= 0 {
			continue
		}
		if i.T = min(i.T+wrong, now); i.T < 1700000000 {
			i.T = now
		}
		switch i.Kind {
		case "pos":
			if i.Lat < -90e6 || i.Lat > 90e6 || i.Lon < -180e6 || i.Lon > 180e6 {
				continue
			}
			_, err = tx.Exec("INSERT OR IGNORE INTO pos VALUES (?, ?, ?, ?, ?, ?)", car, i.Run, i.N, i.T, i.Lat, i.Lon)
		case "raw":
			_, err = tx.Exec("INSERT OR IGNORE INTO raw VALUES (?, ?, ?, ?, ?, ?, ?)", car, i.Run, i.N, i.T, block("live", i.Live), block("more", i.More), block("settings", i.Set))
		case "dest":
			state := "dismissed"
			if i.Go {
				state = "started"
			}
			_, err = tx.Exec("UPDATE dests SET state = ?, changed = ? WHERE id = ? AND car = ? AND state = 'waiting'", state, i.T, i.ID, car)
		}
		if err == nil {
			_, err = tx.Exec(`INSERT INTO runs VALUES (?1, ?2, ?3, ?3, ?4, ?5) ON CONFLICT DO UPDATE SET first = MIN(first, ?3), last = MAX(last, ?3),
				app = CASE WHEN ?4 = '' THEN app ELSE ?4 END, view_quiet = MAX(view_quiet, ?5)`, car, i.Run, i.T, cleanName(i.App, ""), max(0, min(i.View, 1e6)))
		}
		if err != nil {
			broken(w, err)
			return
		}
	}
	if _, err = tx.Exec("UPDATE cars SET seen = ?, app = ? WHERE id = ?", now, cleanName(q.App, ""), car); err == nil {
		err = tx.Commit()
	}
	if err != nil {
		broken(w, err)
		return
	}
	d, err := s.waitingDest(car)
	if err != nil {
		broken(w, err)
		return
	}
	reply(w, 200, map[string]any{"ok": true, "dest": d})
}
