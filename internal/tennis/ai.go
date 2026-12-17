package tennis

import (
	"math"

	. "zeroc8.topspin/internal/geom"
)

// Brain plays for the computer. It sees the same match as a person and produces the same
// Input, so it obeys the same speed, reach and timing rules. Everything about how well it
// plays comes from one skill number between 0 and 1.
type Brain struct {
	skill     float64
	rng       *RNG
	seen      int
	thinkAt   float64
	plan      *plan
	rushing   bool
	serveWait float64
	strikeAt  float64
	serveAim  float64
}

type plan struct {
	stand         V2
	contact       float64
	shot          Shot
	aim           V2
	hold, release float64
}

func NewBrain(skill float64, seed uint64) *Brain {
	return &Brain{skill: skill, rng: NewRNG(seed), thinkAt: math.Inf(1), serveWait: 0.8, strikeAt: TossApex}
}

// Handicap sets a player's legs and steadiness to match a skill.
func Handicap(p *Player, skill float64) {
	p.Speed = Lerp(4.5, 6.1, skill)
	p.Sloppy = Lerp(0.75, 0.12, skill)
}

// Think decides this tick's input for player me. human tells which players are people:
// a computer partner leaves close calls to them.
func (b *Brain) Think(m *Match, me int, human []bool) Input {
	if m.Phase == Serving && m.Server == me {
		return b.serve(m)
	}
	if m.Phase != Rally {
		b.plan, b.rushing, b.seen = nil, false, m.FlightID
		return Input{}
	}
	if b.seen != m.FlightID {
		b.seen = m.FlightID
		delay := 0.02
		if m.Ball.Bounces == 0 {
			delay = Lerp(0.50, 0.17, b.skill)
			if m.Ball.Serve {
				delay += Lerp(0.16, 0.08, b.skill) // a serve has to be read first
			}
		}
		b.thinkAt = m.Time + delay*b.rng.Range(0.8, 1.2)
	}
	if m.Time >= b.thinkAt {
		b.thinkAt = math.Inf(1)
		b.plan = nil
		if m.CanHit(me) && b.mine(m, me, human) {
			b.plan = b.makePlan(m, me)
		}
	}
	if !m.CanHit(me) {
		b.plan = nil
	}

	p := &m.Players[me]
	var in Input
	var target V2
	if pl := b.plan; pl != nil {
		left := pl.contact - m.Time
		in.Aim = pl.aim
		in.Super = p.Meter >= 1 && b.skill > 0.25
		if left < pl.hold && left > pl.release {
			in.Held = pl.shot
			if p.Armed == NoShot {
				in.Pressed = pl.shot
			}
		}
		target = pl.stand
	} else {
		target = b.home(m, me)
	}
	if d := target.Sub(p.Pos.XZ()); d.Len() > 0.12 {
		in.Move = d.Limit(0.7).Mul(1 / 0.7)
	}
	return in
}

func (b *Brain) serve(m *Match) Input {
	in := Input{}
	if m.Toss < 0 {
		if m.PhaseT < 0.05 {
			b.serveWait = b.rng.Range(0.5, 1.0)
			b.serveAim = b.rng.Range(-1, 1) * Lerp(0.5, 1, b.skill)
			off := b.rng.Gauss() * Lerp(0.15, 0.05, b.skill)
			if m.Faults > 0 {
				off *= 0.5 // play the second serve with more care
			}
			b.strikeAt = TossApex + off
		}
		if m.PhaseT > b.serveWait {
			in.Pressed = Top
		}
	} else if m.Toss >= b.strikeAt {
		switch {
		case m.Faults > 0:
			in.Pressed = Top
		case b.rng.Chance(0.25 + 0.45*b.skill):
			in.Pressed = Flat
		case b.rng.Chance(0.5):
			in.Pressed = Slice
		default:
			in.Pressed = Top
		}
	}
	in.Aim = V2{b.serveAim, 0}
	return in
}

type meeting struct {
	cost, slack float64
	at          Sample
	stand       V2
}

// bestMeet finds the best reachable place to meet the ball.
func bestMeet(m *Match, me int) (meeting, bool) {
	p := &m.Players[me]
	zs, here := p.ZS(), p.Pos.XZ()
	volley := math.Abs(here.Y) < 7.5 && !m.Ball.Serve
	best, found := meeting{}, false
	for i := 0; i < len(m.Flight); i += 2 {
		s := m.Flight[i]
		after := s.T - m.Time
		top := 2.3
		if s.Bounces == 0 {
			if !volley {
				continue
			}
			top = 2.75
		}
		if after < 0.03 || s.P.Z*zs < 0.9 || s.P.Y < 0.3 || s.P.Y > top || s.Bounces > 1 {
			continue
		}
		for _, side := range [2]float64{-0.95, 0.95} {
			stand := V2{s.P.X - side, s.P.Z}
			slack := after - stand.Sub(here).Len()/p.Speed - 0.08
			cost := math.Abs(s.P.Y-1.1)*0.8 + after*0.7 + math.Max(stand.Y*zs-13.5, 0)*0.3
			if slack < 0 {
				cost = 50 - slack*60
			}
			if !found || cost < best.cost {
				best, found = meeting{cost, slack, s, stand}, true
			}
		}
	}
	return best, found
}

