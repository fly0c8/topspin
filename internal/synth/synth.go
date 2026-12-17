// Package synth makes every sound in the game from arithmetic: effects, crowd and two
// four-channel chip tunes. Nothing is loaded from disk.
package synth

import (
	"math"

	. "zeroc8.topspin/internal/geom"
)

const Rate = 44100

type Sfx int

const (
	HitSoft Sfx = iota
	HitTop
	HitFlat
	HitSuper
	Perfect
	Bounce
	Net
	Toss
	Clap
	Cheer
	Aww
	Fault
	Move
	Select
	Back
	Join
	Game
	Full
	Count
)

func tone(secs float64, f func(t float64) float64) []float64 {
	v := make([]float64, int(secs*Rate))
	for i := range v {
		v[i] = f(float64(i) / Rate)
	}
	return v
}

// noise is low-pass filtered white noise.
type noise struct {
	rng    *RNG
	lp, l2 float64
}

func newNoise(seed uint64) *noise { return &noise{rng: NewRNG(seed)} }
func (n *noise) next(cut float64) float64 {
	n.lp += (n.rng.Range(-1, 1) - n.lp) * cut
	n.l2 += (n.lp - n.l2) * cut
	return n.l2
}

func pulse(ph, duty float64) float64 {
	if Fract(ph) < duty {
		return 1
	}
	return -1
}
func sine(cycles float64) float64 { return math.Sin(cycles * 2 * math.Pi) }

// pock is a racket hit: a pitched knock that drops quickly, with a noisy attack.
func pock(secs, f0, body, snap float64, seed uint64) []float64 {
	n, ph := newNoise(seed), 0.0
	return tone(secs, func(t float64) float64 {
		ph += f0 * (1 + 1.6*math.Exp(-t*90)) / Rate
		b := (sine(ph) + 0.4*sine(ph*2.02)) * math.Exp(-t*body)
		return math.Tanh(b*0.6+n.next(0.65)*math.Exp(-t*160)*snap*1.6) * 0.9
	})
}

// steps plays a run of notes as pulses, the last one ringing on.
func steps(secs, each, duty, vol, decay float64, notes ...float64) []float64 {
	return tone(secs, func(t float64) float64 {
		f := notes[min(int(t/each), len(notes)-1)]
		return pulse(t*f, duty) * vol * math.Exp(-t*decay)
	})
}

// Make renders one effect as mono samples.
func Make(s Sfx) []float64 {
	n := newNoise(uint64(s) + 11)
	switch s {
	case HitSoft:
		return pock(0.16, 330, 42, 0.6, 1)
	case HitTop:
		return pock(0.18, 270, 34, 1.1, 2)
	case HitFlat:
		return pock(0.22, 205, 24, 1.8, 3)
	case HitSuper:
		v := pock(0.9, 120, 9, 2.6, 4)
		for i := range v {
			t := float64(i) / Rate
			v[i] = math.Tanh(v[i] + sine(900*t-620*t*t)*math.Exp(-t*6)*0.22 + n.next(0.25)*math.Exp(-t*5)*1.3)
		}
		return v
	case Perfect:
		return tone(0.4, func(t float64) float64 {
			f := 1975.5
			if t < 0.05 {
				f = 1318.5
			}
			return (sine(t*f) + 0.3*sine(t*f*2)) * math.Exp(-math.Max(t-0.05, 0)*11) * 0.30
		})
	case Bounce:
		v := pock(0.12, 150, 50, 0.5, 5)
		for i := range v {
			v[i] *= 0.7
		}
		return v
	case Net:
		return tone(0.3, func(t float64) float64 { return (n.next(0.18)*2.4 + sine(t*95)*0.4) * math.Exp(-t*18) })
	case Toss:
		return tone(0.2, func(t float64) float64 { return n.next(0.10+t) * math.Max(math.Sin(t*15.7), 0) * 0.35 })
	case Clap:
		return crowd(1.7, 21, 0)
	case Cheer:
		return crowd(2.9, 22, 1)
	case Aww:
		return groan(n)
	case Fault:
		return tone(0.42, func(t float64) float64 {
			f := 277.2
			if t < 0.16 {
				f = 392
			}
			return pulse(t*f, 0.5) * 0.16 * math.Exp(-math.Mod(t, 0.16)*5) * (1 - t/0.42)
		})
	case Move:
		return tone(0.05, func(t float64) float64 { return pulse(t*880, 0.25) * 0.14 * (1 - t/0.05) })
	case Select:
		return steps(0.22, 0.05, 0.3, 0.17, 9, 659.3, 880, 1318.5)
	case Back:
		return steps(0.16, 0.06, 0.3, 0.15, 12, 587.3, 392)
	case Join:
		return steps(0.5, 0.06, 0.28, 0.17, 5, 523.3, 659.3, 784, 1046.5)
	case Game:
		notes := [...]float64{523.3, 523.3, 659.3, 784, 659.3, 1046.5}
		return tone(1.1, func(t float64) float64 {
			i := min(int(t/0.11), 5)
			f, e := notes[i], 1.0
			if i == 5 {
				e = math.Exp(-(t - 0.55) * 5)
			}
			return (pulse(t*f, 0.35) + 0.6*pulse(t*f*1.5, 0.25) + 0.5*pulse(t*f*0.5, 0.5)) * 0.10 * e
		})
	default: // Full
		return tone(0.5, func(t float64) float64 {
			return pulse(t*(440+900*t+25*math.Sin(t*60)), 0.3) * 0.14 * (1 - t/0.5)
		})
	}
}

