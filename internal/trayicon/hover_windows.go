//go:build windows

package trayicon

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The tray library (fyne.io/systray) doesn't report hovering, but Windows does
// send the tray icon's callback message with WM_MOUSEMOVE whenever the mouse
// moves over the icon. WatchHover wraps the library's hidden window procedure,
// forwards everything to it unchanged, and calls onHover for those moves.

const (
	wmUser       = 0x0400
	wmSystrayMsg = wmUser + 1 // the library's callback message (CallbackMessage)
	wmMouseMove  = 0x0200
	gwlpWndProc  = ^uintptr(3) // -4
	systrayClass = "SystrayClass"
)

var (
	user32            = windows.NewLazySystemDLL("user32.dll")
	enumWindows       = user32.NewProc("EnumWindows")
	getClassName      = user32.NewProc("GetClassNameW")
	getWindowThreadPI = user32.NewProc("GetWindowThreadProcessId")
	setWindowLongPtr  = user32.NewProc("SetWindowLongPtrW")
	getWindowLongPtr  = user32.NewProc("GetWindowLongPtrW")
	callWindowProc    = user32.NewProc("CallWindowProcW")

	origProc uintptr
	hoverFn  func()
)

func findTrayWindow() uintptr {
	pid := windows.GetCurrentProcessId()
	var found uintptr
	cb := syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		var name [64]uint16
		n, _, _ := getClassName.Call(hwnd, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
		if windows.UTF16ToString(name[:n]) != systrayClass {
			return 1
		}
		var wpid uint32
		getWindowThreadPI.Call(hwnd, uintptr(unsafe.Pointer(&wpid)))
		if wpid == pid {
			found = hwnd
			return 0
		}
		return 1
	})
	enumWindows.Call(cb, 0)
	return found
}

func subclassProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	if msg == wmSystrayMsg && lParam == wmMouseMove && hoverFn != nil {
		hoverFn()
	}
	r, _, _ := callWindowProc.Call(origProc, hwnd, msg, wParam, lParam)
	return r
}

// WatchHover starts calling onHover whenever the mouse moves over the tray
// icon. Call it once, after the tray is ready. It returns false if the tray
// window couldn't be found (the icon then simply never changes on hover).
func WatchHover(onHover func()) bool {
	hwnd := findTrayWindow()
	if hwnd == 0 || origProc != 0 {
		return false
	}
	// Remember the original procedure before swapping, so a message arriving
	// right after the swap already has somewhere to forward to.
	orig, _, _ := getWindowLongPtr.Call(hwnd, gwlpWndProc)
	if orig == 0 {
		return false
	}
	origProc, hoverFn = orig, onHover
	if prev, _, _ := setWindowLongPtr.Call(hwnd, gwlpWndProc, syscall.NewCallback(subclassProc)); prev == 0 {
		origProc, hoverFn = 0, nil
		return false
	}
	return true
}
