package vdf

import "testing"

func TestParseLibraryFolders(t *testing.T) {
	src := `"libraryfolders"
{
	"0"
	{
		"path"		"C:\\Program Files (x86)\\Steam"
		"apps"
		{
			"228980"		"123"
		}
	}
	"1"
	{
		"path"		"D:\\SteamLibrary"
	}
}`
	root, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	lf := root["libraryfolders"].Children
	if got := lf["1"].Children["path"].Value; got != `D:\SteamLibrary` {
		t.Errorf("path = %q", got)
	}
	if got := lf["0"].Children["apps"].Children["228980"].Value; got != "123" {
		t.Errorf("apps = %q", got)
	}
}

func TestParseManifestAndComments(t *testing.T) {
	src := `// comment
"AppState"
{
	"appid"		"1145360"
	"name"		"Hades"
	"StateFlags"		"4"
}`
	root, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	st := root["AppState"].Children
	if st["name"].Value != "Hades" || st["StateFlags"].Value != "4" {
		t.Errorf("unexpected: %+v", st)
	}
}

func TestParseErrors(t *testing.T) {
	if _, err := Parse(`"a" {`); err == nil {
		t.Error("expected error for unterminated block")
	}
}
