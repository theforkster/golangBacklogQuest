//go:build windows

package platform

import (
	"errors"
	"os"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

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
