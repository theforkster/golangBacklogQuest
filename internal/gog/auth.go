package gog

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/auth"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/games"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/storehttp"
)

// GOG Galaxy's public client credentials (the same ones every open-source
// GOG client uses). Not a secret in any meaningful sense, but unofficial.
const (
	clientID     = "46899977096215655"
	clientSecret = "9d85c43b1482497dbbce61f6e4aa173a433796eeae2ca8c5f6129f2dc4de46d9"
	redirectURI  = "https://embed.gog.com/on_login_success?origin=client"
	storeKey     = "gog"
	// CapturePrefix is the URL the sign-in flow ends on.
	CapturePrefix = "https://embed.gog.com/on_login_success"
)

// Overridable in tests.
var (
	authBase  = "https://auth.gog.com"
	embedBase = "https://embed.gog.com"
	client    = storehttp.NewClient(15 * time.Second)
)

// LoginURL is the page to show in the sign-in window.
func LoginURL() string {
	q := url.Values{"client_id": {clientID}, "redirect_uri": {redirectURI}, "response_type": {"code"}, "layout": {"galaxy"}}
	return authBase + "/auth?" + q.Encode()
}

// ExtractCode pulls the authorization code from the post-login redirect URL.
func ExtractCode(href, _ string) (string, error) {
	u, err := url.Parse(href)
	if err != nil {
		return "", err
	}
	if c := u.Query().Get("code"); c != "" {
		return c, nil
	}
	return "", errors.New("no code in redirect")
}

func tokenRequest(q url.Values, save func(string, auth.Token) error) error {
	q.Set("client_id", clientID)
	q.Set("client_secret", clientSecret)
	resp, err := client.Get(authBase + "/token?" + q.Encode())
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // drop the URL (carries the code/secret)
		}
		return fmt.Errorf("gog sign-in failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("gog sign-in rejected (status %d)", resp.StatusCode)
	}
	var r struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		Expires int    `json:"expires_in"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil || r.Access == "" {
		return errors.New("gog sign-in: bad response")
	}
	return save(storeKey, auth.Token{Access: r.Access, Refresh: r.Refresh, Expires: time.Now().Add(time.Duration(r.Expires) * time.Second)})
}

// Login exchanges the authorization code and saves the tokens.
func Login(code string) error {
	return tokenRequest(url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirectURI}}, auth.Put)
}

// Connected reports whether a GOG account is signed in.
func Connected() bool {
	_, ok, err := auth.Get(storeKey)
	return ok && err == nil
}

// Logout forgets the saved GOG tokens.
func Logout() error { return auth.Delete(storeKey) }

func accessToken() (string, error) {
	t, ok, err := auth.Get(storeKey)
	if err != nil || !ok {
		return "", errors.New("GOG not connected")
	}
	if t.Valid() {
		return t.Access, nil
	}
	if t.Refresh == "" {
		return "", errors.New("GOG session expired: reconnect")
	}
	if err := tokenRequest(url.Values{"grant_type": {"refresh_token"}, "refresh_token": {t.Refresh}}, auth.Replace); err != nil {
		return "", errors.New("GOG session expired: reconnect")
	}
	t, _, _ = auth.Get(storeKey)
	return t.Access, nil
}

// Owned lists every game on the signed-in account.
func Owned() ([]games.OwnedGame, error) {
	tok, err := accessToken()
	if err != nil {
		return nil, err
	}
	var out []games.OwnedGame
	for page, total := 1, 1; page <= total && page <= 100; page++ {
		req, _ := http.NewRequest("GET", embedBase+"/account/getFilteredProducts?mediaType=1&page="+strconv.Itoa(page), nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		resp, err := client.Do(req)
		if err != nil {
			return nil, errors.New("gog library request failed")
		}
		var r struct {
			TotalPages int `json:"totalPages"`
			Products   []struct {
				ID    int64  `json:"id"`
				Title string `json:"title"`
			} `json:"products"`
		}
		err = json.NewDecoder(resp.Body).Decode(&r)
		status := resp.StatusCode
		resp.Body.Close()
		if status == http.StatusUnauthorized || status/100 == 3 { // GOG redirects to its login page
			return nil, errors.New("GOG session expired: reconnect")
		}
		if status != http.StatusOK || err != nil {
			return nil, fmt.Errorf("gog library: bad response (status %d)", status)
		}
		total = r.TotalPages
		for _, p := range r.Products {
			if p.Title != "" {
				out = append(out, games.OwnedGame{ID: strconv.FormatInt(p.ID, 10), Name: p.Title})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	applyStats(out)
	return out, nil
}
