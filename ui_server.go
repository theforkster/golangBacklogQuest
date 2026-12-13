package main

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

//go:embed ui/index.html
var indexHTML string

// uiIdleTimeout: the server shuts itself down when the page stops pinging.
const uiIdleTimeout = 20 * time.Second

type uiServer struct {
	token string
	addr  string
	srv   *http.Server

	mu       sync.Mutex
	steamID  string
	lastPing time.Time
	done     chan struct{}
}

var (
	uiMu      sync.Mutex
	uiCurrent *uiServer
)

func randomToken() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// startUIServer starts (or reuses) the loopback server that backs the backlog
// window and returns its URL. It exists only while a window is open.
func startUIServer() (*uiServer, error) {
	uiMu.Lock()
	defer uiMu.Unlock()
	if uiCurrent != nil {
		select {
		case <-uiCurrent.done:
		default:
			uiCurrent.touch()
			return uiCurrent, nil
		}
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	s := &uiServer{token: randomToken(), addr: ln.Addr().String(), done: make(chan struct{})}
	s.lastPing = time.Now()
	s.srv = &http.Server{Handler: s.routes(), ReadHeaderTimeout: 5 * time.Second}
	go s.srv.Serve(ln)
	go s.watchIdle()
	uiCurrent = s
	return s, nil
}

func (s *uiServer) URL() string { return "http://" + s.addr + "/?t=" + s.token }

func (s *uiServer) touch() {
	s.mu.Lock()
	s.lastPing = time.Now()
	s.mu.Unlock()
}

func (s *uiServer) watchIdle() {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-t.C:
			s.mu.Lock()
			idle := time.Since(s.lastPing) > uiIdleTimeout
			s.mu.Unlock()
			if idle {
				s.Close()
				return
			}
		}
	}
}

// Close stops the server; safe to call more than once.
func (s *uiServer) Close() {
	s.mu.Lock()
	select {
	case <-s.done:
		s.mu.Unlock()
		return
	default:
		close(s.done)
	}
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	s.srv.Shutdown(ctx)
}

func (s *uiServer) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.HandleFunc("GET /api/owned", s.api(s.handleOwned))
	mux.HandleFunc("GET /api/backlog", s.api(s.handleBacklog))
	mux.HandleFunc("POST /api/backlog/add", s.api(s.handleAdd))
	mux.HandleFunc("POST /api/backlog/remove", s.api(s.handleRemove))
	mux.HandleFunc("POST /api/launch", s.api(s.handleLaunch))
	mux.HandleFunc("POST /api/account", s.api(s.handleAccount))
	mux.HandleFunc("POST /api/ping", s.api(func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, map[string]bool{"ok": true}) }))
	return mux
}

// hostOK blocks DNS-rebinding: the Host header must be our loopback address.
func (s *uiServer) hostOK(r *http.Request) bool { return r.Host == s.addr }

func (s *uiServer) handleIndex(w http.ResponseWriter, r *http.Request) {
	if !s.hostOK(r) || r.URL.Query().Get("t") != s.token {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	s.touch()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write([]byte(strings.Replace(indexHTML, "__TOKEN__", s.token, 1)))
}

type apiFunc func(w http.ResponseWriter, r *http.Request)

// api enforces host + token checks (token in a custom header, which also
// stops cross-site form posts) and records activity for idle shutdown.
func (s *uiServer) api(f apiFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.hostOK(r) || r.Header.Get("X-Token") != s.token {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		s.touch()
		r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
		f(w, r)
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func (s *uiServer) currentSteamID() (string, error) {
	s.mu.Lock()
	id := s.steamID
	s.mu.Unlock()
	if id != "" {
		return id, nil
	}
	id, err := detectSteamID()
	if err != nil {
		return "", errors.New("could not detect your Steam account; enter your profile name or SteamID64")
	}
	s.mu.Lock()
	s.steamID = id
	s.mu.Unlock()
	return id, nil
}

func (s *uiServer) handleOwned(w http.ResponseWriter, r *http.Request) {
	id, err := s.currentSteamID()
	if err != nil {
		writeJSON(w, 200, map[string]any{"error": err.Error(), "needAccount": true})
		return
	}
	games, err := fetchOwnedGames(steamAPIKey(), id)
	if err != nil {
		writeJSON(w, 200, map[string]any{"error": err.Error(), "steamid": id})
		return
	}
	writeJSON(w, 200, map[string]any{"steamid": id, "games": games})
}

func (s *uiServer) handleBacklog(w http.ResponseWriter, r *http.Request) {
	list, err := loadBacklog()
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, list)
}

func decodeEntry(r *http.Request) (BacklogEntry, error) {
	var e BacklogEntry
	if err := json.NewDecoder(r.Body).Decode(&e); err != nil {
		return e, errors.New("bad request")
	}
	if e.Store != "steam" || !digitsRe.MatchString(e.ID) {
		return e, errors.New("invalid game")
	}
	return e, nil
}

func (s *uiServer) handleAdd(w http.ResponseWriter, r *http.Request) {
	e, err := decodeEntry(r)
	if err == nil && strings.TrimSpace(e.Name) == "" {
		err = errors.New("missing name")
	}
	if err == nil {
		err = addToBacklog(e)
	}
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	s.handleBacklog(w, r)
}

func (s *uiServer) handleRemove(w http.ResponseWriter, r *http.Request) {
	e, err := decodeEntry(r)
	if err == nil {
		err = removeFromBacklog(e.Store, e.ID)
	}
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	s.handleBacklog(w, r)
}

func (s *uiServer) handleLaunch(w http.ResponseWriter, r *http.Request) {
	e, err := decodeEntry(r)
	if err == nil {
		err = launchBacklogEntry(e)
	}
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *uiServer) handleAccount(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeErr(w, 400, errors.New("enter a profile name or SteamID64"))
		return
	}
	id, err := resolveVanity(steamAPIKey(), req.Name)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	s.mu.Lock()
	s.steamID = id
	s.mu.Unlock()
	writeJSON(w, 200, map[string]string{"steamid": id})
}
