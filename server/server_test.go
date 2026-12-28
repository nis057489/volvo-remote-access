package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type world struct {
	*testing.T
	s      *server
	h      http.Handler
	at     time.Time
	cookie *http.Cookie
}

func start(t *testing.T) *world {
	db, err := openStore(t.TempDir() + "/remote.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	w := &world{T: t, at: time.Unix(1790000000, 0)}
	w.s = &server{db: db, password: "correct horse", now: func() time.Time { return w.at }, tiles: "https://tiles.example/{z}/{x}/{y}.png"}
	w.h = w.s.handler()
	return w
}

func (w *world) call(method, path string, body any, headers ...string) (int, map[string]any) {
	w.Helper()
	var b bytes.Buffer
	if s, ok := body.(string); ok {
		b.WriteString(s)
	} else if body != nil {
		json.NewEncoder(&b).Encode(body)
	}
	r := httptest.NewRequest(method, path, &b)
	for i := 0; i < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	if w.cookie != nil {
		r.AddCookie(w.cookie)
	}
	a := httptest.NewRecorder()
	w.h.ServeHTTP(a, r)
	for _, c := range a.Result().Cookies() {
		w.cookie = c
	}
	var o map[string]any
	json.Unmarshal(a.Body.Bytes(), &o)
	return a.Code, o
}

func (w *world) must(method, path string, body any, headers ...string) map[string]any {
	w.Helper()
	code, o := w.call(method, path, body, headers...)
	if code != 200 {
		w.Fatalf("%s %s: %d %v", method, path, code, o)
	}
	return o
}

func (w *world) pair() string {
	w.Helper()
	w.must("POST", "/api/login", map[string]string{"password": "correct horse"})
	code := w.must("POST", "/api/pair", map[string]string{"name": "XC40"})["code"]
	return "Bearer " + w.must("POST", "/api/car/pair", map[string]any{"code": code})["token"].(string)
}

func (w *world) report(token string, clock int64, items ...string) map[string]any {
	w.Helper()
	return w.must("POST", "/api/car/report", fmt.Sprintf(`{"v":1,"app":"0.1.0","now":%d,"items":[%s]}`, clock, strings.Join(items, ",")), "Authorization", token)
}

func (w *world) car() map[string]any {
	w.Helper()
	return w.must("GET", "/api/cars", nil)["cars"].([]any)[0].(map[string]any)
}

func pos(n int, t int64, lat, lon int) string {
	return fmt.Sprintf(`{"b":"aa","n":%d,"t":%d,"k":"pos","lat":%d,"lon":%d}`, n, t, lat, lon)
}

func TestNothingWithoutSigningIn(t *testing.T) {
	w := start(t)
	for _, p := range []string{"GET /api/cars", "GET /api/pair", "POST /api/pair", "GET /api/cars/1/trips", "GET /api/cars/1/track", "GET /api/cars/1/runs", "GET /api/cars/1/raw", "GET /api/cars/1/raw/history",
		"POST /api/cars/1/fields", "POST /api/cars/1/dest", "DELETE /api/cars/1/dest", "POST /api/cars/1/name", "DELETE /api/cars/1", "POST /api/logout"} {
		m, path, _ := strings.Cut(p, " ")
		if code, _ := w.call(m, path, "{}"); code != 401 {
			t.Errorf("%s: %d", p, code)
		}
	}
	if code, _ := w.call("POST", "/api/car/report", `{"items":[]}`, "Authorization", "Bearer wrong"); code != 401 {
		t.Error("a report without a token:", code)
	}
}

func TestSigningIn(t *testing.T) {
	w := start(t)
	for range 10 {
		if code, _ := w.call("POST", "/api/login", map[string]string{"password": "wrong"}); code != 403 {
			t.Fatal(code)
		}
	}
	good := map[string]string{"password": "correct horse"}
	if code, _ := w.call("POST", "/api/login", good); code != 429 {
		t.Fatal("no end to guessing:", code)
	}
	w.at = w.at.Add(2 * time.Minute)
	w.must("POST", "/api/login", good)
	if !w.cookie.HttpOnly || w.cookie.SameSite != http.SameSiteStrictMode {
		t.Error("the cookie is not safe")
	}
	w.must("GET", "/api/cars", nil)
	if code, _ := w.call("POST", "/api/pair", "{}", "Origin", "https://evil.example"); code != 403 {
		t.Error("another website may act:", code)
	}
	w.s.password = "another password"
	if code, _ := w.call("GET", "/api/cars", nil); code != 401 {
		t.Error("a new password does not end the old sessions")
	}
}

func TestPairing(t *testing.T) {
	w := start(t)
	w.must("POST", "/api/login", map[string]string{"password": "correct horse"})
	code := w.must("POST", "/api/pair", map[string]string{"name": "XC40"})["code"].(string)
	for range 5 {
		w.call("POST", "/api/car/pair", map[string]string{"code": "x"})
	}
	if got, _ := w.call("POST", "/api/car/pair", map[string]string{"code": code}); got != 403 {
		t.Error("the code survives guessing")
	}
	code = w.must("POST", "/api/pair", map[string]string{"name": "XC40"})["code"].(string)
	w.at = w.at.Add(11 * time.Minute)
	if got, _ := w.call("POST", "/api/car/pair", map[string]string{"code": code}); got != 403 {
		t.Error("the code does not grow old")
	}
	code = w.must("POST", "/api/pair", map[string]string{"name": "XC40"})["code"].(string)
	w.must("POST", "/api/car/pair", map[string]string{"code": code})
	if got, _ := w.call("POST", "/api/car/pair", map[string]string{"code": code}); got != 403 {
		t.Error("the code works twice")
	}
	if w.must("GET", "/api/pair", nil)["paired"].(float64) != 1 {
		t.Error("the phone does not learn of it")
	}
}

func TestReports(t *testing.T) {
	w := start(t)
	token := w.pair()
	now := w.at.Unix()
	// the car's clock is an hour behind; one entry is nonsense, one is sent twice
	w.report(token, now-3600, pos(1, now-3600-60, 57700000, 11900000), `{"b":7}`, `"x"`, pos(2, now-3600, 57700100, 11900000), pos(2, now-3600, 57700100, 11900000))
	c := w.car()
	p := c["pos"].(map[string]any)
	if int64(p["t"].(float64)) != now || p["lat"].(float64) != 57700100 {
		t.Error("position:", p, now)
	}
	w.report(token, now-3600, pos(1, now-3600-60, 57700000, 11900000))
	var n int
	w.s.db.QueryRow("SELECT COUNT(*) FROM pos").Scan(&n)
	if n != 2 {
		t.Error("kept", n)
	}
	w.report(token, now, pos(3, now+99999, 57700200, 11900000)) // never from the future
	if got := w.car()["pos"].(map[string]any)["t"].(float64); int64(got) != now {
		t.Error("from the future:", got)
	}
}

// a drive of ten minutes eastwards at 14 m/s, a position every 10 s
func drive(n int, from int64, lon int) (items []string, end int) {
	for i := range 60 {
		lon += 2350
		items = append(items, pos(n+i, from+int64(i*10), 57700000, lon))
	}
	return items, lon
}

func TestTrips(t *testing.T) {
	w := start(t)
	token := w.pair()
	t0 := w.at.Unix()
	var items []string
	for i := range 5 { // parked, the receiver wanders a little
		items = append(items, pos(i+1, t0+int64(i*60), 57700000+i%2*200, 11900000))
	}
	way, end := drive(100, t0+300, 11900000)
	items = append(items, way...)
	w.at = time.Unix(t0+900, 0)
	w.report(token, t0+900, items[:len(items)-2]...)
	if c := w.car(); c["moving"] != true || int64(c["since"].(float64)) != t0+300 { // the last sign of it within 150 m
		t.Error("under way:", c["moving"], c["since"], t0)
	}
	w.report(token, t0+900, items[len(items)-2:]...)
	for i := range 6 {
		w.report(token, t0+900, pos(200+i, t0+900+int64(i*60), 57700000, end+300))
	}
	w.at = time.Unix(t0+1300, 0)
	w.report(token, t0+1300, pos(300, t0+1300, 57700000, end))
	if c := w.car(); c["moving"] != false || int64(c["since"].(float64)) != t0+890 {
		t.Error("parked:", c["moving"], c["since"], t0+890)
	}
	// the next day it drives back, with an offline queue that comes late
	back, _ := drive(400, t0+86400, end)
	w.at = time.Unix(t0+90000, 0)
	w.report(token, t0+90000, back...)
	ts := w.must("GET", "/api/cars/1/trips", nil)["trips"].([]any)
	if len(ts) != 2 {
		t.Fatal(len(ts), "trips", ts)
	}
	first := ts[1].(map[string]any)
	if m := first["metres"].(float64); m < 8000 || m > 8800 {
		t.Error("metres:", m)
	}
	if first["open"] != false {
		t.Error("it is over")
	}
	track := w.must("GET", fmt.Sprintf("/api/cars/1/track?from=%d&to=%d", t0+240, t0+890), nil)["points"].([]any)
	if len(track) != 61 {
		t.Error("track:", len(track))
	}
}

func TestABadPositionIsNoTrip(t *testing.T) {
	ps := []point{{0, 57700000, 11900000}, {60, 57700000, 11900000}, {63, 0, 0}, {66, 57700000, 11900000}, {126, 57700000, 11900000}}
	if ts := findTrips(ps, 200); len(ts) != 0 {
		t.Error(ts)
	}
	if ts := findTrips(nil, 200); len(ts) != 0 {
		t.Error(ts)
	}
}

func TestValues(t *testing.T) {
	w := start(t)
	token := w.pair()
	now := w.at.Unix()
	raw := func(n int, live, more string) string {
		return fmt.Sprintf(`{"b":"aa","n":%d,"t":%d,"k":"raw","live":"%s","more":"%s","set":""}`, n, now+int64(n), live, more)
	}
	w.at = w.at.Add(time.Minute)
	w.report(token, now+60, raw(1, "2c01"+strings.Repeat("00", 38), "01"+strings.Repeat("00", 13)), raw(2, "2b01"+strings.Repeat("00", 38), ""))
	fields := []field{{"fuel", "live", 0, "u16", 0.1, 0}, {"door_fl", "more", 0, "u8", 1, 0}}
	w.must("POST", "/api/cars/1/fields", map[string]any{"fields": fields})
	v := w.car()["values"].(map[string]any)
	if f := v["fuel"].(map[string]any)["v"].(float64); f < 29.8 || f > 30 {
		t.Error("fuel:", f)
	}
	if d := v["door_fl"].(map[string]any); d["v"].(float64) != 1 || int64(d["t"].(float64)) != now+1 { // from the report before, and it says so
		t.Error("door:", d)
	}
	h := w.must("GET", "/api/cars/1/raw/history?block=live&at=0&type=u16&scale=0.1", nil)["changes"].([]any)
	if len(h) != 2 {
		t.Error("history:", h)
	}
	for _, f := range []field{{"fuel", "live", 39, "u16", 1, 0}, {"fuel", "pos", 0, "u8", 1, 0}, {"vin", "live", 0, "u8", 1, 0}, {"fuel", "live", -1, "u8", 1, 0}} {
		if code, _ := w.call("POST", "/api/cars/1/fields", map[string]any{"fields": []field{f}}); code != 400 {
			t.Error("taken:", f)
		}
	}
	if len(w.must("GET", "/api/cars/1/raw", nil)["fields"].([]any)) != 2 {
		t.Error("a refused change has changed something")
	}
	if code, _ := w.call("GET", "/api/cars/1/raw/history?block=live;DROP&at=0&type=u8", nil); code != 400 {
		t.Error("a block of that name:", code)
	}
}

func TestDestinations(t *testing.T) {
	w := start(t)
	token := w.pair()
	now := w.at.Unix()
	if w.report(token, now)["dest"] != nil {
		t.Error("there is none yet")
	}
	w.must("POST", "/api/cars/1/dest", map[string]any{"name": "Old", "lat": 1, "lon": 1})
	w.must("POST", "/api/cars/1/dest", map[string]any{"name": "Beach", "lat": 57000000, "lon": -11000000})
	d := w.report(token, now)["dest"].(map[string]any)
	if d["name"] != "Beach" || d["lon"].(float64) != -11000000 {
		t.Error(d)
	}
	if w.report(token, now, fmt.Sprintf(`{"b":"aa","n":1,"t":%d,"k":"dest","id":%v,"go":true}`, now, d["id"]))["dest"] != nil {
		t.Error("it comes again")
	}
	if told := w.car()["told"].(map[string]any); told["state"] != "started" {
		t.Error(told)
	}
}

func TestRunsAndTidying(t *testing.T) {
	w := start(t)
	token := w.pair()
	t0 := w.at.Unix()
	way, _ := drive(10, t0, 11900000)
	w.report(token, t0, `{"b":"aa","n":1,"t":`+fmt.Sprint(t0)+`,"k":"start","app":"0.1.0"}`)
	w.at = time.Unix(t0+4000, 0)
	w.report(token, t0+4000, append(way, fmt.Sprintf(`{"b":"aa","n":99,"t":%d,"k":"beat","view":3}`, t0+590+1800))...) // half an hour after it stopped
	r := w.must("GET", "/api/cars/1/runs", nil)["runs"].([]any)[0].(map[string]any)
	if after := r["last"].(float64) - r["parked"].(float64); after != 1800 || r["app"] != "0.1.0" {
		t.Error("after parking:", after, r)
	}
	if err := w.s.db.tidy(t0 + 400*86400); err != nil {
		t.Fatal(err)
	}
	w.must("POST", "/api/login", map[string]string{"password": "correct horse"}) // the session was as old
	if w.car()["pos"] == nil {
		t.Error("the last known position is gone")
	}
	w.must("DELETE", "/api/cars/1", nil)
	var n int
	w.s.db.QueryRow("SELECT (SELECT COUNT(*) FROM pos) + (SELECT COUNT(*) FROM runs) + (SELECT COUNT(*) FROM cars)").Scan(&n)
	if n != 0 {
		t.Error("left over:", n)
	}
	if code, _ := w.call("POST", "/api/car/report", `{"items":[]}`, "Authorization", token); code != 401 {
		t.Error("a removed car still reports")
	}
}

// the blocks are those of a real car, parked, before and after a door was opened
func TestKnown(t *testing.T) {
	hexed := func(x string) []byte { b, _ := hex.DecodeString(strings.ReplaceAll(x, " ", "")); return b }
	live := hexed("02000000 0fffffff ff000000 00000000 00000000 00000000 00000000 1d000000 00000000 32000000")
	v := known(map[string][]byte{"live": live, "more": hexed("0202020202 01010101 01 0600 00 00")})
	if len(v) != 11 || v["range"] != 50 {
		t.Fatal(v)
	}
	for k, x := range v {
		if k != "range" && x != 0 {
			t.Fatal(k, x)
		}
	}
	v = known(map[string][]byte{"more": hexed("0201020202 01010301 00 0600 00 00")})
	if v["door_fr"] != 1 || v["door_fl"] != 0 || v["window_rl"] != 1 || v["window_rr"] != 0 {
		t.Fatal(v)
	}
	if _, ok := v["sunroof"]; ok {
		t.Fatal("0 is not known")
	}
	if m := inMiles(live); m == nil || *m {
		t.Fatal("this car is set to km")
	}
	live[20], live[5] = 1, 230
	if m := inMiles(live); m == nil || !*m {
		t.Fatal("miles")
	}
	if v = known(map[string][]byte{"live": live}); math.Abs(v["range"]-80.4672) > 1e-9 || v["tyre_fl"] != 230 {
		t.Fatal(v)
	}
	if live[20] = 2; inMiles(live) != nil || len(known(map[string][]byte{"live": live, "more": {1}})) != 1 {
		t.Fatal("no unit, or a short block")
	}
}
