//go:build windows

package ui

import (
	"errors"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"

	webview2 "github.com/jchv/go-webview2"
)

// runLogin shows the store's real sign-in page in a WebView2 window, waits for
// the post-login page, exchanges the authorization code, and closes. The
// password is typed into the store's own page; this app never sees it. The
// window's browser profile (cookies included) is deleted afterwards.
func runLogin(store string, sa signIn) error {
	runtime.LockOSThread() // window messages must stay on one thread
	defer runtime.UnlockOSThread()

	profile, err := newSignInProfile()
	if err != nil {
		return errors.New("could not create a temporary browser profile")
	}
	defer func() { go removeProfile(profile) }() // retried at next start if it fails

	w := webview2.NewWithOptions(webview2.WebViewOptions{DataPath: profile})
	if w == nil {
		return errors.New("WebView2 runtime not available")
	}
	defer w.Destroy()

	var result error
	done := false
	binding := "c" + randomToken()
	if err := w.Bind(binding, func(href, body string) {
		if done || !captureAllowed(sa, href) {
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
	w.Init(captureScript(binding, sa))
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
