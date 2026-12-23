package ui

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestIndexSecurityHeaders(t *testing.T) {
	s, err := startUIServer()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	resp, err := http.Get(s.URL())
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body := new(strings.Builder)
	if _, err := io.Copy(body, resp.Body); err != nil {
		t.Fatal(err)
	}
	csp := resp.Header.Get("Content-Security-Policy")
	m := regexp.MustCompile(`script-src 'nonce-([0-9a-f]{32})'`).FindStringSubmatch(csp)
	if m == nil || !strings.Contains(csp, "default-src 'none'") || !strings.Contains(body.String(), `<script nonce="`+m[1]+`">`) {
		t.Fatalf("csp %q does not match the page", csp)
	}
	if m[1] == s.token {
		t.Fatal("nonce must not be the API token")
	}
	if strings.Contains(body.String(), "__TOKEN__") || strings.Contains(body.String(), "__NONCE__") {
		t.Fatal("placeholder left in page")
	}
	if resp.Header.Get("Referrer-Policy") != "no-referrer" || resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("headers: %v", resp.Header)
	}
}

func TestCaptureAllowed(t *testing.T) {
	for store, tc := range map[string]struct {
		href string
		want bool
	}{
		"gog":       {"https://embed.gog.com/on_login_success?origin=client&code=x", true},
		"epic":      {"https://evil.example/?https://www.epicgames.com/id/api/redirect", false},
		"battlenet": {"https://account.battle.net/login/en/", false},
	} {
		if got := captureAllowed(signIns[store], tc.href); got != tc.want {
			t.Errorf("%s %s: got %v", store, tc.href, got)
		}
	}
}

func TestCleanProfiles(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", os.Getenv("APPDATA"))
	p, err := newSignInProfile()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(p)
	os.MkdirAll(filepath.Join(p, "EBWebView"), 0o700)
	os.MkdirAll(filepath.Join(dir, legacyProfile, "EBWebView"), 0o700)
	os.MkdirAll(filepath.Join(dir, windowProfile), 0o700)
	os.WriteFile(filepath.Join(dir, "backlog.json"), []byte("[]"), 0o600)
	CleanProfiles()
	left, _ := os.ReadDir(dir)
	if len(left) != 2 || left[0].Name() != "backlog.json" || left[1].Name() != windowProfile {
		t.Fatalf("left: %v", left)
	}
}
