package draw

import (
	"bytes"
	_ "embed"
	"math"

	. "zeroc8.topspin/internal/geom"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

//go:embed fonts/RussoOne.ttf
var russoOne []byte

//go:embed fonts/PressStart2P.ttf
var pressStart []byte

//go:embed panel.kage
var panelSrc []byte

// Face picks a typeface.
type Face int

const (
	Sport Face = iota // bold sporty face for most of the interface
	Pixel             // 8x8 pixel face for the retro touches
)

type faceKey struct {
	f    Face
	size float64
}
type maskKey struct {
	s    string
	size int
}

// UI draws in a virtual screen 720 units high, whatever the size of the window.
type UI struct {
	W, H    float64
	Scale   float64
	dst     *ebiten.Image
	sources [2]*text.GoTextFaceSource
	faces   map[faceKey]*text.GoTextFace
	masks   map[maskKey]*ebiten.Image
	panel   *ebiten.Shader
}

func NewUI() *UI {
	u := &UI{faces: map[faceKey]*text.GoTextFace{}, masks: map[maskKey]*ebiten.Image{}, panel: MustShader(panelSrc)}
	for i, data := range [][]byte{russoOne, pressStart} {
		src, err := text.NewGoTextFaceSource(bytes.NewReader(data))
		if err != nil {
			panic(err) // fonts are built in
		}
		u.sources[i] = src
	}
	return u
}

// Begin sets the image to draw on.
func (u *UI) Begin(dst *ebiten.Image) {
	u.dst = dst
	u.Resize(dst.Bounds().Dx(), dst.Bounds().Dy())
}

// Resize fits the virtual screen. Narrow windows get a taller one instead of clipped menus.
func (u *UI) Resize(w, h int) {
	u.Scale = math.Max(0.1, math.Min(float64(h)/720, float64(w)/1060))
	u.W, u.H = float64(w)/u.Scale, float64(h)/u.Scale
}

func (u *UI) face(f Face, size float64) *text.GoTextFace {
	px := math.Round(size*u.Scale*2) / 2
	k := faceKey{f, px}
	if u.faces[k] == nil {
		u.faces[k] = &text.GoTextFace{Source: u.sources[f], Size: px}
	}
	return u.faces[k]
}

// Width of a line of text in virtual units.
func (u *UI) Width(f Face, s string, size float64) float64 {
	return text.Advance(s, u.face(f, size)) / u.Scale
}

// top converts the top of a size-high box to the line top that centres capitals in it.
func top(fc *text.GoTextFace, y float64) float64 {
	m := fc.Metrics()
	return y + (fc.Size+m.CapHeight)/2 - m.HAscent
}

func (u *UI) textAt(f Face, s string, x, y, size, align, zoom float64, c Color) {
	fc := u.face(f, size)
	op := &text.DrawOptions{}
	op.GeoM.Translate(-text.Advance(s, fc)*align, top(fc, -fc.Size/2))
	op.GeoM.Scale(zoom, zoom)
	op.GeoM.Translate(x*u.Scale, (y+size/2)*u.Scale)
	op.ColorScale = c.scale()
	if zoom != 1 {
		op.Filter = ebiten.FilterLinear
	}
	text.Draw(u.dst, s, fc, op)
}

// Text writes a line whose box starts at y and is size high. align is 0 for left, 0.5 for
// centred and 1 for right.
func (u *UI) Text(f Face, s string, x, y, size, align float64, c Color) {
	u.textAt(f, s, x, y, size, align, 1, c)
}

// Label is text with a drop shadow, for use over the court. zoom enlarges it about its centre.
func (u *UI) Label(f Face, s string, x, y, size, align float64, c Color) {
	u.LabelZoom(f, s, x, y, size, align, 1, c)
}
func (u *UI) LabelZoom(f Face, s string, x, y, size, align, zoom float64, c Color) {
	o := math.Max(size*0.07, 1.5)
	u.textAt(f, s, x+o, y+o, size, align, zoom, Hex(0x00000c).Alpha(c.A*0.65))
	u.textAt(f, s, x, y, size, align, zoom, c)
}

// Mask is white text on an image of its own, for effects that need whole words.
func (u *UI) Mask(s string, size float64) (*ebiten.Image, float64) {
	fc := u.face(Sport, size)
	k := maskKey{s, int(fc.Size * 2)}
	if u.masks[k] == nil {
		if len(u.masks) > 80 {
			for k, m := range u.masks {
				m.Deallocate()
				delete(u.masks, k)
			}
		}
		img := ebiten.NewImage(int(text.Advance(s, fc))+8, int(fc.Size*1.3))
		op := &text.DrawOptions{}
		op.GeoM.Translate(4, top(fc, fc.Size*0.15))
		text.Draw(img, s, fc, op)
		u.masks[k] = img
	}
	return u.masks[k], fc.Size
}

// Headline is an extruded word filled with a colour ramp. shine is where a highlight sweeps,
// from 0 at the top to 1 at the bottom.
func (u *UI) Headline(s string, x, y, size, align, zoom float64, stops []uint32, a, shine float64) {
	if s == "" || a <= 0 {
		return
	}
	m, px := u.Mask(s, size)
	w, h := float64(m.Bounds().Dx()), float64(m.Bounds().Dy())
	ox := x*u.Scale - (w-8)*align*zoom - 4*zoom
	oy := (y+size/2)*u.Scale - h/2*zoom
	stamp := func(dx, dy float64, c Color) {
		op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
		op.GeoM.Scale(zoom, zoom)
		op.GeoM.Translate(ox+dx, oy+dy)
		op.ColorScale = c.scale()
		u.dst.DrawImage(m, op)
	}
	depth := Clamp(px*0.10, 3, 14*u.Scale)
	steps := max(int(depth), 2)
	for i := steps; i > 0; i-- {
		k := float64(i) / float64(steps)
		stamp(depth*k*0.7, depth*k, Mix(Hex(0x2a1060), Hex(0x080418), k).Alpha(a))
	}
	e := 1.5 * u.Scale
	for _, o := range [4]V2{{-e, 0}, {e, 0}, {0, -e}, {0, e}} {
		stamp(o.X, o.Y, Hex(0x100828).Alpha(a))
	}
	const bands = 28
	var v []ebiten.Vertex
	var idx []uint16
	for i := range bands + 1 {
		t := float64(i) / bands
		// Capitals fill the middle 55% of the mask.
		g := (t - 0.5) / 0.55
		c := ramp(stops, g+0.5)
		c = Mix(c, White, 0.75*Clamp01(1-math.Abs(g+0.5-shine)*5))
		for _, sx := range [2]float64{0, w} {
			v = append(v, ebiten.Vertex{
				DstX: float32(ox + sx*zoom), DstY: float32(oy + t*h*zoom), SrcX: float32(sx), SrcY: float32(t * h),
				ColorR: float32(c.R), ColorG: float32(c.G), ColorB: float32(c.B), ColorA: float32(a),
			})
		}
		if i < bands {
			n := uint16(i * 2)
			idx = append(idx, n, n+1, n+2, n+1, n+3, n+2)
		}
	}
	u.dst.DrawTriangles(v, idx, m, &ebiten.DrawTrianglesOptions{Filter: ebiten.FilterLinear})
}

// Panel is a rounded rectangle with a colour at each corner: top left, top right, bottom
// right, bottom left.
func (u *UI) Panel(x, y, w, h, r float64, c [4]Color, blend ebiten.Blend) {
	k := u.Scale
	x, y, w, h, r = x*k, y*k, w*k, h*k, math.Min(r*k, math.Min(w, h)*k/2)
	var v [4]ebiten.Vertex
	for i, q := range [4]V2{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
		px, py := q.X*(w/2+1), q.Y*(h/2+1)
		v[i] = ebiten.Vertex{
			DstX: float32(x + w/2 + px), DstY: float32(y + h/2 + py), SrcX: float32(r),
			ColorR: float32(c[i].R), ColorG: float32(c[i].G), ColorB: float32(c[i].B), ColorA: float32(c[i].A),
			Custom0: float32(px), Custom1: float32(py), Custom2: float32(w / 2), Custom3: float32(h / 2),
		}
	}
	u.dst.DrawTrianglesShader(v[:], []uint16{0, 1, 2, 0, 2, 3}, u.panel, &ebiten.DrawTrianglesShaderOptions{Blend: blend})
}

func (u *UI) Round(x, y, w, h, r float64, c Color) {
	u.Panel(x, y, w, h, r, [4]Color{c, c, c, c}, ebiten.BlendSourceOver)
}

// GradV fills from a at the top to b at the bottom.
func (u *UI) GradV(x, y, w, h, r float64, a, b Color) {
	u.Panel(x, y, w, h, r, [4]Color{a, a, b, b}, ebiten.BlendSourceOver)
}
func (u *UI) GradH(x, y, w, h, r float64, a, b Color) {
	u.Panel(x, y, w, h, r, [4]Color{a, b, b, a}, ebiten.BlendSourceOver)
}

// Glow is GradV that adds light to what is behind it.
func (u *UI) Glow(x, y, w, h float64, a, b Color) {
	u.Panel(x, y, w, h, 0, [4]Color{a, a, b, b}, ebiten.BlendLighter)
}
func (u *UI) Circle(x, y, r float64, c Color) { u.Round(x-r, y-r, 2*r, 2*r, r, c) }

// Button draws a round controller button: A, B, X, Y, or the directional pad with its
// horizontal ("-") or vertical ("|") arm lit.
func (u *UI) Button(letter string, x, y, r float64) {
	c := Hex(0x5a6078)
	switch letter {
	case "A":
		c = Hex(0x3fbf3f)
	case "B":
		c = Hex(0xe03c3c)
	case "X":
		c = Hex(0x2f7fe0)
	case "Y":
		c = Hex(0xf0b41e)
	}
	u.Circle(x, y+r*0.14, r, c.Shade(0.45))
	u.Circle(x, y, r, c)
	u.Circle(x, y-r*0.12, r*0.80, Mix(c, White, 0.16))
	if letter == "-" || letter == "|" {
		h, v := White, White.Alpha(0.35)
		if letter == "|" {
			h, v = v, h
		}
		u.Round(x-r*0.22, y-r*0.70, r*0.44, r*1.16, r*0.1, v)
		u.Round(x-r*0.58, y-r*0.34, r*1.16, r*0.44, r*0.1, h)
		return
	}
	u.Text(Sport, letter, x, y-r*0.72, r*1.4, 0.5, White)
}
