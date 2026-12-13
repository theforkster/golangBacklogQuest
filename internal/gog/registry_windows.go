//go:build windows

package gog

import "golang.org/x/sys/windows/registry"

const gamesKey = `SOFTWARE\WOW6432Node\GOG.com\Games`

func readInstalled() []install {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, gamesKey, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return nil
	}
	defer k.Close()
	names, _ := k.ReadSubKeyNames(-1)
	var out []install
	for _, n := range names {
		sk, err := registry.OpenKey(registry.LOCAL_MACHINE, gamesKey+`\`+n, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		v := map[string]string{}
		for _, name := range []string{"gameID", "gameName", "exe", "path", "dependsOn"} {
			if s, _, err := sk.GetStringValue(name); err == nil {
				v[name] = s
			}
		}
		sk.Close()
		if in, ok := parseInstall(v); ok {
			out = append(out, in)
		}
	}
	return out
}
