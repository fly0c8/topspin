// Package geom holds the small amount of vector maths and randomness the game needs.
package geom

import "math"

type V2 struct{ X, Y float64 }

func (a V2) Add(b V2) V2      { return V2{a.X + b.X, a.Y + b.Y} }
func (a V2) Sub(b V2) V2      { return V2{a.X - b.X, a.Y - b.Y} }
func (a V2) Mul(k float64) V2 { return V2{a.X * k, a.Y * k} }
func (a V2) Dot(b V2) float64 { return a.X*b.X + a.Y*b.Y }
func (a V2) Len() float64     { return math.Hypot(a.X, a.Y) }
func (a V2) Norm() V2 {
	l := a.Len()
	if l < 1e-6 {
		return V2{}
	}
	return a.Mul(1 / l)
}

// Limit shortens the vector to length m if it is longer.
func (a V2) Limit(m float64) V2 {
	if a.Len() > m {
		return a.Norm().Mul(m)
	}
	return a
}

type V3 struct{ X, Y, Z float64 }

func (a V3) Add(b V3) V3      { return V3{a.X + b.X, a.Y + b.Y, a.Z + b.Z} }
func (a V3) Sub(b V3) V3      { return V3{a.X - b.X, a.Y - b.Y, a.Z - b.Z} }
func (a V3) Mul(k float64) V3 { return V3{a.X * k, a.Y * k, a.Z * k} }
func (a V3) Dot(b V3) float64 { return a.X*b.X + a.Y*b.Y + a.Z*b.Z }
func (a V3) Len() float64     { return math.Sqrt(a.Dot(a)) }
func (a V3) Cross(b V3) V3 {
	return V3{a.Y*b.Z - a.Z*b.Y, a.Z*b.X - a.X*b.Z, a.X*b.Y - a.Y*b.X}
}
func (a V3) Norm() V3 {
	l := a.Len()
	if l < 1e-9 {
		return V3{0, 1, 0}
	}
	return a.Mul(1 / l)
}

// XZ is the position on the ground.
func (a V3) XZ() V2 { return V2{a.X, a.Z} }

func Lerp(a, b, t float64) float64 { return a + (b-a)*t }
func Lerp3(a, b V3, t float64) V3  { return a.Add(b.Sub(a).Mul(t)) }
func Clamp(x, lo, hi float64) float64 {
	return math.Max(lo, math.Min(hi, x))
}
func Clamp01(x float64) float64 { return Clamp(x, 0, 1) }

// Smooth is the 0..1 smoothstep curve.
func Smooth(x float64) float64 {
	x = Clamp01(x)
	return x * x * (3 - 2*x)
}

// Approach gives the fraction to move towards a target in dt at an exponential rate.
func Approach(rate, dt float64) float64 { return 1 - math.Exp(-rate*dt) }
func Sign(x float64) float64            { return math.Copysign(1, x) }

// Fract is the fractional part, always in [0, 1).
func Fract(x float64) float64 { return x - math.Floor(x) }

// RNG is a tiny xorshift generator, so that a seed replays the same match everywhere.
type RNG struct{ s uint64 }

func NewRNG(seed uint64) *RNG { return &RNG{seed*0x9E3779B97F4A7C15 | 1} }
func (r *RNG) Float() float64 {
	r.s ^= r.s << 13
	r.s ^= r.s >> 7
	r.s ^= r.s << 17
	return float64(r.s>>40) / (1 << 24)
}
func (r *RNG) Range(a, b float64) float64 { return a + (b-a)*r.Float() }
func (r *RNG) Chance(p float64) bool      { return r.Float() < p }
func (r *RNG) Intn(n int) int             { return min(int(r.Float()*float64(n)), n-1) }

// Gauss is roughly normal with mean 0 and deviation 1, never beyond 3.5.
func (r *RNG) Gauss() float64 {
	s := 0.0
	for range 6 {
		s += r.Float()
	}
	return Clamp((s-3)*1.414, -3.5, 3.5)
}
