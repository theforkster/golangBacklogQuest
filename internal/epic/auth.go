package epic

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/auth"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/games"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/storehttp"
)

// The Epic launcher's own client credentials, as used by Legendary/Heroic.
// This is unofficial and may break or be restricted by Epic at any time.
const (
	clientID     = "34a02cf8f4414e29b15921876da36f9a"
	clientSecret = "daafbccc737745039dffe53d94fc76cf"
	storeKey     = "epic"
	// CapturePrefix is the page that shows the authorization code as JSON.
	CapturePrefix = "https://www.epicgames.com/id/api/redirect"
)

// Overridable in tests.
var (
	accountBase = "https://account-public-service-prod03.ol.epicgames.com"
	libraryBase = "https://library-service.live.use1a.on.epicgames.com"
	catalogBase = "https://catalog-public-service-prod06.ol.epicgames.com"
	client      = storehttp.NewClient(15 * time.Second)
)

// LoginURL is the page to show in the sign-in window.
func LoginURL() string {
	redirect := CapturePrefix + "?clientId=" + clientID + "&responseType=code"
	return "https://www.epicgames.com/id/login?redirectUrl=" + url.QueryEscape(redirect)
}

// ExtractCode reads the authorization code from the JSON the redirect page shows.
func ExtractCode(_, body string) (string, error) {
	var r struct {
		Code string `json:"authorizationCode"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(body)), &r); err != nil || r.Code == "" {
		return "", errors.New("no authorization code on page")
	}
	return r.Code, nil
}

func fetchToken(form url.Values) (auth.Token, error) {
	form.Set("token_type", "eg1")
	req, _ := http.NewRequest("POST", accountBase+"/account/api/oauth/token", strings.NewReader(form.Encode()))
	req.SetBasicAuth(clientID, clientSecret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := client.Do(req)
	if err != nil {
		return auth.Token{}, errors.New("epic sign-in failed: network error")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return auth.Token{}, fmt.Errorf("epic sign-in rejected (status %d)", resp.StatusCode)
	}
	var r struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		Expires int    `json:"expires_in"`
		Account string `json:"account_id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil || r.Access == "" {
		return auth.Token{}, errors.New("epic sign-in: bad response")
	}
	return auth.Token{Access: r.Access, Refresh: r.Refresh, Account: r.Account, Expires: time.Now().Add(time.Duration(r.Expires) * time.Second)}, nil
}

// Login exchanges the authorization code and saves the tokens.
func Login(code string) error {
	t, err := fetchToken(url.Values{"grant_type": {"authorization_code"}, "code": {code}})
	if err != nil {
		return err
	}
	return auth.Put(storeKey, t)
}

// Connected reports whether an Epic account is signed in.
func Connected() bool {
	_, ok, err := auth.Get(storeKey)
	return ok && err == nil
}

// Logout forgets the saved Epic tokens, then asks Epic (best effort, in the
// background) to end the session so copies of the tokens stop working too.
func Logout() error {
	t, ok, _ := auth.Get(storeKey)
	err := auth.Delete(storeKey)
	if ok {
		go endSession(t)
	}
	return err
}

func refresh(t auth.Token) (auth.Token, error) {
	if t.Refresh == "" {
		return auth.Token{}, errors.New("no refresh token")
	}
	return fetchToken(url.Values{"grant_type": {"refresh_token"}, "refresh_token": {t.Refresh}})
}

// endSession revokes a session on Epic's side, as Legendary does on logout.
// That needs a live access token, so an expired one is refreshed first.
func endSession(t auth.Token) error {
	if !t.Valid() {
		var err error
		if t, err = refresh(t); err != nil {
			return err
		}
	}
	req, err := http.NewRequest("DELETE", accountBase+"/account/api/oauth/sessions/kill/"+url.PathEscape(t.Access), nil)
	if err != nil {
		return errors.New("epic sign-out: bad token")
	}
	req.Header.Set("Authorization", "bearer "+t.Access)
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("epic sign-out failed: network error")
	}
	resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("epic sign-out rejected (status %d)", resp.StatusCode)
	}
	return nil
}

func accessToken() (string, error) {
	t, ok, err := auth.Get(storeKey)
	if err != nil || !ok {
		return "", errors.New("Epic not connected")
	}
	if t.Valid() && t.Account != "" {
		return t.Access, nil
	}
	// Expired, or saved by an older build without the account id: refresh.
	fresh, err := refresh(t)
	if err == nil {
		err = auth.Replace(storeKey, fresh)
	}
	if err != nil {
		if t.Valid() {
			return t.Access, nil // still usable, just no account id (no playtime)
		}
		return "", errors.New("Epic session expired: reconnect")
	}
	return fresh.Access, nil
}

