package stage

import (
	"math"

	"zeroc8.topspin/internal/draw"
	. "zeroc8.topspin/internal/geom"
	"zeroc8.topspin/internal/tennis"
)

type hair int

const (
	short hair = iota
	ponytail
	cap_
	headband
	beard
	bun
)

// Look is a character's appearance.
type Look struct {
	Name          string
	skin, hairCol uint32
	style         hair
	skirt         bool
	Shirt, shorts uint32
}

var Cast = [...]Look{
	{"VIC VOLLEY", 0xe8b088, 0x4a2a14, headband, false, 0xf2f4f8, 0x2a3660},
	{"LOLA LOBB", 0xc98a5e, 0x24140c, ponytail, true, 0xff7ac0, 0xffffff},
	{"MAX SMASH", 0x8a5634, 0x140c08, short, false, 0x30d0c0, 0x15203a},
	{"RITA RALLY", 0xf0c09a, 0xd8702a, bun, true, 0xb070ff, 0x3a2068},
	{"SVEN SLICE", 0xf4cca8, 0xe8c860, beard, false, 0x60a8ff, 0xf0f0f0},
	{"KIKI KICK", 0x6e4228, 0x100a08, bun, true, 0xffa030, 0x402010},
	{"ACE VENTOSO", 0xd89a6a, 0x2a1810, cap_, false, 0x98e048, 0x283818},
	{"DINA DROP", 0xf0c4a4, 0x1c1c2c, ponytail, true, 0xf0f0ff, 0xe04060},
}

// Players are drawn a little larger than life, as arcade games should.
const size = 1.32

// rig places parts in a player's own space: right, up, forward.
type rig struct {
	out     []solid
	o, r, f V3
}

func (g *rig) dir(v V3) V3 { return g.r.Mul(v.X).Add(V3{0, v.Y, 0}).Add(g.f.Mul(v.Z)) }
func (g *rig) at(v V3) V3  { return g.o.Add(g.dir(v).Mul(size)) }
func (g *rig) egg(p, r V3, yaw float64, c draw.Color) {
	s, k := math.Sincos(yaw)
	g.out = append(g.out, solid{kind: ellipsoid, a: g.at(p), col: c, ax: [3]V3{
		g.dir(V3{k, 0, -s}).Mul(r.X * size), {0, r.Y * size, 0}, g.dir(V3{s, 0, k}).Mul(r.Z * size)}})
}
func (g *rig) orb(p V3, r float64, c draw.Color) { g.egg(p, V3{r, r, r}, 0, c) }
func (g *rig) limb(a, b V3, r0, r1 float64, c draw.Color) {
	g.out = append(g.out, rod(g.at(a), g.at(b), r0*size, r1*size, c))
}

// joint finds the middle of a two-bone limb from a to c bending towards pole, and the end
// it can actually reach. l is the length of each bone.
func joint(a, c V3, l float64, pole V3) (mid, end V3) {
	d := c.Sub(a)
	n := math.Min(d.Len(), l*1.99)
	u := d.Norm()
	h := math.Sqrt(math.Max(l*l-n*n/4, 0))
	side := pole.Sub(u.Mul(pole.Dot(u))).Norm()
	return a.Add(u.Mul(n / 2)).Add(side.Mul(h)), a.Add(u.Mul(n))
}

// pose is where the racket hand is and which way the racket points.
type pose struct{ hand, racket V3 }

func blend(a, b pose, t float64) pose {
	return pose{Lerp3(a.hand, b.hand, t), Lerp3(a.racket, b.racket, t).Norm()}
}

// Person is everything needed to draw one player.
type Person struct {
	Player  *tennis.Player
	Look    *Look
	Shirt   draw.Color
	Toss    float64 // seconds since tossing the ball, negative if not serving
	Serving bool
	Playing bool
	Cheer   float64 // +1 celebrates, -1 sulks
	Time    float64
	Ball    V3
}

