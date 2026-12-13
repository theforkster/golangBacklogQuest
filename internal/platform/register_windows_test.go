//go:build windows

package platform

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows/registry"
)

func TestRegisterApp(t *testing.T) {
	const key = `Software\Classes\AppUserModelId\RandomSteamLauncherTest`
	dir := t.TempDir()
	defer registry.DeleteKey(registry.CURRENT_USER, key)

	if err := registerApp(key, dir, "Test App", []byte("png-bytes")); err != nil {
		t.Fatal(err)
	}
	if err := registerApp(key, dir, "Test App", []byte("png-bytes")); err != nil { // idempotent
		t.Fatal(err)
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, key, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	name, _, _ := k.GetStringValue("DisplayName")
	iconPath, _, _ := k.GetStringValue("IconUri")
	k.Close()
	if name != "Test App" || iconPath != filepath.Join(dir, "icon.png") {
		t.Fatalf("got %q %q", name, iconPath)
	}
	if data, _ := os.ReadFile(iconPath); string(data) != "png-bytes" {
		t.Fatal("icon not written")
	}

	if err := unregisterApp(key, iconPath); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.OpenKey(registry.CURRENT_USER, key, registry.QUERY_VALUE); err == nil {
		t.Fatal("key still present after unregister")
	}
	if _, err := os.Stat(iconPath); err == nil {
		t.Fatal("icon still present after unregister")
	}
	if err := unregisterApp(key, iconPath); err != nil { // removing twice is fine
		t.Fatal(err)
	}
}