// mine: in doubles, does this ball belong to me rather than to my partner?
func (b *Brain) mine(m *Match, me int, human []bool) bool {
	if m.Ball.Serve {
		return m.Receiver == me
	}
	if !m.Doubles() {
		return true
	}
	mate := me ^ 1
	cost := func(i int) float64 {
		best, ok := bestMeet(m, i)
		if !ok {
			return 1e6
		}
		return best.cost + best.at.P.XZ().Sub(m.Players[i].Pos.XZ()).Len()*0.25
	}
	a, o := cost(me), cost(mate)
	if human[mate] {
		o -= 1
	}
	return a < o || (a == o && me < mate)
}

func (b *Brain) makePlan(m *Match, me int) *plan {
	s, r := b.skill, b.rng
	p := &m.Players[me]
	zs := p.ZS()
	// Let balls go that are sailing out, if good enough to judge it.
	if l, ok := m.Landing(); ok && m.Ball.Bounces == 0 && !m.IsIn(l.P) {
		over := math.Max(math.Abs(l.P.Z)-HalfLen, math.Abs(l.P.X)-m.HalfW())
		if (over > 0.5 || m.Ball.Serve) && r.Chance(Lerp(0.35, 0.97, s)) {
			return nil
		}
	}
	meet, ok := bestMeet(m, me)
	if !ok {
		return nil
	}
	blur := Lerp(0.62, 0.05, s)
	stand := meet.stand.Add(V2{r.Gauss() * blur, r.Gauss() * blur})

	foeX, foeNet, foeDeep := 0.0, false, true
	for i := range m.Players {
		if o := &m.Players[i]; o.Team != p.Team {
			foeX += o.Pos.X
			foeNet = foeNet || math.Abs(o.Pos.Z) < 5.5
			foeDeep = foeDeep && math.Abs(o.Pos.Z) > 11
		}
	}
	// Aim away from the opponent, more boldly with more skill.
	ax := r.Range(-1, 1)
	if m.Doubles() {
		ax = [4]float64{-1, -0.1, 0.1, 1}[r.Intn(4)]
	} else if r.Chance(Lerp(0.45, 0.82, s)) {
		ax = -Sign(foeX)
	}
	ax *= Lerp(0.35, 0.95, s) * r.Range(0.65, 1)

	short := math.Abs(meet.at.P.Z) < 8
	forward := r.Range(-0.1, 0.7)
	shot := Top
	if r.Chance(Lerp(0.10, 0.42, s)) {
		shot = Flat
	}
	switch {
	case meet.slack < 0.05:
		shot = Slice
		if r.Chance(0.5) {
			shot = Lob
		}
	case foeNet && r.Chance(0.30):
		shot = Lob
	case foeDeep && short && r.Chance(0.10+0.22*s):
		shot, forward = Slice, -0.8 // drop shot
	case r.Chance(0.14):
		shot = Slice
	case math.Abs(p.Pos.Z) < 6.5:
		shot, forward = Flat, r.Range(-0.6, 0.3)
	}
	rush := 0.05
	if short {
		rush = 0.25 + 0.35*s
	}
	b.rushing = !m.Doubles() && shot != Lob && forward > -0.5 && r.Chance(rush)

	release := -1.0
	if r.Chance(0.42 * s * s) {
		release = 0.06 // lets go right on the ball: a perfect shot
	}
	return &plan{
		stand: stand, contact: meet.at.T, shot: shot, aim: V2{ax, -zs * forward},
		hold: math.Max(0.12, Lerp(0.18, 0.62, s)*r.Range(0.6, 1.1)), release: release,
	}
}

// home is where to wait for the next ball.
func (b *Brain) home(m *Match, me int) V2 {
	p := &m.Players[me]
	zs := p.ZS()
	if m.Ball.Serve && m.Ball.Hitter != me {
		return p.Pos.XZ()
	}
	bx := m.Ball.P.X
	if l, ok := m.Landing(); ok {
		bx = l.P.X
	}
	if m.Doubles() {
		mate := &m.Players[me^1]
		side := 1.0
		if d := p.Pos.X - mate.Pos.X; math.Abs(d) > 0.3 {
			side = Sign(d)
		} else if me%2 == 1 {
			side = -1
		}
		depth := 11.6
		if math.Abs(p.Pos.Z) < 8 {
			depth = 4.2
		}
		return V2{side*2.5 + bx*0.12, zs * depth}
	}
	if b.rushing {
		return V2{bx * 0.35, zs * 3.9}
	}
	return V2{-bx * 0.12, zs * 12.4}
}
