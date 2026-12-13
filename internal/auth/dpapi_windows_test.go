//go:build windows

package auth

import (
	"bytes"
	"testing"
)

func TestDPAPIRoundTrip(t *testing.T) {
	enc, err := dpapiProtect([]byte("secret token"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(enc, []byte("secret")) {
		t.Fatal("not encrypted")
	}
	dec, err := dpapiUnprotect(enc)
	if err != nil || string(dec) != "secret token" {
		t.Fatalf("got %q %v", dec, err)
	}
}
