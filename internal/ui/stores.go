package ui

import (
	"errors"
	"sync"

	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/battlenet"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/epic"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/games"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/gog"
)

// signIn describes a store that needs an account sign-in inside the app.
type signIn struct {
	loginURL      string
	capturePrefix string   // page the sign-in flow ends on
	captureExcl   string   // pages under the prefix that are not the end (e.g. the login page itself)
	fetchPaths    []string // fetched from inside the signed-in page; the bodies are what gets captured
	extract       func(href, body string) (code string, err error)
	login         func(code string) error
	connected     func() bool
	logout        func() error
	owned         func() ([]games.OwnedGame, error)
}

var signIns = map[string]signIn{
	"battlenet": {
		loginURL: battlenet.LoginURL, capturePrefix: battlenet.CapturePrefix, captureExcl: battlenet.CaptureExcl, fetchPaths: battlenet.FetchPaths,
		extract: battlenet.ExtractCode, login: battlenet.Login, connected: battlenet.Connected, logout: battlenet.Logout, owned: battlenet.Owned,
	},
	"gog": {
		loginURL: gog.LoginURL(), capturePrefix: gog.CapturePrefix,
		extract: gog.ExtractCode, login: gog.Login, connected: gog.Connected, logout: gog.Logout, owned: gog.Owned,
	},
	"epic": {
		loginURL: epic.LoginURL(), capturePrefix: epic.CapturePrefix,
		extract: epic.ExtractCode, login: epic.Login, connected: epic.Connected, logout: epic.Logout, owned: epic.Owned,
	},
}

// loginState tracks the (at most one per store) sign-in window.
type loginState struct {
	mu      sync.Mutex
	pending map[string]bool
	lastErr map[string]string
}

var logins = loginState{pending: map[string]bool{}, lastErr: map[string]string{}}

// start opens the sign-in window for a store in the background.
func (l *loginState) start(store string) error {
	sa, ok := signIns[store]
	if !ok {
		return errors.New("unknown store")
	}
	l.mu.Lock()
	if l.pending[store] {
		l.mu.Unlock()
		return nil
	}
	l.pending[store] = true
	l.lastErr[store] = ""
	l.mu.Unlock()
	go func() {
		err := runLogin(store, sa)
		l.mu.Lock()
		l.pending[store] = false
		if err != nil {
			l.lastErr[store] = err.Error()
		}
		l.mu.Unlock()
	}()
	return nil
}

func (l *loginState) status(store string) (pending bool, errMsg string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.pending[store], l.lastErr[store]
}
