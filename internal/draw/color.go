// Package draw has the 2D building blocks: colours, shaded shapes, text and panels.
package draw

import (
	"image/color"

	. "zeroc8.topspin/internal/geom"

	"github.com/hajimehoshi/ebiten/v2"
)

// Color has straight (not premultiplied) components from 0 to 1.
type Color struct{ R, G, B, A float64 }

func Hex(h uint32) Color {
	return Color{float64(h>>16&255) / 255, float64(h>>8&255) / 255, float64(h&255) / 255, 1}
}

var (
	White = Hex(0xffffff)
	Ink   = Hex(0x0a0820)
)

func (c Color) Alpha(a float64) Color { c.A = Clamp01(a); return c }

// Fade multiplies the opacity.
func (c Color) Fade(k float64) Color { c.A = Clamp01(c.A * k); return c }
func (c Color) Shade(k float64) Color {
	return Color{Clamp01(c.R * k), Clamp01(c.G * k), Clamp01(c.B * k), c.A}
}
func Mix(a, b Color, t float64) Color {
	t = Clamp01(t)
	return Color{Lerp(a.R, b.R, t), Lerp(a.G, b.G, t), Lerp(a.B, b.B, t), Lerp(a.A, b.A, t)}
}
func (c Color) Vec() []float32 {
	return []float32{float32(c.R), float32(c.G), float32(c.B), float32(c.A)}
}
func (c Color) scale() (s ebiten.ColorScale) {
	s.Scale(float32(c.R), float32(c.G), float32(c.B), 1)
	s.ScaleAlpha(float32(c.A))
	return
}

// Colour ramps in the style of Amiga copper lists.
var (
	Copper = []uint32{0xfff6c8, 0xffd23e, 0xff8a1e, 0xe8352e, 0xa01a6a, 0x5a1a9a}
	Chrome = []uint32{0xffffff, 0xbfe9ff, 0x52a8f0, 0x1c3f96, 0x9ad8ff, 0xffffff}
)

func ramp(stops []uint32, t float64) Color {
	x := Clamp01(t) * float64(len(stops)-1)
	i := min(int(x), len(stops)-2)
	return Mix(Hex(stops[i]), Hex(stops[i+1]), x-float64(i))
}

// RGBA converts to the standard library's colour type.
func RGBA(c Color) color.NRGBA {
	b := func(x float64) uint8 { return uint8(Clamp01(x)*255 + 0.5) }
	return color.NRGBA{R: b(c.R), G: b(c.G), B: b(c.B), A: b(c.A)}
}