func (q *Person) solids(cam *Cam) []solid {
	p, lk := q.Player, q.Look
	zs := p.ZS()
	fwd := V3{0, 0, -zs}
	vel := V3{p.Vel.X, 0, p.Vel.Y}
	speed := vel.Len()
	sf := Clamp01(speed / 5.2)
	swinging := p.Strike >= 0
	armed := p.Armed != tennis.NoShot
	// Turn a little towards the ball and the running direction.
	if d := q.Ball.XZ().Sub(p.Pos.XZ()); !swinging && d.Len() > 0.5 {
		d = d.Norm()
		fwd = fwd.Add(V3{d.X, 0, Clamp(d.Y, -0.3, 0.3)}.Mul(0.45)).Norm()
	}
	if sf > 0.3 && !armed && !swinging {
		fwd = fwd.Add(vel.Norm().Mul(0.8 * sf)).Norm()
	}
	right := V3{-fwd.Z, 0, fwd.X}
	g := &rig{o: p.Pos, r: right, f: fwd, out: make([]solid, 0, 80)}

	wind := 0.0 // how far the racket is taken back
	if armed {
		wind = Smooth(0.55 + p.Charge*0.6)
	}
	diving := p.Lunge > 0 || (p.Recover > 0.12 && swinging && p.Side != tennis.Overhead)
	tossing := q.Toss >= 0
	cheer := q.Cheer
	if q.Playing {
		cheer = 0
	}
	hop, bob := 0.0, 0.0
	if cheer > 0 {
		hop = math.Abs(math.Sin(q.Time*9)) * 0.28
	}
	if speed < 0.6 && q.Playing {
		bob = math.Sin(q.Time*7+p.Pos.X) * 0.018
	}
	crouch := 0.07 + wind*0.07 + sf*0.03
	if diving {
		crouch += 0.20
	}

	// Lean into the movement.
	ld := V3{}
	if speed > 0.1 {
		ld = V3{vel.Dot(right), 0, vel.Dot(fwd)}.Mul(1 / speed)
	}
	lean := ld.Mul(0.16 * sf).Add(V3{0, 0, 0.07})
	if cheer < 0 {
		lean.Z += 0.09
	}
	if diving {
		lean = lean.Add(ld.Mul(0.28))
	}
	run := p.RunPhase
	hip := V3{0, 0.90 - crouch + bob + hop + sf*0.045*math.Cos(run*2), 0}
	chest := hip.Add(V3{lean.X, 0.44, lean.Z})
	neck := hip.Add(V3{lean.X * 1.25, 0.58, lean.Z * 1.2})
	head := neck.Add(V3{lean.X * 0.3, 0.20, lean.Z * 0.3})
	if cheer < 0 {
		head.Z += 0.07
	}

	// Shoulder turn through the swing.
	s := p.Strike
	hs := 1.0
	if p.Side == tennis.Backhand {
		hs = -1
	}
	turn := 0.0
	switch {
	case s >= 0.28:
		turn = Lerp(-0.85, 0, Smooth((s-0.28)/0.25)) * hs
	case s >= tennis.SwingLead:
		turn = Lerp(0.1, -0.85, Smooth((s-0.10)/0.18)) * hs
	case s >= 0:
		turn = Lerp(0.95, 0.1, Smooth(s/0.10)) * hs
	case tossing:
		turn = Smooth(q.Toss/0.4) * 0.8
	default:
		turn = wind * 0.95 * hs
	}
	ts, tc := math.Sincos(turn)
	across := V3{tc, 0, -ts}

	skin, hairC, shorts := draw.Hex(lk.skin), draw.Hex(lk.hairCol), draw.Hex(lk.shorts)
	white, shirt := draw.Hex(0xf6f6f2), q.Shirt

	// Legs.
	for _, side := range [2]float64{-1, 1} {
		ph := run
		if side > 0 {
			ph += math.Pi
		}
		stance := 0.19
		if wind > 0 || tossing {
			stance = 0.25
		}
		stance = Lerp(stance, 0.10, sf)
		foot := V3{side * stance, 0.07 + math.Max(math.Sin(ph), 0)*0.26*sf + hop, 0.02}.Add(ld.Mul(math.Cos(ph) * 0.40 * sf))
		if diving {
			k := -0.35
			if side*ld.X > 0 {
				k = 0.42
			}
			foot = foot.Add(ld.Mul(k))
		}
		if wind > 0 && sf < 0.3 {
			foot.Z -= side * hs * 0.12
		}
		hj := hip.Add(V3{side * 0.095, -0.02, 0})
		knee, foot := joint(hj, foot, 0.445, V3{side * 0.25, 0.1, 1})
		thigh := shorts
		if lk.skirt {
			thigh = skin
		}
		g.limb(hj, knee, 0.088, 0.066, thigh)
		if !lk.skirt {
			g.limb(Lerp3(hj, knee, 0.80), knee, 0.066, 0.064, skin)
		}
		g.limb(knee, foot, 0.066, 0.048, skin)
		g.limb(Lerp3(foot, knee, 0.12), Lerp3(foot, knee, 0.38), 0.056, 0.060, white)
		g.egg(foot.Add(V3{0, -0.045, 0.05}), V3{0.078, 0.036, 0.150}, 0, white)
		g.egg(foot.Add(V3{0, -0.008, 0.05}), V3{0.068, 0.060, 0.135}, 0, shirt.Shade(0.92))
	}

	// Body.
	g.egg(hip.Add(V3{0, 0.03, 0}), V3{0.165, 0.13, 0.125}, turn*0.4, shorts)
	if lk.skirt {
		g.egg(hip.Add(V3{0, -0.06, 0}), V3{0.245, 0.155, 0.215}, turn*0.4, shorts)
	}
	g.egg(Lerp3(hip, chest, 0.42), V3{0.165, 0.21, 0.115}, turn*0.6, shirt)
	g.egg(chest, V3{0.215, 0.20, 0.135}, turn, shirt)
	g.limb(neck.Add(V3{0, -0.04, 0}), neck.Add(V3{0, 0.08, 0}), 0.056, 0.052, skin)

	// Head.
	const hr = 0.172
	g.egg(head, V3{hr * 0.94, hr * 1.06, hr}, 0, skin)
	g.orb(head.Add(V3{0, -0.02, hr * 0.98}), 0.030, skin.Shade(0.94))
	for _, side := range [2]float64{-1, 1} {
		g.egg(head.Add(V3{side * 0.062, 0.025, hr * 0.92}), V3{0.021, 0.032, 0.016}, 0, draw.Hex(0x1a1420))
		g.orb(head.Add(V3{side * hr * 0.92, -0.005, 0}), 0.034, skin)
	}
	// Parts are layered, not cut by each other, so hair belongs behind a face that looks at
	// the viewer and in front of one that looks away. front is how much it looks at them.
	front := Clamp(-g.f.Dot(cam.Fwd)*2.5, -1, 1)
	layer := func(b float64) { g.out[len(g.out)-1].bias = b * 0.4 }
	crown := func(k float64, c draw.Color) {
		g.egg(head.Add(V3{0, 0.072, -0.045}), V3{hr * 1.06 * k, hr * 1.0 * k, hr * 1.03 * k}, 0, c)
		layer(front)
		if front > 0 { // a hairline above the forehead
			g.egg(head.Add(V3{0, 0.118, 0.012}), V3{hr * 0.93 * k, 0.072, hr * 0.88 * k}, 0, c)
			layer(-0.7)
		}
	}
	sway := math.Sin(run) * 0.05 * sf
	switch lk.style {
	case short:
		crown(1, hairC)
	case headband:
		crown(1.05, hairC)
		g.egg(head.Add(V3{0, 0.072, 0.010}), V3{hr * 1.02, 0.040, hr * 1.04}, 0, shirt)
		layer(-0.6 * math.Max(front, 0))
	case ponytail:
		crown(1.03, hairC)
		g.orb(head.Add(V3{0, 0.10, -hr * 1.1}), 0.045, shirt)
		for i := 1; i < 5; i++ {
			t := float64(i)
			g.orb(head.Add(V3{sway * t, 0.10 - 0.062*t + 0.03*t*sf, -hr*1.1 - 0.030*t - 0.03*t*sf}), 0.066-0.007*t, hairC)
		}
	case bun:
		crown(1.03, hairC)
		g.orb(head.Add(V3{0, 0.21, -0.09}), 0.078, hairC)
	case beard:
		crown(1.02, hairC)
		g.egg(head.Add(V3{0, -0.092, 0.050}), V3{hr * 0.78, hr * 0.56, hr * 0.80}, 0, hairC)
		layer(-front * 0.2)
	case cap_:
		g.egg(head.Add(V3{0, -0.01, -0.05}), V3{hr * 0.98, hr * 0.85, hr * 0.95}, 0, hairC)
		layer(front)
		g.egg(head.Add(V3{0, 0.095, -0.018}), V3{hr * 1.07, hr * 0.74, hr * 1.06}, 0, shirt)
		layer(front * 0.9)
		g.egg(head.Add(V3{0, 0.075, hr * 1.05}), V3{hr * 0.80, 0.022, hr * 0.62}, 0, shirt.Shade(0.85))
		layer(-front)
	}

	// Arms and racket.
	cy := Clamp(p.ContactY/size, 0.35, 2.1)
	ready := pose{V3{0.14, 1.02 - crouch, 0.34}, V3{-0.45, 0.75, 0.45}}
	trophy := pose{V3{0.36, 1.46, -0.24}, V3{0.10, 0.55, -0.80}}
	var back, hit, follow pose
	switch p.Side {
	case tennis.Forehand:
		back = pose{V3{0.58, 1.12, -0.30}, V3{0.25, 0.80, -0.55}}
		hit = pose{V3{0.52, cy, 0.36}, V3{0.93, 0.02, 0.30}}
		follow = pose{V3{-0.24, 1.46, 0.28}, V3{-0.60, 0.55, -0.45}}
	case tennis.Backhand:
		back = pose{V3{-0.44, 1.02, -0.14}, V3{-0.45, 0.70, -0.55}}
		hit = pose{V3{-0.46, cy, 0.42}, V3{-0.92, 0.02, 0.35}}
		follow = pose{V3{0.52, 1.42, 0.22}, V3{0.65, 0.65, -0.25}}
	default:
		back = trophy
		hit = pose{V3{0.16, 1.98, 0.20}, V3{0.05, 0.97, 0.22}}
		follow = pose{V3{-0.26, 0.84, 0.42}, V3{-0.25, -0.80, 0.40}}
	}
	var arm pose
	switch {
	case s >= 0.28:
		arm = blend(follow, ready, Smooth((s-0.28)/0.27))
	case s >= tennis.SwingLead:
		arm = blend(hit, follow, Smooth((s-0.10)/0.18))
	case s >= 0:
		arm = blend(back, hit, s*s/0.01)
	case tossing:
		arm = blend(ready, trophy, Smooth(q.Toss/(tennis.TossApex*0.8)))
	case armed:
		arm = blend(ready, back, wind)
	case cheer > 0:
		arm = pose{V3{0.34, 1.92 + hop, 0.10}, V3{0.15, 0.95, 0.10}}
	case cheer < 0:
		arm = pose{V3{0.30, 0.66, 0.14}, V3{0.15, -0.85, 0.45}}
	default:
		sw := math.Cos(run) * 0.16 * sf
		arm = blend(ready, pose{V3{0.36, 0.98, 0.22 + sw}, V3{0.05, 0.55, 0.75}}, sf)
	}
	var off V3
	switch {
	case tossing:
		off = Lerp3(V3{-0.18, 1.0, 0.4}, V3{-0.16, 1.98, 0.26}, Smooth(q.Toss/0.30))
	case s >= 0 && p.Side == tennis.Backhand:
		off = V3{-0.42, 1.25, -0.25}
	case s >= 0:
		off = V3{-0.40, 1.05, 0.20}
	case armed && p.Side == tennis.Backhand:
		off = Lerp3(ready.hand, arm.hand.Add(V3{0.10, 0.06, 0.06}), wind)
	case armed:
		off = V3{-0.36, 1.28, 0.42}
	case cheer > 0:
		off = V3{-0.36, 1.90 + hop, 0.08}
	case cheer < 0:
		off = V3{-0.26, 0.66, 0.12}
	default:
		off = Lerp3(ready.hand.Add(arm.racket.Mul(0.22)), V3{-0.32, 1.0, 0.16 - math.Cos(run)*0.26*sf}, sf)
	}
	for _, side := range [2]float64{1, -1} {
		target := arm.hand
		if side < 0 {
			target = off
		}
		sh := chest.Add(across.Mul(side * 0.215)).Add(V3{0, 0.085, 0})
		elbow, wrist := joint(sh, target, 0.285, V3{side * 0.7, -0.7, -0.35})
		g.limb(sh, elbow, 0.058, 0.048, skin)
		g.limb(elbow, wrist, 0.050, 0.040, skin)
		g.limb(sh, Lerp3(sh, elbow, 0.45), 0.084, 0.076, shirt)
		g.orb(wrist, 0.054, skin)
		if side > 0 {
			g.limb(Lerp3(wrist, elbow, 0.12), Lerp3(wrist, elbow, 0.30), 0.056, 0.056, white)
			g.racket(wrist, arm.racket, shirt)
		}
	}
	return g.out
}

