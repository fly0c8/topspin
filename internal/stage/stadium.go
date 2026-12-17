package stage

import (
	"math"
	"sort"

	"zeroc8.topspin/internal/draw"
	. "zeroc8.topspin/internal/geom"
	"zeroc8.topspin/internal/tennis"
)

const wallX, wallZ = 12.9, 19.3

// spectator remembers which vertices belong to one person, to make them jump.
type spectator struct {
	from, to int
	phase    float64
}

// stadium is the part of the world that never moves, drawn once for a given camera.
type stadium struct {
	shapes *draw.Shapes
	crowd  []spectator
}

func newStadium(c *Cam, t *Theme) *stadium {
	st := &stadium{shapes: draw.NewShapes()}
	rng := NewRNG(4242)
	wall := draw.Hex(t.wall)
	lip := draw.Mix(wall, draw.White, 0.75)
	// Outward direction, distance of the wall, half length, rows, rise per row. The sides
	// nearest the camera are shallower, so that they never hide the court.
	type side struct {
		out              V3
		dist, half, rise float64
		rows             int
	}
	sides := []side{
		{V3{-1, 0, 0}, wallX, wallZ, 0.52, 14}, {V3{1, 0, 0}, wallX, wallZ, 0.20, 12},
		{V3{0, 0, -1}, wallZ, wallX, 0.52, 14}, {V3{0, 0, 1}, wallZ, wallX, 0.20, 12},
	}
	for i := range sides {
		if sides[i].out.Dot(c.Fwd) < -0.1 {
			sides[i].rise, sides[i].rows = 0.20, 12
		} else {
			sides[i].rise, sides[i].rows = 0.52, 14
		}
	}
	sort.SliceStable(sides, func(i, j int) bool {
		return c.Depth(sides[i].out.Mul(sides[i].dist)) > c.Depth(sides[j].out.Mul(sides[j].dist))
	})
	put := func(ss []solid) {
		for i := range ss {
			c.put(st.shapes, &ss[i], 0, ss[i].col, ss[i].glow)
		}
	}
	for _, s := range sides {
		along := V3{-s.out.Z, 0, s.out.X}
		at := func(u, d, y float64) V3 { return along.Mul(u).Add(s.out.Mul(s.dist + d)).Add(V3{0, y, 0}) }
		dims := func(u, y, d float64) V3 {
			v := along.Mul(u).Add(s.out.Mul(d))
			return V3{math.Abs(v.X), y, math.Abs(v.Z)}
		}
		far := s.rise > 0.3
		h, base := 0.9, 0.1
		if far {
			h, base = 1.15, 0.9
		}
		barrier := func() {
			put(c.box(t, at(0, 0.10, h/2), dims(s.half+0.2, h/2, 0.10), wall))
			put(c.box(t, at(0, 0.10, h+0.03), dims(s.half+0.2, 0.04, 0.13), lip))
		}
		const depth = 0.95
		row := func(r int) {
			y := base + s.rise*float64(r)
			d := 0.7 + depth*(float64(r)+0.5)
			half := s.half + 0.6 + depth*float64(r)
			step := draw.Mix(draw.Hex(t.seats[0]), draw.Hex(0x101020), 0.45+0.12*float64(r%2))
			put(c.box(t, at(0, d, y-0.5), dims(half, 0.5, depth/2), step))
			// Along the row from far to near.
			dir := 1.0
			if along.Dot(c.Fwd) > 0 {
				dir = -1
			}
			for u := -half + 0.5; u < half-0.3; u += 0.68 {
				u := u * dir
				block := math.Round(u / 6.4)
				if math.Abs(u/6.4-block) < 0.075 {
					continue // aisle
				}
				o := at(u, d, y)
				if p := c.Px(o); p.X < -80 || p.Y < -80 || p.X > c.W+80 || p.Y > c.H+80 {
					continue
				}
				seat := c.box(t, at(u, d+0.26, y+0.22), dims(0.27, 0.24, 0.04), draw.Hex(t.seats[int(math.Abs(block))%2]))
				taken := rng.Chance(0.86)
				if far {
					put(seat)
				}
				if taken {
					from := len(st.shapes.V)
					put(fan(rng, at(u+rng.Range(-0.05, 0.05), d, y)))
					st.crowd = append(st.crowd, spectator{from, len(st.shapes.V), rng.Float()})
				}
				if !far {
					put(seat)
				}
			}
		}
		if far {
			for r := s.rows - 1; r >= 0; r-- {
				row(r)
			}
			barrier()
		} else {
			barrier()
			for r := range s.rows {
				row(r)
			}
		}
	}
	return st
}

