package stage

import (
	"math"
	"sort"

	"zeroc8.topspin/internal/draw"
	. "zeroc8.topspin/internal/geom"
)

// solid is one rounded or flat piece of the world.
type solid struct {
	kind   int // capsule, ellipsoid or face
	a, b   V3  // capsule ends; a is an ellipsoid's centre
	r0, r1 float64
	ax     [3]V3 // ellipsoid axes
	face   [4]V3
	col    draw.Color
	glow   bool
	bias   float64 // moves the solid away from the viewer when sorting
}

const (
	capsule = iota
	ellipsoid
	face
)

func (s *solid) centre() V3 {
	switch s.kind {
	case capsule:
		return Lerp3(s.a, s.b, 0.5)
	case face:
		return Lerp3(Lerp3(s.face[0], s.face[2], 0.5), Lerp3(s.face[1], s.face[3], 0.5), 0.5)
	}
	return s.a
}

func ball(o V3, r float64, c draw.Color) solid { return egg(o, V3{r, r, r}, c) }

// egg is an upright ellipsoid with the given half sizes.
func egg(o, r V3, c draw.Color) solid {
	return solid{kind: ellipsoid, a: o, ax: [3]V3{{r.X, 0, 0}, {0, r.Y, 0}, {0, 0, r.Z}}, col: c}
}
func rod(a, b V3, r0, r1 float64, c draw.Color) solid {
	return solid{kind: capsule, a: a, b: b, r0: r0, r1: r1, col: c}
}

// put draws the solid, its outline grown by the given number of pixels.
func (c *Cam) put(out *draw.Shapes, s *solid, grow float64, col draw.Color, glow bool) {
	switch s.kind {
	case capsule:
		d := s.b.Sub(s.a)
		tilt := 0.0
		if l := d.Len(); l > 1e-6 {
			tilt = -d.Dot(c.Fwd) / l
		}
		out.Capsule(c.Px(s.a), c.Px(s.b), s.r0*c.Scale+grow, s.r1*c.Scale+grow, tilt, col, glow)
	case ellipsoid:
		xx, xy, yy := grow*grow, 0.0, grow*grow
		if grow > 0 {
			// Widening both axes by a fixed amount, near enough for a thin outline.
			k := 2 * grow * c.Scale
			m := (s.ax[0].Len() + s.ax[1].Len() + s.ax[2].Len()) / 3
			xx, yy = xx+k*m, yy+k*m
		}
		for _, a := range s.ax {
			p := c.Dir(a)
			xx += p.X * p.X
			xy += p.X * p.Y
			yy += p.Y * p.Y
		}
		out.Ellipse(c.Px(s.a), xx, xy, yy, col, glow)
	case face:
		if grow == 0 {
			out.Poly([4]V2{c.Px(s.face[0]), c.Px(s.face[1]), c.Px(s.face[2]), c.Px(s.face[3])}, col)
		}
	}
}

// figure draws solids back to front with a dark outline round the whole.
func (c *Cam) figure(out *draw.Shapes, ss []solid, outline float64) {
	sort.SliceStable(ss, func(i, j int) bool {
		return c.Depth(ss[i].centre())+ss[i].bias > c.Depth(ss[j].centre())+ss[j].bias
	})
	if outline > 0 {
		dark := draw.Hex(0x120c24).Alpha(0.85)
		for i := range ss {
			if ss[i].col.A > 0.9 {
				c.put(out, &ss[i], outline, dark.Alpha(1), true)
			}
		}
	}
	for i := range ss {
		c.put(out, &ss[i], 0, ss[i].col, ss[i].glow)
	}
}

// The shadow picture is the court seen from above: shadowPx pixels per metre.
const (
	shadowPx         = 32.0
	shadowX, shadowZ = 16.0, 22.0
	shadowW, shadowH = int(2 * shadowX * shadowPx), int(2 * shadowZ * shadowPx)
)

// shade adds the solid's shadow, cast onto the ground along the sun's direction.
func shade(out *draw.Shapes, s *solid, sun V3) {
	flat := func(p V3) V2 {
		return V2{p.X - sun.X/sun.Y*p.Y, p.Z - sun.Z/sun.Y*p.Y}.Mul(shadowPx)
	}
	at := func(p V3) V2 { return flat(p).Add(V2{shadowX * shadowPx, shadowZ * shadowPx}) }
	switch s.kind {
	case capsule:
		out.Capsule(at(s.a), at(s.b), math.Max(s.r0*shadowPx, 1), math.Max(s.r1*shadowPx, 1), 0, draw.White, true)
	case ellipsoid:
		xx, xy, yy := 0.5, 0.0, 0.5
		for _, a := range s.ax {
			p := flat(a)
			xx += p.X * p.X
			xy += p.X * p.Y
			yy += p.Y * p.Y
		}
		out.Ellipse(at(s.a), xx, xy, yy, draw.White, true)
	case face:
		out.Poly([4]V2{at(s.face[0]), at(s.face[1]), at(s.face[2]), at(s.face[3])}, draw.White)
	}
}

// box returns the faces of an axis-aligned box that the camera can see, already lit.
func (c *Cam) box(t *Theme, o, h V3, col draw.Color) (out []solid) {
	ax := [3]V3{{h.X, 0, 0}, {0, h.Y, 0}, {0, 0, h.Z}}
	for i := range 3 {
		n := ax[i].Mul(-Sign(ax[i].Dot(c.Fwd)))
		if math.Abs(n.Norm().Dot(c.Fwd)) < 1e-6 {
			continue
		}
		u, w := ax[(i+1)%3], ax[(i+2)%3]
		m := o.Add(n)
		out = append(out, solid{kind: face, col: flatLit(t, n.Norm(), col),
			face: [4]V3{m.Sub(u).Sub(w), m.Add(u).Sub(w), m.Add(u).Add(w), m.Sub(u).Add(w)}})
	}
	return
}

// flatLit does for a flat face what the shader does for round ones.
func flatLit(t *Theme, n V3, c draw.Color) draw.Color {
	x := Clamp01((n.Dot(t.sun.Norm()) + 0.12) / 0.87)
	key := x * x * (3 - 2*x) * 1.15
	k := n.Y*0.5 + 0.5
	f := func(c, sky, bounce, sun float64) float64 {
		return math.Sqrt(Clamp01(c * c * (Lerp(bounce, sky, k)*0.95 + sun*key)))
	}
	return draw.Color{R: f(c.R, t.sky.X, t.bounce.X, t.sunCol.X), G: f(c.G, t.sky.Y, t.bounce.Y, t.sunCol.Y),
		B: f(c.B, t.sky.Z, t.bounce.Z, t.sunCol.Z), A: c.A}
}