func getJSON(tok, u string, v any) (int, error) {
	req, _ := http.NewRequest("GET", u, nil)
	req.Header.Set("Authorization", "bearer "+tok)
	resp, err := client.Do(req)
	if err != nil {
		return 0, errors.New("epic request failed: network error")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, nil
	}
	return resp.StatusCode, json.NewDecoder(resp.Body).Decode(v)
}

type record struct {
	Namespace     string `json:"namespace"`
	CatalogItemID string `json:"catalogItemId"`
	AppName       string `json:"appName"`
}

// Owned lists every game on the signed-in account. The library only returns
// ids, so titles and the game/DLC distinction come from the catalog service.
func Owned() ([]games.OwnedGame, error) {
	tok, err := accessToken()
	if err != nil {
		return nil, err
	}
	var recs []record
	cursor := ""
	for page := 0; page < 50; page++ {
		u := libraryBase + "/library/api/public/items?includeMetadata=true&platform=Windows"
		if cursor != "" {
			u += "&cursor=" + url.QueryEscape(cursor)
		}
		var r struct {
			Records  []record `json:"records"`
			Metadata struct {
				NextCursor string `json:"nextCursor"`
			} `json:"responseMetadata"`
		}
		status, err := getJSON(tok, u, &r)
		if err != nil {
			return nil, err
		}
		if status == http.StatusUnauthorized {
			return nil, errors.New("Epic session expired: reconnect")
		}
		if status != http.StatusOK {
			return nil, fmt.Errorf("epic library: bad response (status %d)", status)
		}
		recs = append(recs, r.Records...)
		if cursor = r.Metadata.NextCursor; cursor == "" {
			break
		}
	}

	byNS := map[string][]record{}
	for _, r := range recs {
		if ValidID(makeID(r.Namespace, r.CatalogItemID, r.AppName)) {
			byNS[r.Namespace] = append(byNS[r.Namespace], r)
		}
	}
	type job struct {
		ns string
		rs []record
	}
	var jobs []job
	for ns, rs := range byNS {
		for start := 0; start < len(rs); start += 50 {
			jobs = append(jobs, job{ns, rs[start:min(start+50, len(rs))]})
		}
	}
	var (
		out []games.OwnedGame
		mu  sync.Mutex
		wg  sync.WaitGroup
		sem = make(chan struct{}, 8) // the catalog is one call per namespace; run a few at once
	)
	for _, jb := range jobs {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			found := catalogGames(tok, jb.ns, jb.rs)
			mu.Lock()
			out = append(out, found...)
			mu.Unlock()
		}()
	}
	wg.Wait()
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	applyPlaytime(tok, out)
	return out, nil
}

// applyPlaytime fills in play time from the library service's playtime
// endpoint (the one the Epic launcher uses). Epic exposes no last-played date.
// Any failure just leaves stats off.
func applyPlaytime(tok string, list []games.OwnedGame) {
	t, ok, err := auth.Get(storeKey)
	if err != nil || !ok || !accountRe.MatchString(t.Account) {
		return
	}
	var items []struct {
		Artifact string `json:"artifactId"`
		Seconds  int64  `json:"totalTime"`
	}
	status, err := getJSON(tok, libraryBase+"/library/api/public/playtime/account/"+t.Account+"/all", &items)
	if err != nil || status != http.StatusOK {
		return
	}
	secs := map[string]int64{}
	for _, it := range items {
		secs[it.Artifact] += it.Seconds
	}
	for i := range list {
		_, _, app, _ := splitID(list[i].ID)
		list[i].PlaytimeMinutes, list[i].Stats = int(secs[app]/60), true
	}
}

var accountRe = regexp.MustCompile(`^[A-Za-z0-9]+$`)

// catalogGames looks up titles for one namespace batch and keeps real games
// (not DLC/add-ons). A failed batch is skipped rather than failing the library.
func catalogGames(tok, ns string, rs []record) []games.OwnedGame {
	q := url.Values{"country": {"US"}, "locale": {"en-US"}}
	for _, r := range rs {
		q.Add("id", r.CatalogItemID)
	}
	var items map[string]struct {
		Title      string `json:"title"`
		Categories []struct {
			Path string `json:"path"`
		} `json:"categories"`
		MainGameItem *struct{} `json:"mainGameItem"`
	}
	status, err := getJSON(tok, catalogBase+"/catalog/api/shared/namespace/"+url.PathEscape(ns)+"/bulk/items?"+q.Encode(), &items)
	if err != nil || status != http.StatusOK {
		return nil
	}
	var out []games.OwnedGame
	for _, r := range rs {
		it, ok := items[r.CatalogItemID]
		if !ok || it.Title == "" || it.MainGameItem != nil {
			continue
		}
		for _, c := range it.Categories {
			if c.Path == "games" {
				out = append(out, games.OwnedGame{ID: makeID(r.Namespace, r.CatalogItemID, r.AppName), Name: it.Title})
				break
			}
		}
	}
	return out
}
