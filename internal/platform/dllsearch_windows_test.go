package platform

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestHardenDLLSearchIgnoresPlantedDLL(t *testing.T) {
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(sys, "version.dll"))
	if err != nil {
		t.Skip(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "rgl_planted.dll"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	h, err := windows.LoadLibrary("rgl_planted.dll")
	if err != nil {
		t.Fatalf("test setup: the planted DLL should load before hardening: %v", err)
	}
	windows.FreeLibrary(h)
	if err := HardenDLLSearch(); err != nil {
		t.Fatal(err)
	}
	if h, err := windows.LoadLibrary("rgl_planted.dll"); err == nil {
		windows.FreeLibrary(h)
		t.Fatal("planted DLL was loaded")
	}
}
