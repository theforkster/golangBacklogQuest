package config

import (
	"os"
	"path/filepath"
	"strings"
)

// parseEnv reads KEY=VALUE lines. Values may be wrapped in single or double quotes.
func parseEnv(src string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(src, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(k), "export "))
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		}
		out[k] = v
	}
	return out
}

var saved func() string

// SetSavedKey supplies a key saved in the app (used when neither the
// environment nor a .env file has one). Kept as a hook so this package has no
// dependencies.
func SetSavedKey(f func() string) { saved = f }

// KeySource says where the Steam API key comes from: "env", "file", "saved" or "".
func KeySource() string {
	if strings.TrimSpace(os.Getenv("STEAM_API_KEY")) != "" {
		return "env"
	}
	if fileKey() != "" {
		return "file"
	}
	if saved != nil && saved() != "" {
		return "saved"
	}
	return ""
}

// SteamAPIKey returns STEAM_API_KEY from the environment, else from a .env file
// in the current directory or next to the executable, else the key saved in the app. The key is never logged.
func SteamAPIKey() string {
	if k := strings.TrimSpace(os.Getenv("STEAM_API_KEY")); k != "" {
		return k
	}
	if k := fileKey(); k != "" {
		return k
	}
	if saved != nil {
		return strings.TrimSpace(saved())
	}
	return ""
}

func fileKey() string {
	dirs := []string{"."}
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(exe))
	}
	for _, d := range dirs {
		if data, err := os.ReadFile(filepath.Join(d, ".env")); err == nil {
			if k := parseEnv(string(data))["STEAM_API_KEY"]; k != "" {
				return k
			}
		}
	}
	return ""
}
