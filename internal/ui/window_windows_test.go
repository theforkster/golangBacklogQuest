package ui

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/platform"
)

// These open real windows for a few seconds, so they only run when asked:
// RGL_WINDOW_TEST=1 go test ./internal/ui -run TestWindow
func windowTest(t *testing.T) {
	if os.Getenv("RGL_WINDOW_TEST") == "" {
		t.Skip("set RGL_WINDOW_TEST=1 to open real windows")
	}
	if err := platform.HardenDLLSearch(); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp("", "rgl-window-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("APPDATA", dir)
	t.Cleanup(func() { removeProfile(dir) })
}

// hostile looks for the capture function and tries to submit its own code.
const hostile = `<script>
var found=Object.getOwnPropertyNames(window).filter(function(k){return /^c[0-9a-f]{32}$/.test(k)||k==='__capture'});
found.forEach(function(k){try{window[k](GOAL+'?code=EVIL','')}catch(e){}});
window.chrome.webview.postMessage(JSON.stringify({id:1,method:'__capture',params:[GOAL+'?code=EVIL','']}));
fetch('/report?who='+WHO+'&found='+found.length);
</script>`

func TestWindowSignIn(t *testing.T) {
	windowTest(t)
	var mu sync.Mutex
	reports := map[string]string{}
	mux := http.NewServeMux()
	page := func(who, goal string) string {
		return strings.NewReplacer("GOAL", "'"+goal+"'", "WHO", "'"+who+"'").Replace(hostile)
	}
	var goal string
	mux.HandleFunc("/start", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "session", Value: "secret", MaxAge: 3600})
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, page("top", goal), `<iframe src="/frame"></iframe><script>setTimeout(function(){location='/done?code=GOOD'},2500)</script>`)
	})
	mux.HandleFunc("/frame", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, page("frame", goal))
	})
	mux.HandleFunc("/report", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		reports[r.FormValue("who")] = r.FormValue("found")
		mu.Unlock()
	})
	mux.HandleFunc("/done", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "ok") })
	ts := httptest.NewServer(mux)
	defer ts.Close()
	goal = ts.URL + "/done"

	var code string
	res := make(chan error, 1)
	go func() {
		res <- runLogin("test", signIn{loginURL: ts.URL + "/start", capturePrefix: goal,
			extract: func(href, _ string) (string, error) {
				_, c, ok := strings.Cut(href, "code=")
				if !ok {
					return "", errors.New("no code")
				}
				return c, nil
			},
			login: func(c string) error { code = c; return nil }})
	}()
	select {
	case err := <-res:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("sign-in did not finish")
	}
	if code != "GOOD" {
		t.Fatalf("captured %q", code)
	}
	mu.Lock()
	if reports["top"] != "0" || reports["frame"] != "0" {
		t.Errorf("pages could see the capture function: %v", reports)
	}
	mu.Unlock()
	dir, _ := dataDir()
	for start := time.Now(); ; time.Sleep(200 * time.Millisecond) {
		left, _ := filepath.Glob(filepath.Join(dir, signInPrefix+"*"))
		if len(left) == 0 {
			t.Logf("sign-in profile deleted after %v", time.Since(start).Round(100*time.Millisecond))
			break
		}
		if time.Since(start) > 16*time.Second {
			t.Fatalf("sign-in profile still on disk: %v", left)
		}
	}
}

// The page's last step starts its ping timer, so a ping means the script ran
// and reached the server under the page's Content-Security-Policy.
func TestWindowBacklogPageRuns(t *testing.T) {
	windowTest(t)
	if err := OpenTab("custom"); err != nil {
		t.Fatal(err)
	}
	uiMu.Lock()
	s := uiCurrent
	uiMu.Unlock()
	time.Sleep(4 * time.Second)
	s.mu.Lock()
	loaded := s.lastPing
	s.mu.Unlock()
	time.Sleep(4 * time.Second)
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.lastPing.After(loaded) {
		t.Fatal("the page never pinged: its script did not run")
	}
}
