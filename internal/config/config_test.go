package config

import "testing"

func TestParseEnv(t *testing.T) {
	m := parseEnv("# c\nSTEAM_API_KEY='abc'\nexport B=\"x y\"\nC=plain\n\nbad\n")
	if m["STEAM_API_KEY"] != "abc" || m["B"] != "x y" || m["C"] != "plain" {
		t.Fatalf("got %v", m)
	}
}
