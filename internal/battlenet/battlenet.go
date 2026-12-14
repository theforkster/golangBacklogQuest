// Package battlenet finds installed Blizzard games (the uninstall registry
// entries Battle.net writes) and, once signed in, the owned library read from
// the account.battle.net web pages. Battle.net has no public personal-library
// API, so the library part is unofficial and can break without notice.
package battlenet

import (
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/games"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/platform"
)

var idRe = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)

// ValidID reports whether id is a well-formed Battle.net product id.
func ValidID(id string) bool { return idRe.MatchString(id) }

// codes maps a product uid (as in the uninstall entry's --uid=) to the code
// battlenet:// links use. Unlisted uids fall back to the upper-cased uid.
var codes = map[string]string{
	"wow": "WoW", "diablo3": "D3", "fen": "Fen", "prometheus": "Pro", "hs_beta": "WTCG",
	"heroes": "Hero", "s2": "S2", "s1": "S1", "w3": "W3", "osi": "OSI", "anbs": "ANBS",
	"w1r": "W1R", "w2r": "W2R",
}

// names maps a library game name (lower case) to its uid so owned games line
// up with installed ones.
var names = map[string]string{
	"world of warcraft": "wow", "diablo iii": "diablo3", "diablo iv": "fen", "overwatch 2": "prometheus",
	"overwatch": "prometheus", "hearthstone": "hs_beta", "heroes of the storm": "heroes",
	"starcraft ii": "s2", "starcraft": "s1", "starcraft: remastered": "s1", "warcraft iii: reforged": "w3",
	"warcraft iii": "w3", "diablo ii: resurrected": "osi", "diablo ii resurrected": "osi",
	"diablo immortal": "anbs", "warcraft i remastered": "w1r", "warcraft ii remastered": "w2r",
}

func code(uid string) string {
	if c, ok := codes[uid]; ok {
		return c
	}
	return strings.ToUpper(uid)
}

type install struct{ UID, Name, Path string }

var uidRe = regexp.MustCompile(`--uid=([^\s"]+)`)

// parseInstall turns one Blizzard uninstall entry into an install. The
// Battle.net app itself and entries without a uid or folder are skipped.
func parseInstall(displayName, location, uninstall string) (install, bool) {
	m := uidRe.FindStringSubmatch(uninstall)
	if m == nil || displayName == "" {
		return install{}, false
	}
	uid := strings.ToLower(m[1])
	if uid == "battle.net" || !ValidID(uid) {
		return install{}, false
	}
	return install{UID: uid, Name: displayName, Path: location}, true
}

func sorted(in []install) []install {
	sort.Slice(in, func(i, j int) bool { return strings.ToLower(in[i].Name) < strings.ToLower(in[j].Name) })
	return in
}

// Provider lists installed Blizzard games.
type Provider struct{}

// Installed lists games found in the registry. Battle.net absent is not an error.
func (Provider) Installed() ([]games.Game, error) {
	var out []games.Game
	for _, in := range sorted(readInstalled()) {
		id := in.UID
		out = append(out, games.Game{Store: "battlenet", ID: id, Name: in.Name, Launch: func() error { return Launch(id) }})
	}
	return out, nil
}

// Scan re-checks this PC for installed Blizzard games and returns a report.
func Scan() []string {
	list := readInstalled()
	out := []string{"Blizzard games found in the registry: " + strconv.Itoa(len(list))}
	for _, in := range sorted(list) {
		out = append(out, "  "+in.Name)
	}
	if len(list) == 0 {
		out = append(out, "No Battle.net games found. Games installed through the Battle.net app register themselves; install or repair one there and scan again.")
	}
	return out
}

// Launch starts a game through the Battle.net app (which handles updates and
// sign-in). Games that aren't known just open the Battle.net app.
func Launch(id string) error {
	if !ValidID(id) {
		return errors.New("invalid battle.net id")
	}
	if _, known := codes[id]; !known && !isInstalled(id) {
		return platform.OpenURL("battlenet://") // library-only entry with no known launch code
	}
	return platform.OpenURL("battlenet://" + code(id))
}

func isInstalled(uid string) bool {
	for _, in := range readInstalled() {
		if in.UID == uid {
			return true
		}
	}
	return false
}