// groan is a couple of dozen disappointed voices sliding down.
func groan(n *noise) []float64 {
	v := make([]float64, int(1.2*Rate))
	r := NewRNG(5)
	for range 26 {
		f, d, a, ph := r.Range(150, 340), r.Range(0, 0.12), r.Range(0.4, 1), r.Float()
		for i := range v {
			t := float64(i)/Rate - d
			if t <= 0 {
				continue
			}
			ph += f * (1.06 - 0.30*t) / Rate
			v[i] += (sine(ph) + 0.45*sine(2*ph) + 0.2*sine(3*ph)) * math.Min(t*14, 1) * math.Exp(-t*3.2) * a * 0.035
		}
	}
	for i := range v {
		v[i] += n.next(0.06) * 0.2 * math.Abs(v[i])
	}
	return v
}

// crowd is applause made of many separate hand claps, with optional cheering.
func crowd(secs float64, seed uint64, cheer float64) []float64 {
	v := make([]float64, int(secs*Rate))
	r := NewRNG(seed)
	for range 70 {
		period, tone, amp, stop := r.Range(0.13, 0.24), r.Range(0.22, 0.6), r.Range(0.05, 0.16), r.Range(0.55, 1)*secs
		for t := r.Range(0, 0.3); t < stop; t += period * r.Range(0.85, 1.15) {
			n := newNoise(uint64(t*1e5) + 3)
			at := int(t * Rate)
			fade := math.Min(t*5, 1) * (1 - t/secs)
			for i := 0; i < 700 && at+i < len(v); i++ {
				v[at+i] += n.next(tone) * math.Exp(-float64(i)/130) * amp * fade * 1.5
			}
		}
	}
	if cheer == 0 {
		return v
	}
	n, hp := newNoise(seed+1), 0.0
	for i := range v {
		t := float64(i) / Rate
		s := n.next(0.16 + 0.03*math.Sin(t*9))
		hp += (s - hp) * 0.04
		v[i] += (s - hp) * math.Min(t*7, 1) * math.Pow(1-t/secs, 1.4) * cheer * 1.5
	}
	for range 7 { // whistles and whoops
		d, f, l, ph := r.Range(0.1, 1.5), r.Range(900, 2100), r.Range(0.15, 0.4), 0.0
		for i := range int(l * Rate) {
			e := math.Sin(float64(i) / (l * Rate) * math.Pi)
			ph += f * (1 + 0.5*e) / Rate
			if at := int(d*Rate) + i; at < len(v) {
				v[at] += sine(ph) * e * 0.030
			}
		}
	}
	return v
}

// Ambience is a few seconds of murmuring stadium that loops without a seam.
func Ambience() []float64 {
	const size, fade = 6 * Rate, Rate
	a, b := newNoise(77), newNoise(78)
	raw := make([]float64, size+fade)
	for i := range raw {
		t := float64(i) / Rate
		raw[i] = a.next(0.035)*(0.5+0.2*math.Sin(t*2.1)) + b.next(0.10)*0.16*(0.6+0.4*math.Sin(t*5.3))
	}
	for i := range fade {
		raw[i] = Lerp(raw[size+i], raw[i], float64(i)/fade)
	}
	return raw[:size]
}

// Stereo16 interleaves samples as 16-bit little-endian stereo. A nil right copies the left.
func Stereo16(l, r []float64) []byte {
	if r == nil {
		r = l
	}
	out := make([]byte, 0, len(l)*4)
	for i := range l {
		a, b := int16(Clamp(l[i], -1, 1)*32000), int16(Clamp(r[i], -1, 1)*32000)
		out = append(out, byte(a), byte(a>>8), byte(b), byte(b>>8))
	}
	return out
}
