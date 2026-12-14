package battlenet

import (
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/auth"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/games"
)

const storeKey = "battlenet"

// Paths fetched (from inside the signed-in page, so the session cookies are used
// without this app ever seeing them) and where the sign-in flow ends.
var (
	LoginURL      = "https://account.battle.net/login/en/?ref=https%3A%2F%2Faccount.battle.net%2Foverview"
	CapturePrefix = "https://account.battle.net/"
	CaptureExcl   = "/login"
	FetchPaths    = []string{"/api/games-and-subs", "/api/classic-games"}
)

type entry struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

var statusRe = regexp.MustCompile(`^HTTP (\d+)\n`)

// splitStatus separates the "HTTP <status>\n" line the sign-in window prepends.
func splitStatus(doc string) (status, body string) {
	if m := statusRe.FindStringSubmatch(doc); m != nil {
		return m[1], doc[len(m[0]):]
	}
	return "", doc
}

// libraryEntries reads the owned games out of the JSON documents fetched from
// the account pages. The shape is not documented, so every array of objects
// anywhere in the documents is considered, and items carrying a game name count.
func libraryEntries(docs []string) []entry {
	seen := map[string]bool{}
	var out []entry
	var walk func(v any)
	walk = func(v any) {
		switch t := v.(type) {
		case map[string]any:
			for _, c := range t {
				walk(c)
			}
		case []any:
			for _, c := range t {
				if it, ok := c.(map[string]any); ok {
					if name := firstString(it, "localizedGameName", "gameName", "localizedName", "name", "title"); name != "" {
						if id := idFor(name, it); id != "" && !seen[id] {
							seen[id] = true
							out = append(out, entry{ID: id, Name: name})
						}
						continue
					}
				}
				walk(c)
			}
		}
	}
	for _, doc := range docs {
		_, body := splitStatus(doc)
		var v any
		if json.Unmarshal([]byte(body), &v) == nil {
			walk(v)
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// describe summarises a response's structure (status, key names and types, no
// values) so a failure can be reported without exposing account data.
func describe(doc string) string {
	status, body := splitStatus(doc)
	var v any
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		return "status " + status + ", not JSON (" + strconv.Itoa(len(body)) + " bytes)"
	}
	var shape func(v any, depth int) string
	shape = func(v any, depth int) string {
		switch t := v.(type) {
		case map[string]any:
			if depth > 2 {
				return "{...}"
			}
			keys := make([]string, 0, len(t))
			for k := range t {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			parts := make([]string, 0, len(keys))
			for _, k := range keys {
				parts = append(parts, k+":"+shape(t[k], depth+1))
			}
			return "{" + strings.Join(parts, ",") + "}"
		case []any:
			if len(t) == 0 {
				return "[]"
			}
			return "[" + strconv.Itoa(len(t)) + "x " + shape(t[0], depth+1) + "]"
		case string:
			return "str"
		case float64:
			return "num"
		case bool:
			return "bool"
		}
		return "null"
	}
	return "status " + status + ", " + shape(v, 0)
}

func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// idFor prefers the product uid (shared with the installed games), then falls
// back to the numeric title id.
func idFor(name string, it map[string]any) string {
	if uid, ok := names[strings.ToLower(name)]; ok {
		return uid
	}
	if f, ok := it["titleId"].(float64); ok && f > 0 {
		return "t" + strconv.FormatInt(int64(f), 10)
	}
	slug := strings.Trim(regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(strings.ToLower(name), "_"), "_")
	if len(slug) > 32 {
		slug = slug[:32]
	}
	return slug
}

// ExtractCode checks the fetched documents (a JSON array of response bodies) and
// returns them unchanged for Login to save.
func ExtractCode(_, body string) (string, error) {
	var docs []string
	if json.Unmarshal([]byte(body), &docs) != nil || len(libraryEntries(docs)) == 0 {
		msg := "could not read your Battle.net library."
		for i, d := range docs {
			p := "?"
			if i < len(FetchPaths) {
				p = FetchPaths[i]
			}
			msg += " " + p + ": " + describe(d) + "."
		}
		return "", errors.New(msg)
	}
	return body, nil
}

// Login saves the fetched library. Cookies stay in the sign-in window's own
// profile; only the game list is kept, encrypted with the other accounts.
func Login(body string) error {
	var docs []string
	if json.Unmarshal([]byte(body), &docs) != nil {
		return errors.New("battle.net: bad data")
	}
	list := libraryEntries(docs)
	if len(list) == 0 {
		return errors.New("battle.net: no games found")
	}
	data, _ := json.Marshal(list)
	return auth.Put(storeKey, auth.Token{Data: string(data), Expires: time.Now()})
}

// Connected reports whether a Battle.net library has been saved.
func Connected() bool {
	_, ok, err := auth.Get(storeKey)
	return ok && err == nil
}

// Logout forgets the saved library.
func Logout() error { return auth.Delete(storeKey) }

// Owned returns the saved library. There are no play stats for Battle.net.
func Owned() ([]games.OwnedGame, error) {
	t, ok, err := auth.Get(storeKey)
	if err != nil || !ok {
		return nil, errors.New("Battle.net not connected")
	}
	var list []entry
	if json.Unmarshal([]byte(t.Data), &list) != nil {
		return nil, errors.New("saved Battle.net library is unreadable: reconnect")
	}
	byName := map[string]string{}
	for n, uid := range names {
		byName[norm(n)] = uid
	}
	for _, in := range readInstalled() {
		byName[norm(in.Name)] = in.UID // what is installed here wins
	}
	seen := map[string]bool{}
	out := make([]games.OwnedGame, 0, len(list))
	for _, e := range list {
		id := e.ID
		if uid, ok := byName[norm(e.Name)]; ok {
			id = uid
		}
		if ValidID(id) && !seen[id] {
			seen[id] = true
			out = append(out, games.OwnedGame{ID: id, Name: e.Name})
		}
	}
	return out, nil
}

// norm reduces a game name to lower-case letters and digits, so "Diablo® III"
// and "Diablo III" compare equal.
func norm(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
