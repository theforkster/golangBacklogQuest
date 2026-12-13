package ui

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/backlog"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/custom"
)

func TestUIServerAuth(t *testing.T) {
	defer backlog.SetPath(filepath.Join(t.TempDir(), "backlog.json"))()
	s, err := startUIServer()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	get := func(path, token, host string) int {
		req, _ := http.NewRequest("GET", "http://"+s.addr+path, nil)
		if token != "" {
			req.Header.Set("X-Token", token)
		}
		if host != "" {
			req.Host = host
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if c := get("/api/backlog", "", ""); c != 403 {
		t.Fatalf("no token: %d", c)
	}
	if c := get("/api/backlog", s.token, "evil.example"); c != 403 {
		t.Fatalf("bad host: %d", c)
	}
	if c := get("/api/backlog", s.token, ""); c != 200 {
		t.Fatalf("ok: %d", c)
	}
	if c := get("/?t=wrong", "", ""); c != 403 {
		t.Fatalf("index bad token: %d", c)
	}
	resp, _ := http.Get(s.URL())
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("index: %d", resp.StatusCode)
	}
}

func TestAuthEndpointsRejectUnknownStore(t *testing.T) {
	defer backlog.SetPath(filepath.Join(t.TempDir(), "backlog.json"))()
	s, err := startUIServer()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	do := func(method, path, body string) int {
		req, _ := http.NewRequest(method, "http://"+s.addr+path, strings.NewReader(body))
		req.Header.Set("X-Token", s.token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if c := do("POST", "/api/auth/start", `{"store":"origin"}`); c != 400 {
		t.Fatalf("start unknown store: %d", c)
	}
	if c := do("GET", "/api/auth/status?store=steam", ""); c != 400 { // steam needs no sign-in
		t.Fatalf("status steam: %d", c)
	}
	if c := do("GET", "/api/owned?store=origin", ""); c != 400 {
		t.Fatalf("owned unknown store: %d", c)
	}
	if c := do("POST", "/api/backlog/add", `{"store":"epic","id":"a;b","name":"x"}`); c != 400 {
		t.Fatalf("add bad epic id: %d", c)
	}
	if c := do("POST", "/api/backlog/add", `{"store":"epic","id":"ns:item:App","name":"x"}`); c != 200 {
		t.Fatalf("add good epic id: %d", c)
	}
}

func TestCustomGamesAPI(t *testing.T) {
	dir := t.TempDir()
	defer backlog.SetPath(filepath.Join(dir, "backlog.json"))()
	defer custom.SetPath(filepath.Join(dir, "custom.json"))()
	exe := filepath.Join(dir, "old.exe")
	os.WriteFile(exe, []byte("x"), 0o644)
	s, err := startUIServer()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	call := func(method, path, body string) (int, string) {
		req, _ := http.NewRequest(method, "http://"+s.addr+path, strings.NewReader(body))
		req.Header.Set("X-Token", s.token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	if c, _ := call("POST", "/api/custom/add", `{"name":"Old","path":"relative.exe"}`); c != 400 {
		t.Fatalf("relative path: %d", c)
	}
	c, b := call("POST", "/api/custom/add", `{"name":"Old","path":`+strconv.Quote(exe)+`}`)
	if c != 200 {
		t.Fatalf("add: %d %s", c, b)
	}
	var added struct{ ID string }
	json.Unmarshal([]byte(b), &added)
	if _, b := call("GET", "/api/owned?store=custom", ""); !strings.Contains(b, `"installed":true`) || !strings.Contains(b, added.ID) || strings.Contains(b, "steamid") {
		t.Fatalf("owned: %s", b)
	}
	if c, _ := call("POST", "/api/backlog/add", `{"store":"custom","id":"`+added.ID+`","name":"Old"}`); c != 200 {
		t.Fatalf("backlog add: %d", c)
	}
	if c, _ := call("POST", "/api/custom/remove", `{"id":"../x"}`); c != 400 {
		t.Fatalf("remove bad id: %d", c)
	}
	if c, _ := call("POST", "/api/custom/remove", `{"id":"`+added.ID+`"}`); c != 200 {
		t.Fatalf("remove: %d", c)
	}
	if l, _ := backlog.Load(); len(l) != 0 {
		t.Fatalf("removed game still in backlog: %v", l)
	}
}
