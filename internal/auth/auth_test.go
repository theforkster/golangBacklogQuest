package auth

import (
	"path/filepath"
	"testing"
	"time"
)

func xor(b []byte) ([]byte, error) {
	out := make([]byte, len(b))
	for i := range b {
		out[i] = b[i] ^ 0x5a
	}
	return out, nil
}

func TestStoreRoundTrip(t *testing.T) {
	defer SetForTest(filepath.Join(t.TempDir(), "a.bin"), xor, xor)()
	if _, ok, err := Get("gog"); ok || err != nil {
		t.Fatalf("empty: %v %v", ok, err)
	}
	tok := Token{Access: "a", Refresh: "r", Expires: time.Now().Add(time.Hour)}
	if err := Put("gog", tok); err != nil {
		t.Fatal(err)
	}
	Put("epic", Token{Access: "e"})
	got, ok, err := Get("gog")
	if err != nil || !ok || got.Access != "a" || got.Refresh != "r" || !got.Valid() {
		t.Fatalf("got %+v %v %v", got, ok, err)
	}
	Delete("gog")
	if _, ok, _ := Get("gog"); ok {
		t.Fatal("not deleted")
	}
	if err := Replace("gog", tok); err != ErrSignedOut {
		t.Fatalf("replace after sign-out: %v", err)
	}
	if _, ok, _ := Get("gog"); ok {
		t.Fatal("late refresh restored a deleted token")
	}
	if _, ok, _ := Get("epic"); !ok {
		t.Fatal("epic lost")
	}
}

func TestExpired(t *testing.T) {
	if (Token{Access: "a", Expires: time.Now().Add(10 * time.Second)}).Valid() {
		t.Fatal("near-expiry token should be invalid")
	}
}
