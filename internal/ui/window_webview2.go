//go:build windows

package ui

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sync"

	webview2 "github.com/jchv/go-webview2"
)

// Open shows the backlog window: the same loopback page shown in an embedded WebView2 window.
// Needs the Edge WebView2 runtime (preinstalled on Windows 11).

var (
	wvMu   sync.Mutex
	wvOpen bool
)

func Open() error { return OpenTab("") }

// OpenTab is Open, starting on one store's tab ("steam", "gog", "epic", "battlenet", "custom"); "" means the default.
func OpenTab(tab string) error {
	wvMu.Lock()
	if wvOpen {
		wvMu.Unlock()
		return nil // already showing
	}
	wvOpen = true
	wvMu.Unlock()

	s, err := startUIServer()
	if err != nil {
		wvDone()
		return err
	}
	dataPath := ""
	if dir, err := os.UserConfigDir(); err == nil {
		dataPath = filepath.Join(dir, "RandomSteamLauncher", "webview2")
	}
	started := make(chan error, 1)
	go func() {
		runtime.LockOSThread() // window messages must stay on one thread
		defer wvDone()
		defer s.Close()
		defer debug.FreeOSMemory() // hand the library lists and page data back to Windows once the window closes
		w := webview2.NewWithOptions(webview2.WebViewOptions{DataPath: dataPath})
		if w == nil {
			started <- errors.New("WebView2 runtime not available")
			return
		}
		defer w.Destroy()
		w.SetTitle("Backlog - Random Game Launcher and Backlog Manager")
		w.SetSize(1100, 820, webview2.HintNone)
		url := s.URL()
		switch tab {
		case "steam", "gog", "epic", "battlenet", "custom":
			url += "&tab=" + tab
		}
		w.Navigate(url)
		started <- nil
		w.Run()
	}()
	return <-started
}

func wvDone() {
	wvMu.Lock()
	wvOpen = false
	wvMu.Unlock()
}
