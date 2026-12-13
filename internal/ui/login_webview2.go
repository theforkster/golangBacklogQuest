//go:build windows

package ui

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"

	webview2 "github.com/jchv/go-webview2"
)

// runLogin shows the store's real sign-in page in a WebView2 window, waits for
// the post-login page, exchanges the authorization code, and closes. The
// password is typed into the store's own page; this app never sees it.
func runLogin(store string, sa signIn) error {
	runtime.LockOSThread() // window messages must stay on one thread
	defer runtime.UnlockOSThread()

	dataPath := ""
	if dir, err := os.UserConfigDir(); err == nil {
		dataPath = filepath.Join(dir, "RandomSteamLauncher", "webview2")
	}
	w := webview2.NewWithOptions(webview2.WebViewOptions{DataPath: dataPath})
	if w == nil {
		return errors.New("WebView2 runtime not available")
	}
	defer w.Destroy()

	var result error
	done := false
	if err := w.Bind("__capture", func(href, body string) {
		if done {
			return
		}
		done = true
		hideWindow(w.Window()) // don't show the redirect/JSON page while we finish up
		code, err := sa.extract(href, body)
		if err == nil {
			err = sa.login(code)
		}
		result = err
		w.Destroy()
	}); err != nil {
		return err
	}
	prefix, _ := json.Marshal(sa.capturePrefix)
	w.Init(`(function(){var p=` + string(prefix) + `;function chk(){try{if(location.href.indexOf(p)===0)document.documentElement.style.visibility='hidden'}catch(e){}if(location.href.indexOf(p)===0&&!window.__done){window.__done=true;window.__capture(location.href,(document.documentElement&&document.documentElement.innerText)||'')}}
if(document.readyState==='loading')document.addEventListener('DOMContentLoaded',chk);else chk()})();`)
	w.SetTitle("Sign in - " + store)
	w.SetSize(520, 720, webview2.HintNone)
	w.Navigate(sa.loginURL)
	w.Run()
	if result == nil && !done {
		return errors.New("sign-in window closed before finishing")
	}
	return result
}

var showWindow = windows.NewLazySystemDLL("user32.dll").NewProc("ShowWindow")

const swHide = 0

func hideWindow(hwnd unsafe.Pointer) { showWindow.Call(uintptr(hwnd), swHide) }
