package trayicon

import (
	"encoding/binary"
	"image/color"
	"testing"
	"time"
)

func TestRenderFaces(t *testing.T) {
	th := Themes["gog"]
	for face := 1; face <= 6; face++ {
		img := Render(48, face, th)
		count := 0
		for _, p := range faces[face] {
			c := img.RGBAAt(int(p[0]*48), int(p[1]*48))
			if c == th.Pip {
				count++
			}
		}
		if count != len(faces[face]) {
			t.Errorf("face %d: %d of %d pips drawn in the pip colour", face, count, len(faces[face]))
		}
		if got := img.RGBAAt(24, 3); got != th.BG && face != 2 { // an empty spot near the top edge shows the die body
			if got.A != 255 {
				t.Errorf("face %d: body not opaque at top edge: %v", face, got)
			}
		}
		if c := img.RGBAAt(0, 0); c.A != 0 {
			t.Errorf("face %d: corner should be transparent, got %v", face, c)
		}
	}
	// a face with no pip at the centre shows the body colour there
	if c := Render(48, 4, th).RGBAAt(24, 24); c != th.BG {
		t.Errorf("face 4 centre = %v, want body colour", c)
	}
}

func TestICOStructure(t *testing.T) {
	b := ICO(3, Themes["epic"])
	if binary.LittleEndian.Uint16(b[2:]) != 1 || int(binary.LittleEndian.Uint16(b[4:])) != len(iconSizes) {
		t.Fatalf("bad header % x", b[:6])
	}
	for i, s := range iconSizes {
		e := b[6+16*i:]
		off, size := binary.LittleEndian.Uint32(e[12:]), binary.LittleEndian.Uint32(e[8:])
		if int(e[0]) != s || int(off)+int(size) > len(b) {
			t.Fatalf("entry %d: size %d offset %d len %d", i, e[0], off, len(b))
		}
		hdr := b[off:]
		if binary.LittleEndian.Uint32(hdr) != 40 || int32(binary.LittleEndian.Uint32(hdr[4:])) != int32(s) || int32(binary.LittleEndian.Uint32(hdr[8:])) != int32(2*s) {
			t.Fatalf("entry %d: bad DIB header", i)
		}
		want := 40 + 4*s*s + ((s+31)/32*4)*s
		if int(size) != want {
			t.Fatalf("entry %d: %d bytes, want %d", i, size, want)
		}
	}
}

func TestThemes(t *testing.T) {
	if ThemeFor("nope") != Themes["steam"] {
		t.Error("unknown store should use the Steam theme")
	}
	for _, s := range []string{"steam", "gog", "epic", "custom"} {
		if Themes[s].BG == (color.RGBA{}) || Themes[s].Pip == Themes[s].BG {
			t.Errorf("bad theme %s", s)
		}
	}
}

func TestControllerHoverAndTheme(t *testing.T) {
	var sets [][]byte
	c := NewController(func(b []byte) { sets = append(sets, b) }, "steam")
	if c.Face() != 5 || len(sets) != 0 {
		t.Fatal("must start on face 5 without touching the tray")
	}
	seen := map[int]bool{}
	for i := 0; i < 60; i++ {
		prev := c.Face()
		c.last = time.Now().Add(-time.Second) // mouse "arrives"
		c.Hover()
		if c.Face() == prev || c.Face() < 1 || c.Face() > 6 {
			t.Fatalf("hover must change to a different valid face: %d -> %d", prev, c.Face())
		}
		seen[c.Face()] = true
	}
	if len(seen) != 6 {
		t.Errorf("only saw faces %v in 60 rolls", seen)
	}
	n := len(sets)
	f := c.Face()
	c.Hover() // continuous movement: no new roll
	c.Hover()
	if len(sets) != n || c.Face() != f {
		t.Error("moving the mouse within the icon must not keep rerolling")
	}
	c.SetTheme("gog")
	if len(sets) != n+1 || c.Face() != f {
		t.Error("theme change should update the icon and keep the face")
	}
	c.SetTheme("gog")
	if len(sets) != n+1 {
		t.Error("same theme should not update again")
	}
}