func fan(r *RNG, o V3) []solid {
	clothes := [...]uint32{0xf4f4f4, 0xe84a4a, 0xf2c63a, 0x3f86e8, 0x46b86a, 0xf08ac0, 0x8a5ad8, 0xf08a3a, 0x58d0d8, 0x2a3a5a, 0xd8d0b8, 0xb02a50}
	skins := [...]uint32{0xf0c8a4, 0xe0ac80, 0xb87c50, 0x8a5838, 0x5e3a26}
	hairs := [...]uint32{0x2a1a10, 0x101014, 0x6a4020, 0xd0a850, 0xa0a0a8, 0xb04a20}
	k := r.Range(0.88, 1.08)
	c := draw.Hex(clothes[r.Intn(len(clothes))])
	top := draw.Hex(hairs[r.Intn(len(hairs))])
	if r.Chance(0.25) {
		top = c
	}
	head := o.Add(V3{0, 0.84 * k, 0})
	return []solid{
		egg(o.Add(V3{0, 0.34 * k, 0}), V3{0.23, 0.36 * k, 0.20}, c),
		egg(head, V3{0.15, 0.17, 0.15}, draw.Hex(skins[r.Intn(len(skins))])),
		egg(head.Add(V3{0, 0.07, 0}), V3{0.16, 0.12, 0.16}, top),
	}
}

// prop is a piece of court furniture. Props are sorted among the players by position.
type prop struct {
	at  V3
	out []solid
}

func props(c *Cam, t *Theme) (out []prop) {
	white, hex := draw.Hex(0xf8f8f4), draw.Hex
	// Boxes are sorted by hand: everything is listed from far to near where it overlaps.
	const ox = -7.9
	box := func(o, h V3, col draw.Color) []solid { return c.box(t, o, h, col) }
	var chair []solid
	for _, dx := range [2]float64{-0.42, 0.42} {
		for _, dz := range [2]float64{-0.42, 0.42} {
			chair = append(chair, box(V3{ox + dx, 0.95, dz}, V3{0.045, 0.95, 0.045}, white)...)
		}
	}
	for _, y := range [3]float64{0.4, 0.8, 1.2} {
		chair = append(chair, box(V3{ox + 0.42, y, 0}, V3{0.03, 0.03, 0.42}, white)...)
	}
	chair = append(chair, box(V3{ox - 0.46, 2.35, 0}, V3{0.04, 0.42, 0.48}, hex(t.wall))...)
	chair = append(chair, box(V3{ox, 1.92, 0}, V3{0.50, 0.05, 0.50}, hex(t.wall))...)
	legs := hex(0xe8e0d0)
	chair = append(chair, egg(V3{ox - 0.1, 2.38, 0}, V3{0.24, 0.40, 0.28}, hex(0x203a78)))
	for _, dz := range [2]float64{-0.13, 0.13} {
		chair = append(chair, rod(V3{ox, 2.06, dz}, V3{ox + 0.48, 2.06, dz}, 0.085, 0.075, legs),
			rod(V3{ox + 0.50, 2.02, dz}, V3{ox + 0.52, 1.52, dz}, 0.07, 0.06, legs))
	}
	chair = append(chair, egg(V3{ox - 0.02, 2.95, 0}, V3{0.19, 0.21, 0.19}, hex(0xe8b088)),
		egg(V3{ox - 0.02, 3.07, 0}, V3{0.21, 0.11, 0.21}, white),
		egg(V3{ox + 0.18, 3.05, 0}, V3{0.16, 0.03, 0.16}, white))
	out = append(out, prop{V3{ox, 0, -0.01}, chair})

	// Benches, towels and drinks coolers.
	for _, s := range [2]float64{-1, 1} {
		z := s * 3.2
		var b []solid
		for _, dz := range [2]float64{-0.8, 0.8} {
			b = append(b, box(V3{-8.6, 0.22, z + dz}, V3{0.22, 0.22, 0.05}, hex(0x383c48))...)
		}
		b = append(b, box(V3{-8.6, 0.46, z}, V3{0.28, 0.05, 1.0}, hex(0xc89858))...)
		towel := hex(0x50b0ff)
		if s > 0 {
			towel = hex(0xff5060)
		}
		b = append(b, box(V3{-8.55, 0.54, z + 0.45}, V3{0.26, 0.035, 0.25}, towel)...)
		out = append(out, prop{V3{-8.6, 0, z}, b})
		z += s * 1.7
		b = append(box(V3{-8.6, 0.28, z}, V3{0.28, 0.28, 0.34}, hex(0xf0f4ff)), box(V3{-8.6, 0.60, z}, V3{0.30, 0.05, 0.36}, hex(0xe03040))...)
		out = append(out, prop{V3{-8.6, 0, z}, b})
	}
	// Ball kids.
	for _, p := range []V3{{7.6, 0, 0.5}, {-11.6, 0, -18.2}, {11.6, 0, -18.2}} {
		at := func(x, y, z float64) V3 { return p.Add(V3{x, y, z}) }
		out = append(out, prop{p, []solid{
			rod(at(-0.12, 0.10, 0.12), at(-0.10, 0.34, 0.02), 0.08, 0.09, hex(0x283050)),
			rod(at(0.12, 0.10, 0.12), at(0.10, 0.34, 0.02), 0.08, 0.09, hex(0x283050)),
			egg(at(0, 0.58, 0), V3{0.20, 0.30, 0.18}, hex(0xffc83a)),
			egg(at(0, 1.04, 0.02), V3{0.17, 0.18, 0.17}, hex(0xd89a6a)),
			egg(at(0, 1.13, 0), V3{0.18, 0.12, 0.18}, hex(t.wall).Shade(1.5)),
		}})
	}
	return
}

