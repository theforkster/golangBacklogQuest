package ui

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/backlog"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/battlenet"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/config"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/custom"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/epic"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/games"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/gog"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/locations"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/platform"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/steam"
)

//go:embed web/index.html
var indexHTML string

// uiIdleTimeout: the server shuts itself down when the page stops pinging.
const uiIdleTimeout = 20 * time.Second

type uiServer struct {
	token string
	addr  string
	srv   *http.Server

	mu       sync.Mutex
	steamID  string
	owned    map[string]ownedCache
	ach      map[string]steam.Achievements
	achAt    time.Time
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
	mux.HandleFunc("POST /api/backlog/addmany", s.api(s.handleAddMany))
	mux.HandleFunc("POST /api/backlog/clear", s.api(s.handleClear))
	mux.HandleFunc("POST /api/backlog/remove", s.api(s.handleRemove))
	mux.HandleFunc("GET /api/steam/status", s.api(s.handleSteamStatus))
	mux.HandleFunc("POST /api/steam/key", s.api(s.handleSteamKey))
	mux.HandleFunc("POST /api/steam/forgetkey", s.api(s.handleSteamForgetKey))
	mux.HandleFunc("POST /api/steam/account", s.api(s.handleSteamAccount))
	mux.HandleFunc("POST /api/steam/getkey", s.api(func(w http.ResponseWriter, r *http.Request) {
		platform.OpenURL("https://steamcommunity.com/dev/apikey")
		writeJSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("GET /api/profile", s.api(s.handleProfile))
	mux.HandleFunc("POST /api/launch", s.api(s.handleLaunch))
	mux.HandleFunc("POST /api/account", s.api(s.handleAccount))
	mux.HandleFunc("POST /api/scan", s.api(s.handleScan))
	mux.HandleFunc("POST /api/scan/addfolder", s.api(s.handleScanAddFolder))
	mux.HandleFunc("POST /api/scan/clearfolders", s.api(s.handleScanClear))
	mux.HandleFunc("GET /api/scan/folders", s.api(s.handleScanFolders))
	mux.HandleFunc("GET /api/prefs", s.api(s.handleGetPrefs))
	mux.HandleFunc("POST /api/prefs", s.api(s.handleSetPrefs))
	mux.HandleFunc("GET /api/achievements", s.api(s.handleAchievements))
	mux.HandleFunc("POST /api/custom/pick", s.api(s.handlePick))
	mux.HandleFunc("POST /api/custom/add", s.api(s.handleCustomAdd))
	mux.HandleFunc("POST /api/custom/remove", s.api(s.handleCustomRemove))
	mux.HandleFunc("POST /api/auth/start", s.api(s.handleAuthStart))
	mux.HandleFunc("GET /api/auth/status", s.api(s.handleAuthStatus))
	mux.HandleFunc("POST /api/auth/logout", s.api(s.handleAuthLogout))
	mux.HandleFunc("POST /api/ping", s.api(func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, map[string]bool{"ok": true}) }))
	return mux
}

// hostOK blocks DNS-rebinding: the Host header must be our loopback address.
func (s *uiServer) hostOK(r *http.Request) bool { return r.Host == s.addr }

// tokenOK compares in constant time.
func (s *uiServer) tokenOK(t string) bool {
	return subtle.ConstantTimeCompare([]byte(t), []byte(s.token)) == 1
}

func (s *uiServer) handleIndex(w http.ResponseWriter, r *http.Request) {
	if !s.hostOK(r) || !s.tokenOK(r.URL.Query().Get("t")) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	s.touch()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	// The page may only run its own script and only talk to this server, so
	// nothing injected through a game or account name could send data out.
	// The address holds the token, so it is never sent as a referrer.
	nonce := randomToken()
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'nonce-"+nonce+"'; style-src 'unsafe-inline'; "+
		"connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write([]byte(strings.NewReplacer("__TOKEN__", s.token, "__NONCE__", nonce).Replace(indexHTML)))
}

type apiFunc func(w http.ResponseWriter, r *http.Request)

// api enforces host + token checks (token in a custom header, which also
// stops cross-site form posts) and records activity for idle shutdown.
func (s *uiServer) api(f apiFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.hostOK(r) || !s.tokenOK(r.Header.Get("X-Token")) {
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
	id, err := steam.DetectSteamID()
	if err != nil {
		return "", errors.New("could not detect your Steam account; enter your profile name or SteamID64")
	}
	s.mu.Lock()
	s.steamID = id
	s.mu.Unlock()
	return id, nil
}

func (s *uiServer) handleOwned(w http.ResponseWriter, r *http.Request) {
	store := r.URL.Query().Get("store")
	if store == "" || store == "steam" {
		s.ownedSteam(w)
		return
	}
	if store == "custom" {
		list, err := custom.Owned()
		if err != nil {
			writeJSON(w, 200, map[string]any{"error": err.Error()})
			return
		}
		syncScore("custom", list)
		writeJSON(w, 200, map[string]any{"games": list})
		return
	}
	sa, ok := signIns[store]
	if !ok {
		writeErr(w, 400, errors.New("unknown store"))
		return
	}
	fallback := func(reason string) {
		if local := localGames(store); len(local) > 0 {
			writeJSON(w, 200, map[string]any{"games": local, "needAuth": true,
				"warning": "Showing installed games only (" + reason + ")."})
			return
		}
		writeJSON(w, 200, map[string]any{"error": reason, "needAuth": true})
	}
	if !sa.connected() {
		fallback("not connected: sign in to see your whole library")
		return
	}
	list, err := s.cachedOwned(store, sa.owned)
	if err != nil {
		fallback(err.Error())
		return
	}
	syncScore(store, list)
	markInstalled(store, list)
	writeJSON(w, 200, map[string]any{"games": list})
}

const ownedCacheTTL = 5 * time.Minute

// cachedOwned keeps a library in memory for a few minutes while the window is
// open (Epic's takes a while to fetch). It dies with the server; nothing is
// written to disk. A copy is returned so callers can annotate it.
func (s *uiServer) cachedOwned(store string, fetch func() ([]games.OwnedGame, error)) ([]games.OwnedGame, error) {
	s.mu.Lock()
	c, ok := s.owned[store]
	s.mu.Unlock()
	if ok && time.Since(c.at) < ownedCacheTTL {
		return append([]games.OwnedGame(nil), c.list...), nil
	}
	list, err := fetch()
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	if s.owned == nil {
		s.owned = map[string]ownedCache{}
	}
	s.owned[store] = ownedCache{at: time.Now(), list: list}
	s.mu.Unlock()
	return append([]games.OwnedGame(nil), list...), nil
}

type ownedCache struct {
	at   time.Time
	list []games.OwnedGame
}

// localGames lists a store's installed games from this PC's own files. It is
// the fallback when the account side can't be used (no key, not signed in,
// private profile, offline).
func localGames(store string) []games.OwnedGame {
	p, ok := installedProviders[store]
	if !ok {
		return nil
	}
	inst, _ := p.Installed()
	out := make([]games.OwnedGame, 0, len(inst))
	for _, g := range inst {
		out = append(out, games.OwnedGame{ID: g.ID, Name: g.Name, Installed: true})
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

func (s *uiServer) ownedSteam(w http.ResponseWriter) {
	fallback := func(reason string, needAccount, needKey bool) {
		res := map[string]any{"needAccount": needAccount, "needKey": needKey}
		if local := localGames("steam"); len(local) > 0 {
			res["games"], res["warning"] = local, "Showing installed games only: "+reason
		} else {
			res["error"] = reason
		}
		writeJSON(w, 200, res)
	}
	id, err := s.currentSteamID()
	if err != nil {
		fallback(err.Error(), true, false)
		return
	}
	list, err := s.cachedOwned("steam", func() ([]games.OwnedGame, error) { return steam.FetchOwnedGames(config.SteamAPIKey(), id) })
	switch {
	case errors.Is(err, steam.ErrNoKey):
		s.steamLocal(w, id, fallback, "no Steam API key", true)
		return
	case errors.Is(err, steam.ErrKeyRejected):
		s.steamLocal(w, id, fallback, "Steam rejected the API key", true)
		return
	case errors.Is(err, steam.ErrNoGames):
		who := personaFor(id)
		if who == "" {
			who = "this account"
		}
		s.steamLocal(w, id, fallback, "Steam returned no games for "+who+" (set Profile > Edit Profile > Privacy Settings > Game details to Public)", false)
		return
	case err != nil:
		fallback(err.Error(), false, false)
		return
	}
	syncScore("steam", list)
	markInstalled("steam", list)
	writeJSON(w, 200, map[string]any{"games": addShared(list)})
}

// localLibrary builds the no-key Steam library; replaced in tests.
var localLibrary = steam.LocalLibrary

// steamLocal serves the library built from this PC's own Steam files when the
// Web API can't be used. It lists every game played on this account plus
// installed games, with play time, last played and achievements. Games that
// are owned but never played or installed need an API key.
func (s *uiServer) steamLocal(w http.ResponseWriter, id string, fallback func(string, bool, bool), why string, needKey bool) {
	list, pending, err := localLibrary(id)
	if err != nil || len(list) == 0 {
		fallback(why+".", false, needKey)
		return
	}
	syncScore("steam", list)
	markInstalled("steam", list)
	msg := "Showing games you've played or installed, read from this PC's Steam files (" + why + "). Games you own but never played or installed are listed once the account side works."
	if needKey {
		msg = "Showing games you've played or installed, read from this PC's Steam files (" + why + "). Add an API key below to also list games you own but have never played or installed."
	}
	if pending > 0 {
		msg += " Looking up " + strconv.Itoa(pending) + " game names; switch tabs to refresh."
	}
	writeJSON(w, 200, map[string]any{"games": list, "warning": msg, "needKey": needKey})
}

// addShared appends games installed on this PC that the account doesn't own
// (Steam Family Sharing, or another account's installs), so they stay playable.
func addShared(list []games.OwnedGame) []games.OwnedGame {
	owned := make(map[string]bool, len(list))
	for _, g := range list {
		owned[g.ID] = true
	}
	for _, g := range localGames("steam") {
		if !owned[g.ID] {
			g.Shared = true
			list = append(list, g)
		}
	}
	return list
}

func storeFromBody(r *http.Request) (string, error) {
	var req struct {
		Store string `json:"store"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return "", errors.New("bad request")
	}
	if _, ok := signIns[req.Store]; !ok {
		return "", errors.New("unknown store")
	}
	return req.Store, nil
}

func (s *uiServer) handleAuthStart(w http.ResponseWriter, r *http.Request) {
	store, err := storeFromBody(r)
	if err == nil {
		err = logins.start(store)
	}
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *uiServer) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	store := r.URL.Query().Get("store")
	sa, ok := signIns[store]
	if !ok {
		writeErr(w, 400, errors.New("unknown store"))
		return
	}
	pending, msg := logins.status(store)
	writeJSON(w, 200, map[string]any{"connected": sa.connected(), "pending": pending, "error": msg})
}

func (s *uiServer) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	store, err := storeFromBody(r)
	if err == nil {
		err = signIns[store].logout()
		s.mu.Lock()
		delete(s.owned, store)
		s.mu.Unlock()
	}
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *uiServer) handleBacklog(w http.ResponseWriter, r *http.Request) {
	list, err := backlog.Load()
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, list)
}

func decodeEntry(r *http.Request) (backlog.Entry, error) {
	var e backlog.Entry
	if err := json.NewDecoder(r.Body).Decode(&e); err != nil {
		return e, errors.New("bad request")
	}
	if !backlog.ValidEntry(e) {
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
		s.baselineAdded([]backlog.Entry{e})
		err = backlog.Add(e)
	}
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	s.handleBacklog(w, r)
}

const maxAddMany = 10000

// handleAddMany adds a batch of games (Add all / Add by rules). Every entry
// is validated like a single add; one bad entry rejects the whole request.
func (s *uiServer) handleAddMany(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	var req struct {
		Entries []backlog.Entry `json:"entries"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, errors.New("bad request"))
		return
	}
	if len(req.Entries) > maxAddMany {
		writeErr(w, 400, errors.New("too many games at once"))
		return
	}
	for _, e := range req.Entries {
		if !backlog.ValidEntry(e) || strings.TrimSpace(e.Name) == "" {
			writeErr(w, 400, errors.New("invalid game in list"))
			return
		}
	}
	s.baselineAdded(req.Entries)
	if err := backlog.AddMany(req.Entries); err != nil {
		writeErr(w, 500, err)
		return
	}
	s.handleBacklog(w, r)
}

func (s *uiServer) handleClear(w http.ResponseWriter, r *http.Request) {
	s.syncCached()
	if err := backlog.Clear(); err != nil {
		writeErr(w, 500, err)
		return
	}
	s.handleBacklog(w, r)
}

func (s *uiServer) handleRemove(w http.ResponseWriter, r *http.Request) {
	e, err := decodeEntry(r)
	if err == nil {
		s.syncCached()
		err = backlog.Remove(e.Store, e.ID)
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
		err = backlog.Launch(e)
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
	id, err := steam.ResolveVanity(config.SteamAPIKey(), req.Name)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	s.mu.Lock()
	s.steamID = id
	s.mu.Unlock()
	s.forget("steam")
	writeJSON(w, 200, map[string]string{"steamid": id})
}

var installedProviders = map[string]games.Provider{
	"steam":     steam.Provider{},
	"gog":       gog.Provider{},
	"battlenet": battlenet.Provider{},
	"epic":      epic.Provider{},
	"custom":    custom.Provider{},
}

// markInstalled flags which owned games are installed on this PC, using the
// same local scans as "Launch random game".
func markInstalled(store string, list []games.OwnedGame) {
	p, ok := installedProviders[store]
	if !ok {
		return
	}
	installed, _ := p.Installed()
	ids := make(map[string]bool, len(installed))
	for _, g := range installed {
		ids[g.ID] = true
	}
	for i := range list {
		list[i].Installed = ids[list[i].ID]
	}
}

// handleAchievements returns Steam achievement progress, fetched separately
// from the library because it costs one API call per game. Only games with
// play time are asked about, and results are cached with the library.
func (s *uiServer) handleAchievements(w http.ResponseWriter, r *http.Request) {
	id, err := s.currentSteamID()
	if err != nil {
		writeJSON(w, 200, map[string]any{})
		return
	}
	s.mu.Lock()
	c, ok := s.ach, false
	if c != nil && time.Since(s.achAt) < ownedCacheTTL {
		ok = true
	}
	s.mu.Unlock()
	if ok {
		writeJSON(w, 200, c)
		return
	}
	key := config.SteamAPIKey()
	list, err := s.cachedOwned("steam", func() ([]games.OwnedGame, error) { return steam.FetchOwnedGames(key, id) })
	if err != nil {
		writeJSON(w, 200, map[string]any{})
		return
	}
	var ids []string
	for _, g := range list {
		if g.PlaytimeMinutes > 0 {
			ids = append(ids, g.ID)
		}
	}
	res := steam.FetchAchievements(key, id, ids)
	s.mu.Lock()
	s.ach, s.achAt = res, time.Now()
	s.mu.Unlock()
	writeJSON(w, 200, res)
}

func (s *uiServer) handlePick(w http.ResponseWriter, r *http.Request) {
	p, err := platform.PickFile("Choose a game to add")
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]string{"path": p})
}

func (s *uiServer) handleCustomAdd(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string `json:"name"`
		Path     string `json:"path"`
		Platform string `json:"platform"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, errors.New("bad request"))
		return
	}
	g, err := custom.Add(req.Name, req.Path, req.Platform)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]string{"id": g.ID})
}

func (s *uiServer) handleCustomRemove(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || !custom.ValidID(req.ID) {
		writeErr(w, 400, errors.New("invalid game"))
		return
	}
	if err := custom.Remove(req.ID); err != nil {
		writeErr(w, 500, err)
		return
	}
	backlog.Remove("custom", req.ID) // drop it from the backlog too
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// scanners are the stores that scan this PC for installed games.
var scanners = map[string]func() []string{
	"steam":     steam.Scan,
	"gog":       gog.Scan,
	"epic":      epic.Scan,
	"battlenet": battlenet.Scan,
}

func scanStore(r *http.Request, fromQuery bool) (string, error) {
	var store string
	if fromQuery {
		store = r.URL.Query().Get("store")
	} else {
		var req struct {
			Store string `json:"store"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			return "", errors.New("bad request")
		}
		store = req.Store
	}
	if _, ok := scanners[store]; !ok {
		return "", errors.New("unknown store")
	}
	return store, nil
}

