package stage

import (
	"math"

	"zeroc8.topspin/internal/draw"
	. "zeroc8.topspin/internal/geom"

	"github.com/hajimehoshi/ebiten/v2"
)

// Particle is a soft dot that flies and fades.
type Particle struct {
	P, V       V3
	G          float64
	age, Life  float64
	Size, Grow float64
	Col        draw.Color
	Glow       bool
}

type trailDot struct {
	p V3
	c draw.Color
	w float64
}

// FX holds particles and the ball's light trail.
type FX struct {
	parts []Particle
	trail []trailDot
	RNG   *RNG
}

func (f *FX) Add(p Particle) {
	if len(f.parts) < 1400 {
		f.parts = append(f.parts, p)
	}
}

// Burst throws sparks in all directions.
func (f *FX) Burst(p V3, n int, speed float64, c draw.Color) {
	r := f.RNG
	for range n {
		d := V3{r.Gauss(), r.Gauss()*0.8 + 0.5, r.Gauss()}.Norm()
		f.Add(Particle{P: p, V: d.Mul(speed * r.Range(0.3, 1)), G: 6, Life: r.Range(0.18, 0.45),
			Size: r.Range(0.07, 0.17), Grow: -0.2, Col: draw.Mix(c, draw.White, r.Float()*0.5), Glow: true})
	}
}

// Dust puffs along the ground.
func (f *FX) Dust(p V3, n int, k float64, c draw.Color) {
	r := f.RNG
	for range n {
		s, co := math.Sincos(r.Range(0, 2*math.Pi))
		v := r.Range(0.5, 1.8) * k
		f.Add(Particle{P: p.Add(V3{0, 0.06, 0}), V: V3{co * v, r.Range(0.3, 1.5) * k, s * v}, G: 1.5,
			Life: r.Range(0.30, 0.65), Size: r.Range(0.08, 0.20) * math.Max(k, 0.7), Grow: 0.8,
			Col: draw.Mix(c, draw.White, r.Float()*0.25).Alpha(0.5)})
	}
}

func (f *FX) Confetti() {
	r := f.RNG
	c := [...]uint32{0xff4060, 0xffd040, 0x40d0ff, 0x70ff60, 0xff70e0, 0xffffff}[r.Intn(6)]
	f.Add(Particle{P: V3{r.Range(-11, 11), r.Range(5, 9), r.Range(-11, 11)},
		V: V3{r.Range(-1, 1), r.Range(-1.5, 0), r.Range(-1, 1)}, G: 1.2, Life: r.Range(2, 3.5),
		Size: r.Range(0.10, 0.18), Col: draw.Hex(c)})
}

func (f *FX) Trail(p V3, c draw.Color, w float64) { f.trail = append(f.trail, trailDot{p, c, w}) }

// TrimTrail keeps the newest n points.
func (f *FX) TrimTrail(n int) {
	if len(f.trail) > n {
		f.trail = append(f.trail[:0], f.trail[len(f.trail)-n:]...)
	}
}
func (f *FX) TrailLen() int { return len(f.trail) }

func (f *FX) Update(dt float64) {
	live := f.parts[:0]
	for _, q := range f.parts {
		q.age += dt
		if q.age >= q.Life {
			continue
		}
		q.V.Y -= q.G * dt
		q.V = q.V.Mul(math.Max(1-1.6*dt, 0))
		q.P = q.P.Add(q.V.Mul(dt))
		if q.P.Y < 0.03 {
			q.P.Y = 0.03
			q.V = q.V.Mul(0.5)
		}
		q.Size = math.Max(q.Size+q.Grow*q.Size*dt*2, 0.01)
		live = append(live, q)
	}
	f.parts = live
}

var dot, whiteDot *ebiten.Image

func makeDots() {
	const n = 64
	pix := make([]byte, n*n*4)
	for y := range n {
		for x := range n {
			d := math.Hypot(float64(x)-31.5, float64(y)-31.5) / 32
			v := byte(255 * math.Pow(Clamp01(1-d), 1.3))
			for k := range 4 {
				pix[(y*n+x)*4+k] = v
			}
		}
	}
	dot = ebiten.NewImage(n, n)
	dot.WritePixels(pix)
	whiteDot = ebiten.NewImage(3, 3)
	whiteDot.Fill(draw.RGBA(draw.White))
}

func (f *FX) draw(dst *ebiten.Image, c *Cam) {
	if dot == nil {
		makeDots()
	}
	for _, glow := range [2]bool{false, true} {
		var v []ebiten.Vertex
		var idx []uint32
		for i := range f.parts {
			q := &f.parts[i]
			if q.Glow != glow {
				continue
			}
			p, r := c.Px(q.P), q.Size*c.Scale
			a := q.Col.A * math.Sqrt(1-q.age/q.Life)
			n := uint32(len(v))
			for _, k := range [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
				v = append(v, ebiten.Vertex{DstX: float32(p.X + k[0]*r), DstY: float32(p.Y + k[1]*r),
					SrcX: float32(32 + k[0]*32), SrcY: float32(32 + k[1]*32),
					ColorR: float32(q.Col.R), ColorG: float32(q.Col.G), ColorB: float32(q.Col.B), ColorA: float32(a)})
			}
			idx = append(idx, n, n+1, n+2, n, n+2, n+3)
		}
		op := &ebiten.DrawTrianglesOptions{Filter: ebiten.FilterLinear}
		if glow {
			op.Blend = ebiten.BlendLighter
		}
		if len(idx) > 0 {
			dst.DrawTriangles32(v, idx, dot, op)
		}
	}
	// The trail is a ribbon that widens towards the ball.
	n := len(f.trail)
	if n < 3 {
		return
	}
	var v []ebiten.Vertex
	var idx []uint32
	for i, q := range f.trail {
		a, b := c.Px(f.trail[max(i-1, 0)].p), c.Px(f.trail[min(i+1, n-1)].p)
		d := b.Sub(a).Norm()
		k := float64(i+1) / float64(n)
		side := V2{-d.Y, d.X}.Mul(q.w * k * c.Scale)
		p := c.Px(q.p)
		for _, s := range [2]float64{-1, 1} {
			e := p.Add(side.Mul(s))
			v = append(v, ebiten.Vertex{DstX: float32(e.X), DstY: float32(e.Y), SrcX: 1.5, SrcY: 1.5,
				ColorR: float32(q.c.R), ColorG: float32(q.c.G), ColorB: float32(q.c.B), ColorA: float32(k * k * 0.75)})
		}
		if i > 0 {
			m := uint32(i * 2)
			idx = append(idx, m-2, m-1, m, m-1, m+1, m)
		}
	}
	dst.DrawTriangles32(v, idx, whiteDot, &ebiten.DrawTrianglesOptions{Blend: ebiten.BlendLighter})
}
