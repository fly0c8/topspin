package tennis

import (
	"math"
	"testing"
)

func game(s *Score, team int) (w Won) {
	for range 4 {
		w = s.Point(team)
	}
	return
}

func TestDeuceAndAdvantage(t *testing.T) {
	s := NewScore(Format{6, 1})
	for range 3 {
		s.Point(0)
		s.Point(1)
	}
	if !s.IsDeuce() {
		t.Fatal("40-40 is deuce")
	}
	s.Point(0)
	if s.PointsText(0) != "AD" || s.PointsText(1) != "-" {
		t.Fatal("advantage text", s.PointsText(0), s.PointsText(1))
	}
	s.Point(1)
	if !s.IsDeuce() {
		t.Fatal("back to deuce")
	}
	s.Point(1)
	if s.Stake(1) != WonGame || s.Point(1) != WonGame || s.Games != [2]int{0, 1} {
		t.Fatal("two clear points win the game")
	}
}

func TestSetsAndTieBreak(t *testing.T) {
	s := NewScore(Format{6, 2})
	for range 5 {
		game(&s, 0)
		game(&s, 1)
	}
	if game(&s, 0) != WonGame || game(&s, 1) != WonGame || !s.TieBreak {
		t.Fatal("6-6 goes to a tie-break")
	}
	for range 6 {
		s.Point(0)
	}
	if s.Point(0) != WonSet || s.Sets[0] != [2]int{7, 6} || s.TieBreak {
		t.Fatal("tie-break wins the set 7-6")
	}
	for range 5 {
		game(&s, 0)
	}
	if game(&s, 0) != WonMatch || s.Winner != 0 {
		t.Fatal("two sets win the match")
	}
}

func TestTieBreakServing(t *testing.T) {
	s := NewScore(Format{0, 1})
	for i, want := range []int{0, 1, 1, 2, 2, 3, 3} {
		if s.ServeTurn() != want {
			t.Fatalf("point %d: turn %d, want %d", i, s.ServeTurn(), want)
		}
		s.Point(i % 2)
	}
}

type tally struct {
	points, hits, faults, lunges, perfect, super int
	reasons                                      [5]int
	won                                          [2]int
	secs                                         float64
}

// play runs whole matches between computer players. speed > 0 overrides team 0's legs and
// removes its sloppiness, standing in for a person of that skill.
func play(t *testing.T, doubles bool, surface Surface, skill [2]float64, person bool, n int) (r tally) {
	t.Helper()
	for seed := 1; seed <= n; seed++ {
		m := NewMatch(doubles, surface, Format{3, 1}, uint64(seed*77))
		k := len(m.Players)
		brains, human, in := make([]*Brain, k), make([]bool, k), make([]Input, k)
		for i := range m.Players {
			sk := skill[m.Players[i].Team]
			brains[i] = NewBrain(sk, uint64(seed*31+i))
			if !person || m.Players[i].Team == 1 {
				Handicap(&m.Players[i], sk)
			}
		}
		for m.Phase != Finished {
			if m.Time > 3000 {
				t.Fatal("match never ends")
			}
			for i := range in {
				in[i] = brains[i].Think(m, i, human)
			}
			m.Tick(in)
			for i := range m.Players {
				if p := &m.Players[i]; !(p.Pos.Z*p.ZS() > 0) || math.IsNaN(p.Pos.X) {
					t.Fatal("player left their half", p.Pos)
				}
			}
			if !(m.Ball.P.Y < 40) {
				t.Fatal("ball lost", m.Ball.P)
			}
			for _, e := range m.Events {
				switch e.Kind {
				case EvHit:
					r.hits++
					if e.Perfect {
						r.perfect++
					}
					if e.Super {
						r.super++
					}
				case EvFault:
					r.faults++
				case EvLunge:
					r.lunges++
				case EvPoint:
					r.points++
					r.reasons[e.Reason]++
				}
			}
			m.Events = m.Events[:0]
		}
		r.won[m.Score.Winner]++
		r.secs += m.Time
	}
	return
}

func TestBalance(t *testing.T) {
	for _, c := range []struct {
		name    string
		doubles bool
		surface Surface
		skill   [2]float64
		person  bool
	}{
		{"rookies hard", false, Hard, [2]float64{0.05, 0.05}, false},
		{"mid hard", false, Hard, [2]float64{0.5, 0.5}, false},
		{"mid clay", false, Clay, [2]float64{0.5, 0.5}, false},
		{"mid grass", false, Grass, [2]float64{0.5, 0.5}, false},
		{"mid neon", false, Neon, [2]float64{0.5, 0.5}, false},
		{"legends hard", false, Hard, [2]float64{0.95, 0.95}, false},
		{"mid doubles", true, Hard, [2]float64{0.5, 0.5}, false},
		{"person v rookie", false, Hard, [2]float64{0.1, 0.02}, true},
		{"person v club", false, Hard, [2]float64{0.1, 0.22}, true},
		{"person v tour", false, Hard, [2]float64{0.1, 0.42}, true},
		{"person v legend", false, Hard, [2]float64{0.1, 0.80}, true},
	} {
		r := play(t, c.doubles, c.surface, c.skill, c.person, 24)
		p := float64(r.points)
		pc := func(i Reason) float64 { return math.Round(float64(r.reasons[i]) / p * 100) }
		rally := float64(r.hits) / p
		t.Logf("%-16s rally %4.1f  ace %2.0f%% winner %2.0f%% out %2.0f%% net %2.0f%% df %2.0f%%  fault/pt %.2f lunge/pt %.2f perfect %2.0f%% super/pt %.2f  %4.1f s/pt  won %v",
			c.name, rally, pc(Ace), pc(Winner), pc(Out), pc(IntoNet), pc(DoubleFault), float64(r.faults)/p,
			float64(r.lunges)/p, float64(r.perfect)/float64(r.hits)*100, float64(r.super)/p, r.secs/p, r.won)
		if rally < 2.5 || rally > 18 {
			t.Errorf("%s: rallies average %.1f shots", c.name, rally)
		}
		if pc(DoubleFault) > 12 || pc(Ace) > 30 {
			t.Errorf("%s: serving is out of balance", c.name)
		}
	}
}

func TestSkillMatters(t *testing.T) {
	if r := play(t, false, Hard, [2]float64{0.9, 0.3}, false, 20); r.won[0] < 17 {
		t.Errorf("the better player won only %v", r.won)
	}
}
