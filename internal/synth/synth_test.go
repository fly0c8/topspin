package synth

import (
	"math"
	"testing"
)

func level(v []float64) (peak, rms float64) {
	for _, x := range v {
		peak = math.Max(peak, math.Abs(x))
		rms += x * x
	}
	return peak, math.Sqrt(rms / float64(len(v)))
}

func TestEffectsAreClean(t *testing.T) {
	for s := range Count {
		if p, _ := level(Make(s)); math.IsNaN(p) || p < 0.05 || p > 1.6 {
			t.Errorf("effect %d peaks at %.2f", s, p)
		}
	}
	if p, _ := level(Ambience()); !(p > 0.02 && p < 1) {
		t.Errorf("ambience peaks at %.2f", p)
	}
}

func TestSongs(t *testing.T) {
	for _, s := range []*Song{&MenuTune, &MatchTune} {
		if len(s.lead) != len(s.chords) || len(s.kick) != 16 || len(s.snare) != 16 {
			t.Fatal("song patterns do not line up")
		}
		l, r := s.Render()
		_, a := level(l)
		_, b := level(r)
		if !(a > 0.05 && a < 0.4 && b > 0.05 && b < 0.4) {
			t.Errorf("music level %.2f / %.2f", a, b)
		}
	}
}
