//go:build windows

package platform

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// HardenDLLSearch makes this process load DLLs only from System32 unless a full
// path is given. Otherwise a WebView2Loader.dll placed next to the exe (say, in
// Downloads) or on PATH would be loaded, with access to the saved sign-ins.
func HardenDLLSearch() error {
	return windows.SetDefaultDllDirectories(windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
}

// SteamPath finds the Steam install folder from the registry, falling back
// to the default location.
func SteamPath() (string, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Valve\Steam`, registry.QUERY_VALUE)
	if err == nil {
		defer k.Close()
		if p, _, err := k.GetStringValue("SteamPath"); err == nil && p != "" {
			return p, nil
		}
	}
	def := `C:\Program Files (x86)\Steam`
	if _, err := os.Stat(def); err == nil {
		return def, nil
	}
	return "", errors.New("steam not found")
}

// OpenURL hands a URL (e.g. steam://...) to the shell without a console window.
func OpenURL(url string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	target, err := windows.UTF16PtrFromString(url)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, target, nil, nil, windows.SW_SHOWNORMAL)
}

// AlreadyRunning uses a named mutex so a second copy doesn't add a second
// tray icon. The handle is intentionally kept open for the process lifetime.
func AlreadyRunning() bool {
	name, _ := windows.UTF16PtrFromString(`Local\RandomSteamLauncherTray`)
	_, err := windows.CreateMutex(nil, false, name)
	return err == windows.ERROR_ALREADY_EXISTS
}

// StartProcess launches an executable with the given working directory
// without a console window.
func StartProcess(exe, dir string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	target, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	wd, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, target, nil, wd, windows.SW_SHOWNORMAL)
}

type openFileName struct {
	StructSize      uint32
	Owner           windows.HWND
	Instance        windows.Handle
	Filter          *uint16
	CustomFilter    *uint16
	MaxCustomFilter uint32
	FilterIndex     uint32
	File            *uint16
	MaxFile         uint32
	FileTitle       *uint16
	MaxFileTitle    uint32
	InitialDir      *uint16
	Title           *uint16
	Flags           uint32
	FileOffset      uint16
	FileExtension   uint16
	DefExt          *uint16
	CustData        uintptr
	Hook            uintptr
	TemplateName    *uint16
	PvReserved      uintptr
	DwReserved      uint32
	FlagsEx         uint32
}

var (
	comdlg32         = windows.NewLazySystemDLL("comdlg32.dll")
	getOpenFileNameW = comdlg32.NewProc("GetOpenFileNameW")
	user32           = windows.NewLazySystemDLL("user32.dll")
	getForegroundWnd = user32.NewProc("GetForegroundWindow")
)

const (
	ofnFileMustExist = 0x1000
	ofnPathMustExist = 0x800
	ofnNoChangeDir   = 0x8
	ofnExplorer      = 0x80000
)

// PickFile shows the standard Windows "Open" dialog and returns the chosen
// path. A cancelled dialog returns "" and no error.
func PickFile(title string) (string, error) {
	buf := make([]uint16, 32768)
	// Filter is a list of NUL-separated pairs, ending with a double NUL.
	// (UTF16FromString rejects embedded NULs, so encode by hand.)
	filter := utf16.Encode([]rune("Programs and shortcuts\x00*.exe;*.lnk;*.bat;*.cmd\x00All files\x00*.*\x00\x00"))
	t, _ := windows.UTF16PtrFromString(title)
	owner, _, _ := getForegroundWnd.Call()
	ofn := openFileName{
		Owner:       windows.HWND(owner),
		Filter:      &filter[0],
		FilterIndex: 1,
		File:        &buf[0],
		MaxFile:     uint32(len(buf)),
		Title:       t,
		Flags:       ofnFileMustExist | ofnPathMustExist | ofnNoChangeDir | ofnExplorer,
	}
	ofn.StructSize = uint32(unsafe.Sizeof(ofn))
	r, _, _ := getOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		return "", nil // cancelled (or closed)
	}
	return windows.UTF16ToString(buf), nil
}

// notifyIconData is NOTIFYICONDATAW (Vista+ layout).
type notifyIconData struct {
	Size            uint32
	Wnd             windows.HWND
	ID              uint32
	Flags           uint32
	CallbackMessage uint32
	Icon            windows.Handle
	Tip             [128]uint16
	State           uint32
	StateMask       uint32
	Info            [256]uint16
	Version         uint32
	InfoTitle       [64]uint16
	InfoFlags       uint32
	GUIDItem        windows.GUID
	BalloonIcon     windows.Handle
}

var (
	shell32         = windows.NewLazySystemDLL("shell32.dll")
	shellNotifyIcon = shell32.NewProc("Shell_NotifyIconW")
	createWindowEx  = user32.NewProc("CreateWindowExW")
	destroyWindow   = user32.NewProc("DestroyWindow")
	loadIcon        = user32.NewProc("LoadIconW")
	messageBox      = user32.NewProc("MessageBoxW")
	getModuleHandle = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW")
	notifyCounter   uint32
)

const (
	nimAdd, nimDelete          = 0, 2
	nifIcon, nifTip, nifInfo   = 0x2, 0x4, 0x10
	niifInfo                   = 0x1
	niifUser                   = 0x4
	niifLargeIcon              = 0x20
	appIconResourceID          = 1
	idiInformation             = 32516
	hwndMessage                = ^uintptr(2) // HWND_MESSAGE (-3)
	notificationVisibleSeconds = 10
)

func copyUTF16(dst []uint16, s string) {
	u := utf16.Encode([]rune(s))
	if len(u) > len(dst)-1 {
		u = u[:len(dst)-1]
	}
	copy(dst, u)
}

// showBalloon adds a temporary tray icon carrying a balloon notification.
// It must run on a locked OS thread; call remove() on that same thread.
func showBalloon(title, message string) (remove func(), ok bool) {
	class, _ := windows.UTF16PtrFromString("STATIC")
	hwnd, _, _ := createWindowEx.Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, hwndMessage, 0, 0, 0)
	if hwnd == 0 {
		return func() {}, false
	}
	notifyCounter++
	nid := &notifyIconData{Wnd: windows.HWND(hwnd), ID: notifyCounter, Flags: nifIcon | nifTip | nifInfo}
	nid.Size = uint32(unsafe.Sizeof(*nid))
	// Use the app's own icon (embedded as resource 1, see cmd/launcher/generate.go);
	// fall back to the system "information" icon if the exe has none (e.g. go test).
	module, _, _ := getModuleHandle.Call(0)
	if icon, _, _ := loadIcon.Call(module, appIconResourceID); icon != 0 {
		nid.Icon, nid.BalloonIcon = windows.Handle(icon), windows.Handle(icon)
		nid.InfoFlags = niifUser | niifLargeIcon
	} else {
		icon, _, _ := loadIcon.Call(0, idiInformation)
		nid.Icon = windows.Handle(icon)
		nid.InfoFlags = niifInfo
	}
	copyUTF16(nid.Tip[:], "Random Game Launcher and Backlog Manager")
	copyUTF16(nid.InfoTitle[:], title)
	copyUTF16(nid.Info[:], message)
	r, _, _ := shellNotifyIcon.Call(nimAdd, uintptr(unsafe.Pointer(nid)))
	remove = func() {
		if r != 0 {
			shellNotifyIcon.Call(nimDelete, uintptr(unsafe.Pointer(nid)))
		}
		destroyWindow.Call(hwnd)
	}
	return remove, r != 0
}

// Notify shows a desktop notification (a tray balloon, which Windows 10/11
// renders as a toast). It returns once the notification has been handed to
// Windows; the temporary tray icon that carries it is removed a few seconds
// later. If Windows refuses, it falls back to a message box so the message is
// never lost.
func Notify(title, message string) error {
	handedOff := make(chan struct{})
	go func() {
		runtime.LockOSThread() // the helper window must be created and destroyed on one thread
		defer runtime.UnlockOSThread()
		remove, ok := showBalloon(title, message)
		close(handedOff)
		if !ok {
			remove()
			t, _ := windows.UTF16PtrFromString(title)
			m, _ := windows.UTF16PtrFromString(message)
			messageBox.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x40|0x00010000) // MB_ICONINFORMATION|MB_SETFOREGROUND
			return
		}
		time.Sleep(notificationVisibleSeconds * time.Second)
		remove()
	}()
	<-handedOff
	return nil
}

// AppID is the app's Windows identity (AppUserModelID). Registering it lets
// notifications show the app's name and icon instead of the exe name.
const AppID = "RandomSteamLauncher"

const aumidKeyPrefix = `Software\Classes\AppUserModelId\`

var setProcessAppID = shell32.NewProc("SetCurrentProcessExplicitAppUserModelID")

// RegisterApp gives the process an explicit AppUserModelID and writes the
// matching per-user registration (display name + icon) so notifications are
// attributed to the app. Current user only; no admin needed. Undo with UnregisterApp.
func RegisterApp(displayName string, iconPNG []byte) error {
	dir, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	if err := registerApp(aumidKeyPrefix+AppID, filepath.Join(dir, "RandomSteamLauncher"), displayName, iconPNG); err != nil {
		return err
	}
	id, _ := windows.UTF16PtrFromString(AppID)
	if r, _, _ := setProcessAppID.Call(uintptr(unsafe.Pointer(id))); r != 0 { // HRESULT, 0 = S_OK
		return errors.New("could not set the app identity")
	}
	return nil
}

func registerApp(keyPath, dir, displayName string, iconPNG []byte) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	icon := filepath.Join(dir, "icon.png")
	if old, err := os.ReadFile(icon); err != nil || string(old) != string(iconPNG) {
		if err := os.WriteFile(icon, iconPNG, 0o644); err != nil {
			return err
		}
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, keyPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if err := k.SetStringValue("DisplayName", displayName); err != nil {
		return err
	}
	return k.SetStringValue("IconUri", icon)
}

// UnregisterApp removes the registration written by RegisterApp (and the icon copy).
func UnregisterApp() error {
	dir, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	return unregisterApp(aumidKeyPrefix+AppID, filepath.Join(dir, "RandomSteamLauncher", "icon.png"))
}

func unregisterApp(keyPath, iconFile string) error {
	err := registry.DeleteKey(registry.CURRENT_USER, keyPath)
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	if err := os.Remove(iconFile); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

type browseInfo struct {
	Owner       windows.HWND
	Root        uintptr
	DisplayName *uint16
	Title       *uint16
	Flags       uint32
	Callback    uintptr
	LParam      uintptr
	Image       int32
}

var (
	ole32               = windows.NewLazySystemDLL("ole32.dll")
	coInitializeEx      = ole32.NewProc("CoInitializeEx")
	coUninitialize      = ole32.NewProc("CoUninitialize")
	coTaskMemFree       = ole32.NewProc("CoTaskMemFree")
	shBrowseForFolder   = shell32.NewProc("SHBrowseForFolderW")
	shGetPathFromIDList = shell32.NewProc("SHGetPathFromIDListW")
)

// PickFolder shows the standard Windows folder chooser. A cancelled dialog
// returns "" and no error.
func PickFolder(title string) (string, error) {
	runtime.LockOSThread() // COM state and the dialog belong to one thread
	defer runtime.UnlockOSThread()
	const coinitApartment = 0x2
	if hr, _, _ := coInitializeEx.Call(0, coinitApartment); hr == 0 || hr == 1 { // S_OK / S_FALSE: pair with CoUninitialize
		defer coUninitialize.Call()
	}
	t, _ := windows.UTF16PtrFromString(title)
	owner, _, _ := getForegroundWnd.Call()
	display := make([]uint16, windows.MAX_PATH)
	bi := browseInfo{Owner: windows.HWND(owner), DisplayName: &display[0], Title: t, Flags: 0x1 | 0x40} // RETURNONLYFSDIRS | NEWDIALOGSTYLE
	pidl, _, _ := shBrowseForFolder.Call(uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return "", nil
	}
	defer coTaskMemFree.Call(pidl)
	buf := make([]uint16, 32768)
	if r, _, _ := shGetPathFromIDList.Call(pidl, uintptr(unsafe.Pointer(&buf[0]))); r == 0 {
		return "", errors.New("could not read the chosen folder")
	}
	return windows.UTF16ToString(buf), nil
}