func (g *rig) racket(hand, d V3, c draw.Color) {
	// The face looks along the swing.
	n := V3{0.1, 0, 1}
	n = n.Sub(d.Mul(n.Dot(d))).Norm()
	x := d.Cross(n)
	const rw, rh = 0.165, 0.205
	mid := hand.Add(d.Mul(0.50))
	at := func(u, v float64) V3 { return mid.Add(x.Mul(u * rw)).Add(d.Mul(v * rh)) }
	g.limb(hand.Sub(d.Mul(0.07)), hand.Add(d.Mul(0.13)), 0.026, 0.024, draw.Hex(0x202028))
	for _, u := range [2]float64{-0.5, 0.5} {
		g.limb(hand.Add(d.Mul(0.13)), at(u, -0.86), 0.015, 0.015, c)
	}
	str := draw.Hex(0xf4f6ff).Alpha(0.65)
	for i := -2; i <= 2; i++ {
		u := float64(i) * 0.34
		h := math.Sqrt(1-u*u) * 0.97
		for _, e := range [2][2]V3{{at(u, -h), at(u, h)}, {at(-h, u), at(h, u)}} {
			g.out = append(g.out, solid{kind: capsule, a: g.at(e[0]), b: g.at(e[1]), r0: 0.006, r1: 0.006, col: str, glow: true})
		}
	}
	const seg = 14
	for i := range seg {
		s0, c0 := math.Sincos(float64(i) / seg * 2 * math.Pi)
		s1, c1 := math.Sincos(float64(i+1) / seg * 2 * math.Pi)
		g.limb(at(s0, c0), at(s1, c1), 0.019, 0.019, c)
	}
}
