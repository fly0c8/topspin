package synth

import (
	"math"

	. "zeroc8.topspin/internal/geom"
)

// Song is a short loop for four voices, in the manner of an Amiga tracker module.
type Song struct {
	bpm    float64
	chords []chord
	lead   [][16]int // per bar: a MIDI note, hold (0) or rest
	bass   [16]int   // 1 = root, 2 = octave up
	kick   string
	snare  string
}
type chord struct {
	bass int
	arp  [3]int
}

const hold, rest = 0, -1

var silent = [16]int{rest, rest, rest, rest, rest, rest, rest, rest, rest, rest, rest, rest, rest, rest, rest, rest}

var (
	am = chord{45, [3]int{69, 72, 76}}
	f  = chord{41, [3]int{65, 69, 72}}
	c  = chord{48, [3]int{67, 72, 76}}
	g  = chord{43, [3]int{67, 71, 74}}
	dm = chord{50, [3]int{65, 69, 74}}
	e  = chord{52, [3]int{68, 71, 76}}
	a  = chord{45, [3]int{69, 73, 76}}
	em = chord{40, [3]int{64, 67, 71}}
)

// MenuTune plays over the title and menus.
var MenuTune = Song{
	bpm:    126,
	chords: []chord{am, f, c, g, am, f, dm, e, am, f, c, g, f, g, am, a},
	lead: [][16]int{
		silent, silent, silent,
		{rest, 0, 0, 0, 0, 0, 0, 0, 74, 0, 76, 0, 79, 0, 80, 0},
		{81, 0, 0, 79, 0, 0, 76, 0, 0, 0, 74, 0, 76, 0, 0, 0},
		{77, 0, 0, 76, 0, 0, 72, 0, 0, 0, 69, 0, 72, 0, 0, 0},
		{74, 0, 0, 77, 0, 0, 81, 0, 0, 0, 79, 0, 77, 0, 74, 0},
		{76, 0, 0, 0, 80, 0, 0, 0, 83, 0, 0, 0, 0, 0, 80, 0},
		{81, 0, 0, 84, 0, 0, 83, 0, 0, 0, 81, 0, 79, 0, 76, 0},
		{77, 0, 0, 81, 0, 0, 79, 0, 0, 0, 77, 0, 76, 0, 72, 0},
		{76, 0, 0, 79, 0, 0, 84, 0, 0, 0, 83, 0, 84, 0, 86, 0},
		{86, 0, 0, 0, 83, 0, 0, 0, 79, 0, 0, 0, 83, 0, 86, 0},
		{84, 0, 0, 81, 0, 0, 77, 0, 84, 0, 0, 81, 0, 0, 77, 0},
		{86, 0, 0, 83, 0, 0, 79, 0, 86, 0, 0, 83, 0, 0, 79, 0},
		{88, 0, 0, 0, 0, 0, 86, 0, 84, 0, 0, 0, 83, 0, 84, 0},
		{85, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	},
	bass:  [16]int{1, 0, 1, 2, 0, 0, 1, 0, 1, 0, 1, 2, 0, 1, 2, 1},
	kick:  "x...x..x..x.....",
	snare: "....x.......x..x",
}

// MatchTune is leaner and quicker, to sit behind a rally.
var MatchTune = Song{
	bpm: 138,
	chords: []chord{em, em, {43, [3]int{62, 67, 71}}, {45, [3]int{64, 69, 73}},
		em, em, {36, [3]int{64, 67, 72}}, {38, [3]int{62, 66, 69}}},
	lead: [][16]int{
		silent, silent, silent, silent,
		{76, 0, rest, 76, 0, rest, 79, 0, 78, 0, 76, 0, 74, 0, 71, 0},
		silent,
		{76, 0, rest, 76, 0, rest, 79, 0, 83, 0, 81, 0, 79, 0, 78, 0},
		{78, 0, 0, 0, 74, 0, 0, 0, 69, 0, 0, 0, rest, 0, 0, 0},
	},
	bass:  [16]int{1, 0, 0, 1, 0, 0, 2, 0, 1, 0, 0, 1, 0, 2, 0, 1},
	kick:  "x..x......x...x.",
	snare: "....x.......x...",
}

func freq(note int) float64 { return 440 * math.Pow(2, float64(note-69)/12) }

// Render plays the song once into left and right channels that loop seamlessly.
func (s *Song) Render() (l, r []float64) {
	step := 60 / s.bpm / 4
	total := int(float64(len(s.chords)*16) * step * Rate)
	l, r = make([]float64, total), make([]float64, total)
	var phA, phB, phL, phK, lpB, lpL, lpH float64
	rng := NewRNG(8)
	note, noteAt, last := rest, 0, -1
	for i := range total {
		t := float64(i) / Rate
		pos := min(int(t/step), len(s.chords)*16-1)
		bar, k := pos/16, pos%16
		in := t - float64(pos)*step
		ch := &s.chords[bar]
		if pos != last {
			last, phK = pos, 0
			if n := s.lead[bar][k]; n != hold {
				note, noteAt = n, i
			}
		}
		// 1: the classic fast arpeggio standing in for chords.
		phA += freq(ch.arp[int(t*50)%3]) / Rate
		gate := 1.0
		if k%4 == 1 {
			gate = 0.45
		}
		arp := pulse(phA, 0.22+0.16*math.Sin(t*0.9)) * 0.085 * gate * math.Exp(-in*4)
		// 2: octave-hopping bass.
		on := k
		for on > 0 && s.bass[on] == 0 {
			on--
		}
		since := float64(k-on)*step + in
		phB += freq(ch.bass+12*(s.bass[on]-1)) / Rate
		saw := 2*Fract(phB) - 1
		lpB += (saw*0.7 + pulse(phB, 0.5)*0.3 - lpB) * (0.05 + 0.22*math.Exp(-since*9))
		bass := lpB * 0.42 * math.Exp(-since*2.2)
		// 3: lead with delayed vibrato.
		lead := 0.0
		if note > 0 {
			age := float64(i-noteAt) / Rate
			phL += freq(note) * (1 + 0.007*math.Sin(t*34)*Clamp01((age-0.14)*6)) / Rate
			lpL += (pulse(phL, 0.36)*0.6 + (2*Fract(phL*1.004)-1)*0.4 - lpL) * 0.28
			lead = lpL * 0.15 * math.Min(age*200, 1) * (0.55 + 0.45*math.Exp(-age*4))
		}
		// 4: drums.
		drum := 0.0
		if s.kick[k] == 'x' {
			phK += (46 + 150*math.Exp(-in*38)) / Rate
			drum += sine(phK) * math.Exp(-in*17) * 0.50
		}
		raw := rng.Range(-1, 1)
		if s.snare[k] == 'x' {
			drum += (raw*0.6 + sine(in*190)*0.5) * math.Exp(-in*22) * 0.26
		}
		lpH += (raw - lpH) * 0.5
		decay := 80.0
		if k%4 == 2 {
			decay = 26
		}
		drum += (raw - lpH) * math.Exp(-in*decay) * 0.055

		l[i] = arp*0.9 + lead*0.45 + bass*0.7 + drum*0.8
		r[i] = arp*0.35 + lead*0.95 + bass*0.7 + drum*0.8
	}
	// Ping-pong echo, wrapped round so that the loop point is seamless.
	d := int(step * 3 * Rate)
	dl, dr := append([]float64(nil), l...), append([]float64(nil), r...)
	for i := range l {
		a, b := (i+total-d)%total, (i+total-2*d)%total
		l[i] = math.Tanh((l[i] + dr[a]*0.22 + dl[b]*0.10) * 1.25)
		r[i] = math.Tanh((r[i] + dl[a]*0.22 + dr[b]*0.10) * 1.25)
	}
	return
}
