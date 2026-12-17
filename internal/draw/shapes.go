package draw

import (
	_ "embed"
	"math"

	. "zeroc8.topspin/internal/geom"

	"github.com/hajimehoshi/ebiten/v2"
)

//go:embed shapes.kage
var shapesSrc []byte

// Light is how shapes are lit. Directions are in view space: right, up, towards the viewer.
type Light struct {
	Sun, Up             V3
	SunCol, Sky, Bounce V3
}

// Shapes collects shaded shapes and draws them in order with a single call.
type Shapes struct {
	V      []ebiten.Vertex
	I      []uint32
	shader *ebiten.Shader
}

func MustShader(src []byte) *ebiten.Shader {
	s, err := ebiten.NewShader(src)
	if err != nil {
		panic(err) // shaders are built in, so this is a programming error
	}
	return s
}

var shapesShader *ebiten.Shader

func NewShapes() *Shapes {
	if shapesShader == nil {
		shapesShader = MustShader(shapesSrc)
	}
	return &Shapes{shader: shapesShader}
}

func (s *Shapes) Reset() { s.V, s.I = s.V[:0], s.I[:0] }

// Append copies another batch, moved by (dx, dy).
func (s *Shapes) Append(o *Shapes, dx, dy float32) {
	base := uint32(len(s.V))
	for _, v := range o.V {
		v.DstX += dx
		v.DstY += dy
		s.V = append(s.V, v)
	}
	for _, i := range o.I {
		s.I = append(s.I, i+base)
	}
}

func (s *Shapes) quad(p [4]V2, uv [4]V2, src V2, c Color, l, w float64) {
	n := uint32(len(s.V))
	for i := range 4 {
		s.V = append(s.V, ebiten.Vertex{
			DstX: float32(p[i].X), DstY: float32(p[i].Y), SrcX: float32(src.X), SrcY: float32(src.Y),
			ColorR: float32(c.R), ColorG: float32(c.G), ColorB: float32(c.B), ColorA: float32(c.A),
			Custom0: float32(uv[i].X), Custom1: float32(uv[i].Y), Custom2: float32(l), Custom3: float32(w),
		})
	}
	s.I = append(s.I, n, n+1, n+2, n, n+2, n+3)
}

func flag(k float64, glow bool) float64 {
	if glow {
		return k + 10
	}
	return k
}

// Capsule joins two screen points with radii r0 and r1. tilt is how steeply its axis points
// towards the viewer at the b end, from -1 to 1.
func (s *Shapes) Capsule(a, b V2, r0, r1, tilt float64, c Color, glow bool) {
	if r0 < 0.01 {
		return
	}
	d := b.Sub(a)
	l := d.Len()
	dir := V2{1, 0}
	if l > 1e-4 {
		dir = d.Mul(1 / l)
	}
	perp := V2{-dir.Y, dir.X}
	m := math.Max(r0, r1) + 3
	at := func(x, y float64) (V2, V2) {
		return a.Add(dir.Mul(x)).Add(perp.Mul(y)), V2{x / r0, y / r0}
	}
	var p, uv [4]V2
	p[0], uv[0] = at(-r0-3, -m)
	p[1], uv[1] = at(l+r1+3, -m)
	p[2], uv[2] = at(l+r1+3, m)
	p[3], uv[3] = at(-r0-3, m)
	// Screen y points down, view space y up.
	s.quad(p, uv, V2{dir.X, -dir.Y}.Mul(2+Clamp(tilt, -0.95, 0.95)), c, l/r0, flag(r1/r0, glow))
	s.flipY()
}

// flipY turns the last quad's across-axis to match view space, where y points up.
func (s *Shapes) flipY() {
	for i := len(s.V) - 4; i < len(s.V); i++ {
		s.V[i].Custom1 = -s.V[i].Custom1
	}
}

// Ellipse draws an ellipsoid whose outline is the ellipse with covariance (xx, xy, yy).
func (s *Shapes) Ellipse(o V2, xx, xy, yy float64, c Color, glow bool) {
	mid, dif := (xx+yy)/2, math.Hypot((xx-yy)/2, xy)
	ra, rb := math.Sqrt(mid+dif), math.Sqrt(math.Max(mid-dif, 0.01))
	ang := 0.5 * math.Atan2(2*xy, xx-yy)
	dir := V2{math.Cos(ang), math.Sin(ang)}
	perp := V2{-dir.Y, dir.X}
	ka, kb := 1+3/ra, 1+3/rb
	var p, uv [4]V2
	for i, q := range [4]V2{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
		uv[i] = V2{q.X * ka, q.Y * kb}
		p[i] = o.Add(dir.Mul(uv[i].X * ra)).Add(perp.Mul(uv[i].Y * rb))
	}
	s.quad(p, uv, V2{dir.X, -dir.Y}.Mul(2), c, 0, flag(1, glow))
	s.flipY()
}

// Poly draws a flat four-cornered face in exactly the given colour.
func (s *Shapes) Poly(p [4]V2, c Color) { s.quad(p, [4]V2{}, V2{2, 0}, c, 0, 11) }

func vec(v V3) []float32 { return []float32{float32(v.X), float32(v.Y), float32(v.Z)} }

func (s *Shapes) Draw(dst *ebiten.Image, l *Light, soft float64) {
	if len(s.I) == 0 {
		return
	}
	dst.DrawTrianglesShader32(s.V, s.I, s.shader, &ebiten.DrawTrianglesShaderOptions{
		Uniforms: map[string]any{
			"Sun": vec(l.Sun), "Up": vec(l.Up), "SunCol": vec(l.SunCol), "Sky": vec(l.Sky),
			"Bounce": vec(l.Bounce), "Soft": float32(soft),
		},
	})
}
