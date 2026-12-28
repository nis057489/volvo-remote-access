// Volvo Remote Access - the server: takes what the car app reports, keeps it, and shows it to the owner's phone.
//
// One program, one SQLite file, no other service. The car speaks to /api/car/, the phone to the rest.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

//go:embed web
var webFiles embed.FS

var version = "0.1.0-beta"

type server struct {
	db       *store
	password string
	tiles    string // the address of the map's pictures
	credit   string
	now      func() time.Time
	logins   limiter
	pairing  pairing
}

func env(key, dflt string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return dflt
}

func (s *server) handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("POST /api/car/pair", s.carPair)
	m.HandleFunc("POST /api/car/report", s.carReport)
	m.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) { reply(w, 200, map[string]any{"ok": true}) })
	m.HandleFunc("POST /api/login", s.login)
	m.HandleFunc("POST /api/logout", s.owner(s.logout))
	m.HandleFunc("GET /api/cars", s.owner(s.cars))
	m.HandleFunc("POST /api/pair", s.owner(s.pairBegin))
	m.HandleFunc("GET /api/pair", s.owner(s.pairState))
	m.HandleFunc("POST /api/cars/{id}/name", s.owner(s.rename))
	m.HandleFunc("DELETE /api/cars/{id}", s.owner(s.remove))
	m.HandleFunc("GET /api/cars/{id}/trips", s.owner(s.trips))
	m.HandleFunc("GET /api/cars/{id}/track", s.owner(s.track))
	m.HandleFunc("GET /api/cars/{id}/runs", s.owner(s.runs))
	m.HandleFunc("GET /api/cars/{id}/raw", s.owner(s.raw))
	m.HandleFunc("GET /api/cars/{id}/raw/history", s.owner(s.rawHistory))
	m.HandleFunc("POST /api/cars/{id}/fields", s.owner(s.setFields))
	m.HandleFunc("POST /api/cars/{id}/dest", s.owner(s.destNew))
	m.HandleFunc("DELETE /api/cars/{id}/dest", s.owner(s.destCancel))
	web, _ := fs.Sub(webFiles, "web")
	files := http.FileServerFS(web)
	m.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	})
	csp := "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'; img-src 'self' data:"
	if u, err := url.Parse(s.tiles); err == nil && u.Host != "" {
		csp += " " + u.Scheme + "://" + u.Host
	}
	h := http.NewCrossOriginProtection().Handler(m) // another website open on the phone cannot act here
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", csp)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin") // the map's server wants to know the site, not the page
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		h.ServeHTTP(w, r)
	})
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, why string) {
	reply(w, status, map[string]any{"ok": false, "error": why})
}

// broken tells the log what went wrong, and the other side only that something did
func broken(w http.ResponseWriter, err error) {
	log.Print("error: ", err)
	fail(w, 500, "The server has a problem. Its log says more.")
}

func main() {
	addr := env("LISTEN", ":8090")
	if len(os.Args) > 1 && os.Args[1] == "health" { // for Docker: the image has no other program that could ask
		host, port, _ := net.SplitHostPort(addr)
		if host == "" || host == "0.0.0.0" || host == "::" {
			host = "127.0.0.1"
		}
		c := http.Client{Timeout: 4 * time.Second}
		r, err := c.Get("http://" + net.JoinHostPort(host, port) + "/api/health")
		if err != nil || r.StatusCode != 200 {
			os.Exit(1)
		}
		return
	}
	password := os.Getenv("PASSWORD")
	if len(password) < 8 {
		log.Fatal("Set PASSWORD to a password of at least 8 characters: whoever has it sees where the car is.")
	}
	days, err := strconv.Atoi(env("KEEP_DAYS", "365"))
	if err != nil || days < 1 {
		log.Fatal("KEEP_DAYS has to be a number of days.")
	}
	dir := env("DATA", "/data")
	db, err := openStore(filepath.Join(dir, "remote.db"))
	if err != nil {
		log.Fatalf("the database in %s cannot be opened: %v", dir, err)
	}
	s := &server{db: db, password: password, now: time.Now,
		tiles: env("MAP_TILES", "https://tile.openstreetmap.org/{z}/{x}/{y}.png"), credit: env("MAP_CREDIT", "© OpenStreetMap contributors")}
	h := &http.Server{Addr: addr, Handler: s.handler(), ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 16 << 10}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		for {
			if err := db.tidy(time.Now().AddDate(0, 0, -days).Unix()); err != nil {
				log.Print("tidying up: ", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(24 * time.Hour):
			}
		}
	}()
	go func() {
		<-ctx.Done()
		end, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		h.Shutdown(end)
	}()
	log.Printf("Volvo Remote Access %s listens on %s", version, addr)
	if err := h.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	db.Close()
}
