// Package trayicon draws the tray icon: a die in a store's colours, showing any
// of its six faces. Icons are rendered on demand (nothing is stored on disk).
package trayicon

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"math"
)

// Theme is a die's colour scheme.
type Theme struct{ BG, Pip color.RGBA }

// Themes match the store colours used in the backlog window.
var Themes = map[string]Theme{
	"steam":     {color.RGBA{0x2a, 0x47, 0x5e, 255}, color.RGBA{0x66, 0xc0, 0xf4, 255}},
	"gog":       {color.RGBA{0x3b, 0x25, 0x47, 255}, color.RGBA{0xb8, 0x66, 0xd1, 255}},
	"epic":      {color.RGBA{0x2b, 0x2b, 0x32, 255}, color.RGBA{0x2a, 0x95, 0xff, 255}},
	"battlenet": {color.RGBA{0x14, 0x28, 0x3d, 255}, color.RGBA{0x00, 0xae, 0xff, 255}},
	"custom":    {color.RGBA{0x4a, 0x40, 0x30, 255}, color.RGBA{0xe2, 0xb0, 0x4a, 255}},
}

// ThemeFor returns the theme for a store, defaulting to Steam's.
func ThemeFor(store string) Theme {
	if t, ok := Themes[store]; ok {
		return t
	}
	return Themes["steam"]
}

// pip positions as fractions of the icon, per face (1-6).
var faces = map[int][][2]float64{
	1: {{.5, .5}},
	2: {{.27, .27}, {.73, .73}},
	3: {{.27, .27}, {.5, .5}, {.73, .73}},
	4: {{.27, .27}, {.73, .27}, {.27, .73}, {.73, .73}},
	5: {{.27, .27}, {.73, .27}, {.5, .5}, {.27, .73}, {.73, .73}},
	6: {{.27, .25}, {.27, .5}, {.27, .75}, {.73, .25}, {.73, .5}, {.73, .75}},
}

// Sizes in the generated .ico.
var iconSizes = []int{16, 24, 32, 48}

const samples = 4 // 4x4 supersampling for smooth edges

// Render draws one size of the die.
func Render(size, face int, th Theme) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	s := float64(size)
	margin, radius := 0.045*s, 0.2*s
	pipR := math.Max(0.075*s, 1.2)
	pips := faces[face]
	half := s / 2
	inner := half - margin - radius
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var a, r, g, b float64
			for sy := 0; sy < samples; sy++ {
				for sx := 0; sx < samples; sx++ {
					px := float64(x) + (float64(sx)+.5)/samples
					py := float64(y) + (float64(sy)+.5)/samples
					// rounded square
					qx, qy := math.Abs(px-half)-inner, math.Abs(py-half)-inner
					d := math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - radius
					if d > 0 {
						continue
					}
					c := th.BG
					for _, p := range pips {
						if math.Hypot(px-p[0]*s, py-p[1]*s) <= pipR {
							c = th.Pip
							break
						}
					}
					a++
					r += float64(c.R)
					g += float64(c.G)
					b += float64(c.B)
				}
			}
			if a > 0 {
				img.SetRGBA(x, y, color.RGBA{uint8(r/a + .5), uint8(g/a + .5), uint8(b/a + .5), uint8(a/(samples*samples)*255 + .5)})
			}
		}
	}
	return img
}

// ICO renders every size and packs them into a Windows .ico (classic 32-bit
// bitmap entries, which every Windows version loads).
func ICO(face int, th Theme) []byte {
	var imgs [][]byte
	for _, s := range iconSizes {
		imgs = append(imgs, dib(Render(s, face, th)))
	}
	var out bytes.Buffer
	binary.Write(&out, binary.LittleEndian, [3]uint16{0, 1, uint16(len(imgs))})
	offset := 6 + 16*len(imgs)
	for i, s := range iconSizes {
		binary.Write(&out, binary.LittleEndian, struct {
			W, H, Colors, Reserved uint8
			Planes, Bits           uint16
			Size, Offset           uint32
		}{uint8(s), uint8(s), 0, 0, 1, 32, uint32(len(imgs[i])), uint32(offset)})
		offset += len(imgs[i])
	}
	for _, d := range imgs {
		out.Write(d)
	}
	return out.Bytes()
}

// dib encodes an image as the BITMAPINFOHEADER + BGRA pixels (bottom-up) + AND
// mask that .ico entries use.
func dib(img *image.RGBA) []byte {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	var b bytes.Buffer
	binary.Write(&b, binary.LittleEndian, struct {
		Size                   uint32
		W, H                   int32
		Planes, Bits           uint16
		Compression, SizeImage uint32
		XPels, YPels           int32
		ClrUsed, ClrImportant  uint32
	}{40, int32(w), int32(h * 2), 1, 32, 0, 0, 0, 0, 0, 0})
	for y := h - 1; y >= 0; y-- {
		for x := 0; x < w; x++ {
			c := img.RGBAAt(x, y) // straight alpha, which is what 32-bit icons use
			b.Write([]byte{c.B, c.G, c.R, c.A})
		}
	}
	b.Write(make([]byte, ((w+31)/32*4)*h)) // AND mask: all zero, alpha channel does the work
	return b.Bytes()
}
