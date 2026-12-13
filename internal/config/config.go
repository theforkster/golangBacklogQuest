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

// SteamAPIKey returns STEAM_API_KEY from the environment, else from a .env file
// in the current directory or next to the executable. The key is never logged.
func SteamAPIKey() string {
	if k := strings.TrimSpace(os.Getenv("STEAM_API_KEY")); k != "" {
		return k
	}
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