// forget drops cached library data so the next load re-reads everything.
func (s *uiServer) forget(store string) {
	s.mu.Lock()
	delete(s.owned, store)
	if store == "steam" {
		s.ach = nil
	}
	s.mu.Unlock()
}

func (s *uiServer) writeScan(w http.ResponseWriter, store string, extra map[string]any) {
	s.forget(store)
	res := map[string]any{"lines": scanners[store](), "folders": locations.List(store)}
	for k, v := range extra {
		res[k] = v
	}
	writeJSON(w, 200, res)
}

func (s *uiServer) handleScan(w http.ResponseWriter, r *http.Request) {
	store, err := scanStore(r, false)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	s.writeScan(w, store, nil)
}

func (s *uiServer) handleScanAddFolder(w http.ResponseWriter, r *http.Request) {
	store, err := scanStore(r, false)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	dir, err := platform.PickFolder("Choose the folder your " + store + " games are in")
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	if dir == "" {
		writeJSON(w, 200, map[string]any{"cancelled": true, "folders": locations.List(store)})
		return
	}
	if err := locations.Add(store, dir); err != nil {
		writeErr(w, 400, err)
		return
	}
	s.writeScan(w, store, nil)
}

func (s *uiServer) handleScanClear(w http.ResponseWriter, r *http.Request) {
	store, err := scanStore(r, false)
	if err == nil {
		err = locations.Clear(store)
	}
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	s.writeScan(w, store, nil)
}

func (s *uiServer) handleScanFolders(w http.ResponseWriter, r *http.Request) {
	store, err := scanStore(r, true)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]any{"folders": locations.List(store)})
}
