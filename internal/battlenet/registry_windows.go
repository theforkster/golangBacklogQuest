//go:build windows

package battlenet

import "golang.org/x/sys/windows/registry"

const uninstallKey = `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`

func readInstalled() []install {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, uninstallKey, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return nil
	}
	defer k.Close()
	names, _ := k.ReadSubKeyNames(-1)
	var out []install
	for _, n := range names {
		sk, err := registry.OpenKey(registry.LOCAL_MACHINE, uninstallKey+`\`+n, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		pub, _, _ := sk.GetStringValue("Publisher")
		dn, _, _ := sk.GetStringValue("DisplayName")
		loc, _, _ := sk.GetStringValue("InstallLocation")
		un, _, _ := sk.GetStringValue("UninstallString")
		sk.Close()
		if pub != "Blizzard Entertainment" {
			continue
		}
		if in, ok := parseInstall(dn, loc, un); ok {
			out = append(out, in)
		}
	}
	return out
}
