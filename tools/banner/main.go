// Command banner draws the README banner: one die per store colour theme.
// Run from the repo root: go run ./tools/banner
package main

import (
	"image"
	"image/draw"
	"image/png"
	"os"

	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/trayicon"
)

func main() {
	const size, gap = 120, 28
	stores := []string{"steam", "gog", "epic", "battlenet", "custom"}
	faces := []int{5, 3, 6, 2, 4}
	w := len(stores)*size + (len(stores)-1)*gap
	out := image.NewRGBA(image.Rect(0, 0, w, size))
	for i, s := range stores {
		die := trayicon.Render(size, faces[i], trayicon.ThemeFor(s))
		x := i * (size + gap)
		draw.Draw(out, image.Rect(x, 0, x+size, size), die, image.Point{}, draw.Over)
	}
	f, err := os.Create("docs/images/banner.png")
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := png.Encode(f, out); err != nil {
		panic(err)
	}
}
