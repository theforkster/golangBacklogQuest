package storehttp

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestCredentialsDoNotFollowRedirects(t *testing.T) {
	var hits atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer other.Close()
	store := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusFound))
	defer store.Close()
	resp, err := NewClient(5 * time.Second).Get(store.URL + "/token?refresh_token=secret")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound || hits.Load() != 0 {
		t.Fatalf("status %d, other host contacted %d times", resp.StatusCode, hits.Load())
	}
}