func netSolids(t *Theme) (out []solid) {
	weave := draw.Hex(t.net)
	line := func(a, b V3, r, alpha float64) {
		out = append(out, solid{kind: capsule, a: a, b: b, r0: r, r1: r, col: weave.Alpha(alpha), glow: true})
	}
	const steps = 16
	x := func(i int) float64 { return Lerp(-tennis.NetPost, tennis.NetPost, float64(i)/steps) }
	for i := range steps {
		x0, x1 := x(i), x(i+1)
		h0, h1 := tennis.NetHeight(x0), tennis.NetHeight(x1)
		out = append(out, solid{kind: face, col: weave.Alpha(0.22),
			face: [4]V3{{x0, 0.03, 0}, {x1, 0.03, 0}, {x1, h1, 0}, {x0, h0, 0}}})
		for k := range 6 {
			f := 0.05 + float64(k)*0.16
			line(V3{x0, h0 * f, 0}, V3{x1, h1 * f, 0}, 0.011, 0.5)
		}
	}
	for x := -tennis.NetPost; x <= tennis.NetPost; x += 0.16 {
		line(V3{x, 0.03, 0}, V3{x, tennis.NetHeight(x), 0}, 0.011, 0.5)
	}
	white := draw.Hex(0xf8f8f4)
	for i := range steps {
		x0, x1 := x(i), x(i+1)
		out = append(out, rod(V3{x0, tennis.NetHeight(x0) - 0.04, 0}, V3{x1, tennis.NetHeight(x1) - 0.04, 0}, 0.058, 0.058, white))
	}
	out = append(out, rod(V3{0, 0.04, 0}, V3{0, tennis.NetH - 0.05, 0}, 0.035, 0.035, white))
	for _, s := range [2]float64{-1, 1} {
		p := s * (tennis.NetPost + 0.05)
		out = append(out, rod(V3{p, 0.05, 0}, V3{p, 1.10, 0}, 0.065, 0.065, draw.Hex(0x2a3040)),
			ball(V3{p, 1.18, 0}, 0.09, draw.Hex(0xffd23e)))
	}
	return
}
