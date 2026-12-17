// Package stage shows the court, the stadium and the players from an isometric camera.
package stage

import (
	"math"

	"zeroc8.topspin/internal/draw"
	. "zeroc8.topspin/internal/geom"
)

type View int

const (
	Iso View = iota
	IsoFlipped
	TV
)

// Cam is an orthographic camera. Scale is pixels per metre.
type Cam struct {
	View           View
	Right, Up, Fwd V3
	Target         V3
	W, H, Scale    float64
}

func NewCam(v View, w, h float64) Cam {
	// True isometric: 45 degrees of yaw and 35.26 of pitch. The numbers after them are the
	// half width and half height of the world that has to fit on the screen.
	yaw, pitch, hw, hh := 45.0, 35.264, 15.2, 9.3
	switch v {
	case IsoFlipped:
		yaw = -45
	case TV:
		yaw, pitch, hw, hh = 0, 46, 10, 12.2
	}
	sy, cy := math.Sincos(yaw * math.Pi / 180)
	sp, cp := math.Sincos(pitch * math.Pi / 180)
	c := Cam{View: v, Fwd: V3{-sy * cp, -sp, -cy * cp}, Right: V3{cy, 0, -sy}, Target: V3{0, 0.6, 0}, W: w, H: h}
	if v == TV {
		c.Target.Z = 0.9 // leaves room for the near player above the bottom edge
	}
	c.Up = c.Right.Cross(c.Fwd)
	c.Scale = math.Min(w/(2*hw), h/(2*hh))
	return c
}

// Px projects a point to pixels.
func (c *Cam) Px(p V3) V2 {
	d := p.Sub(c.Target)
	return V2{c.W/2 + d.Dot(c.Right)*c.Scale, c.H/2 - d.Dot(c.Up)*c.Scale}
}

// Dir projects a direction to pixels.
func (c *Cam) Dir(d V3) V2 { return V2{d.Dot(c.Right) * c.Scale, -d.Dot(c.Up) * c.Scale} }

// Depth grows with distance from the viewer.
func (c *Cam) Depth(p V3) float64 { return p.Dot(c.Fwd) }

// UI projects a point to the virtual screen of the interface.
func (c *Cam) UI(p V3, u *draw.UI) V2 {
	s := c.Px(p)
	return V2{s.X / c.W * u.W, s.Y / c.H * u.H}
}

// Ground turns a stick direction (right, down) on the screen into one on the court.
func (c *Cam) Ground(s V2) V2 {
	return c.Right.XZ().Mul(s.X).Sub(c.Fwd.XZ().Norm().Mul(s.Y))
}

// ground is the point of the court plane under the middle of the screen, and how far the
// court moves per pixel to the right and down.
func (c *Cam) ground() (o, dx, dy V2) {
	t := -c.Target.Y / c.Fwd.Y
	o = c.Target.Add(c.Fwd.Mul(t)).XZ()
	dx = c.Right.XZ().Mul(1 / c.Scale)
	dy = c.Fwd.XZ().Norm().Mul(1 / (c.Scale * c.Fwd.Y))
	return
}

// light expresses a theme's light in this camera's view space.
func (c *Cam) light(t *Theme) *draw.Light {
	v := func(d V3) V3 { return V3{d.Dot(c.Right), d.Dot(c.Up), -d.Dot(c.Fwd)} }
	return &draw.Light{Sun: v(t.sun.Norm()), Up: v(V3{0, 1, 0}), SunCol: t.sunCol, Sky: t.sky, Bounce: t.bounce}
}
