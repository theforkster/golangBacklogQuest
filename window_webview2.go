//go:build windows

package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	webview2 "github.com/jchv/go-webview2"
)

// Prototype B: the same loopback page shown in an embedded WebView2 window.
// Needs the Edge WebView2 runtime (preinstalled on Windows 11).

var (
	wvMu   sync.Mutex
	wvOpen bool
)

func openBacklogWindow() error {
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
		w := webview2.NewWithOptions(webview2.WebViewOptions{DataPath: dataPath})
		if w == nil {
			started <- errors.New("WebView2 runtime not available")
			return
		}
		defer w.Destroy()
		w.SetTitle("Backlog - Random Steam Launcher")
		w.SetSize(960, 640, webview2.HintNone)
		w.Navigate(s.URL())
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
