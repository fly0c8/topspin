package tennis

import (
	"math"

	. "zeroc8.topspin/internal/geom"
)

// World units are metres. X runs across the court, Y is up and Z runs along it with the net
// at Z = 0. Team 0 plays at Z > 0, team 1 at Z < 0.
const (
	HalfLen  = 11.885
	SinglesW = 4.115
	DoublesW = 5.485
	ServiceZ = 6.4
	NetPost  = 6.4
	NetH     = 0.95
	BallR    = 0.13
	// TPS is the fixed simulation rate, so matches play the same at any frame rate.
	TPS = 120
	DT  = 1.0 / TPS

	// Players stay clear of the umpire's chair and, cutting off the far corners of the
	// court, inside the isometric picture.
	maxX      = 7.2
	maxCorner = 19.5

	lineSlack  = 0.10
	reach      = 1.6
	lungeReach = 2.8
	maxHitY    = 3.0
	chargeTime = 0.55
	// SwingLead is how long after the swing starts the racket meets the ball.
	SwingLead = 0.10
	RunSpeed  = 6.2
	tossV     = 6.4
	tossG     = 12.0
	TossApex  = tossV / tossG
)

// Shot is the button a player pressed. NoShot is the zero value.
type Shot int

const (
	NoShot Shot = iota
	Top
	Flat
	Slice
	Lob
)

// Hit is the stroke that came of it.
type Hit int

const (
	HitTop Hit = iota
	HitFlat
	HitSlice
	HitLob
	HitDrop
	HitSmash
	HitServe
)

type Surface int

const (
	Hard Surface = iota
	Clay
	Grass
	Neon
)

// bounce gives the vertical bounce and the share of horizontal speed kept.
func (s Surface) bounce() (float64, float64) {
	switch s {
	case Clay:
		return 0.73, 0.71
	case Grass:
		return 0.58, 0.86
	case Neon:
		return 0.74, 0.88
	}
	return 0.67, 0.80
}

// Input is what a player, human or computer, wants this tick. Directions are world x/z.
type Input struct {
	Move, Aim V2
	Pressed   Shot // newly pressed this tick
	Held      Shot
	Super     bool
}

type Side int

const (
	Forehand Side = iota
	Backhand
	Overhead
)

type Stats struct {
	Aces, DoubleFaults, Winners, Errors, Perfects int
	TopServe                                      float64
}

type Player struct {
	Team     int
	Pos      V3
	Vel      V2
	Speed    float64
	Sloppy   float64 // extra scatter on every shot: how computer players err
	Armed    Shot
	Charge   float64
	released float64 // seconds since the button was let go; negative while held
	Strike   float64 // seconds since the swing began; negative when not swinging
	Side     Side
	ContactY float64
	Lunge    float64
	lungeVel V2
	Recover  float64
	Stagger  float64
	Meter    float64
	super    bool
	RunPhase float64
	Stats    Stats
}

// ZS is +1 for the team at Z > 0 and -1 for the other. It is also the sign of the player's
// right-hand side along X when facing the net.
func (p *Player) ZS() float64 {
	if p.Team == 0 {
		return 1
	}
	return -1
}
func (p *Player) stopSwing() { p.Armed, p.Charge, p.released = NoShot, 0, -1 }

type Ball struct {
	P, V    V3
	G       float64
	Kind    Hit
	Hitter  int
	Bounces int
	Serve   bool
	Cord    bool
	Super   bool
	Visible bool
}

// Sample is one point of the predicted flight.
type Sample struct {
	T       float64
	P       V3
	Bounces int
}

type Phase int

const (
	Setup   Phase = iota // players walk to their places
	Serving              // waiting for the toss, or ball in the air when Toss >= 0
	Rally
	Over // point decided; Left counts down to the next
	Finished
)

type Reason int

const (
	Ace Reason = iota
	Winner
	Out
	IntoNet
	DoubleFault
)

type EventKind int

const (
	EvToss EventKind = iota
	EvHit
	EvBounce
	EvNet
	EvFault
	EvLet
	EvLunge
	EvPoint
)

// Event is something worth seeing or hearing.
type Event struct {
	Kind    EventKind
	Who     int
	Team    int
	Pos     V3
	Hit     Hit
	Power   float64
	Perfect bool
	Super   bool
	Speed   float64
	Reason  Reason
	Won     Won
}

type Match struct {
	Surface      Surface
	Players      []Player
	Ball         Ball
	Phase        Phase
	PhaseT       float64
	Toss         float64 // seconds since the toss, negative before it
	Left         float64
	Score        Score
	Server       int
	Receiver     int
	Faults       int
	RallyLen     int
	LongestRally int
	Time         float64
	// Flight is the predicted path of the ball. FlightID changes whenever it does.
	Flight   []Sample
	FlightID int
	Events   []Event
	rng      *RNG
}

func NetHeight(x float64) float64 { return NetH + 0.12*(x/NetPost)*(x/NetPost) }

func NewMatch(doubles bool, surface Surface, format Format, seed uint64) *Match {
	n := 2
	if doubles {
		n = 4
	}
	m := &Match{Surface: surface, Score: NewScore(format), rng: NewRNG(seed), Toss: -1}
	m.Ball.P = V3{0, 1, 12}
	for i := range n {
		m.Players = append(m.Players, Player{Team: i * 2 / n, Speed: RunSpeed, Strike: -1, released: -1, ContactY: 1})
	}
	m.setupPoint()
	for i := range m.Players {
		s := m.station(i)
		m.Players[i].Pos = V3{s.X, 0, s.Y}
	}
	return m
}

func (m *Match) Doubles() bool { return len(m.Players) == 4 }
func (m *Match) PerTeam() int  { return len(m.Players) / 2 }
func (m *Match) HalfW() float64 {
	if m.Doubles() {
		return DoublesW
	}
	return SinglesW
}

// serveX is the sign of X for the side the server stands on.
func (m *Match) serveX() float64 {
	right := m.Players[m.Server].ZS()
	if m.Score.DeuceSide() {
		return right
	}
	return -right
}

// ServiceBox is the box being served into: its centre X and the sign of its Z.
func (m *Match) ServiceBox() (float64, float64) {
	return -m.serveX() * SinglesW / 2, -m.Players[m.Server].ZS()
}

func (m *Match) setupPoint() {
	n := m.PerTeam()
	turn := m.Score.ServeTurn()
	m.Server = (turn%2)*n + (turn/2)%n
	m.Receiver = (1 - turn%2) * n
	if !m.Score.DeuceSide() {
		m.Receiver += n - 1
	}
	m.Ball.Visible, m.Ball.Super = false, false
	m.Flight = m.Flight[:0]
	m.FlightID++
	m.RallyLen = 0
	for i := range m.Players {
		m.Players[i].stopSwing()
		m.Players[i].super = false
	}
	m.Phase, m.PhaseT = Setup, 0
}

// station is where a player stands before the serve.
func (m *Match) station(i int) V2 {
	zs, sx := m.Players[i].ZS(), m.serveX()
	switch {
	case i == m.Server:
		return V2{sx * 1.1, zs * (HalfLen + 0.35)}
	case i == m.Receiver:
		return V2{-sx * 3.1, zs * 12.7}
	case m.Players[i].Team == m.Players[m.Server].Team:
		return V2{-sx * 2.6, zs * 3.4}
	}
	return V2{sx * 2.4, zs * 6.2}
}

// CanHit reports whether the ball is player i's side's to return.
func (m *Match) CanHit(i int) bool {
	return m.Phase == Rally && m.Players[m.Ball.Hitter].Team != m.Players[i].Team &&
		m.Ball.Bounces < 2 && (!m.Ball.Serve || i == m.Receiver)
}

func (m *Match) emit(e Event) { m.Events = append(m.Events, e) }

// Tick advances the match by DT with one input per player.
func (m *Match) Tick(inputs []Input) {
	m.Time += DT
	m.PhaseT += DT
	switch m.Phase {
	case Setup:
		ready := true
		for i := range m.Players {
			d := m.station(i).Sub(m.Players[i].Pos.XZ())
			ready = ready && d.Len() < 0.25
			m.drive(i, d.Limit(0.6).Mul(1/0.6), 1.15)
		}
		if (ready && m.PhaseT > 0.5) || m.PhaseT > 3.5 {
			m.Phase, m.PhaseT, m.Toss = Serving, 0, -1
		}
	case Serving:
		m.tickServe(inputs)
	case Rally:
		for i := range m.Players {
			m.tickPlayer(i, inputs[i])
		}
		m.tickBall()
	case Over:
		for i := range m.Players {
			m.drive(i, V2{}, 1)
		}
		m.tickBall()
		m.Left -= DT
		if m.Left <= 0 {
			if m.Score.Winner >= 0 {
				m.Phase = Finished
			} else {
				m.setupPoint()
			}
		}
	case Finished:
		for i := range m.Players {
			m.drive(i, V2{}, 1)
		}
	}
	for i := range m.Players {
		p := &m.Players[i]
		if p.Strike >= 0 {
			p.Strike += DT
			if p.Strike > 0.55 {
				p.Strike = -1
			}
		}
		p.Recover = math.Max(0, p.Recover-DT)
		p.Stagger = math.Max(0, p.Stagger-DT)
	}
}

// drive accelerates towards a wanted direction.
func (m *Match) drive(i int, dir V2, k float64) {
	p := &m.Players[i]
	want := dir.Limit(1).Mul(p.Speed * k)
	rate := 22.0
	if want.Len() > p.Vel.Len() {
		rate = 16
	}
	p.Vel = p.Vel.Add(want.Sub(p.Vel).Mul(Approach(rate, DT)))
	m.advance(i)
}

// advance moves a player and keeps them on their own half.
func (m *Match) advance(i int) {
	p := &m.Players[i]
	zs := p.ZS()
	p.Pos.X = Clamp(p.Pos.X+p.Vel.X*DT, -maxX, maxX)
	p.Pos.Z = zs * Clamp((p.Pos.Z+p.Vel.Y*DT)*zs, 0.9, math.Min(16, maxCorner-math.Abs(p.Pos.X)))
	p.RunPhase += p.Vel.Len() * DT * 2.3
}

func (m *Match) tickServe(inputs []Input) {
	s := m.Server
	in := inputs[s]
	for i := range m.Players {
		if i != s {
			m.tickPlayer(i, inputs[i]) // the others may shuffle about
		}
	}
	p := &m.Players[s]
	zs, sx := p.ZS(), m.serveX()
	if m.Toss < 0 {
		m.drive(s, V2{in.Move.X, 0}, 0.5)
		p.Pos.X = sx * Clamp(p.Pos.X*sx, 0.25, m.HalfW()-0.3)
		if in.Pressed != NoShot && m.PhaseT > 0.25 {
			m.Toss = 0
			m.emit(Event{Kind: EvToss, Who: s})
			m.Ball = Ball{P: p.Pos.Add(V3{0, 1.75, 0}), Hitter: s, Kind: HitServe, Serve: true, Visible: true}
		}
		return
	}
	m.Toss += DT
	t := m.Toss
	m.drive(s, V2{}, 1)
	y := 1.75 + tossV*t - 0.5*tossG*t*t
	m.Ball.P = V3{p.Pos.X + zs*0.2, y, p.Pos.Z - zs*0.35}
	if t > 0.16 && in.Pressed != NoShot {
		m.serve(in)
	} else if y < 1.3 {
		// Caught it again: no penalty for a bad toss.
		m.Toss, m.PhaseT = -1, 0
		m.Ball.Visible = false
	}
}

func (m *Match) serve(in Input) {
	s := m.Server
	p := &m.Players[s]
	bx, bz := m.ServiceBox()
	q := Clamp01(1 - math.Abs(m.Toss-TossApex)/0.30)
	perfect := q > 0.82
	super := in.Super && p.Meter >= 1
	mul, g, depth, risk := 1.0, 10.0, 5.5, 1.25
	switch in.Pressed {
	case Top:
		mul, g, depth, risk = 0.88, 15, 5.5, 0.9
	case Slice:
		mul, g, depth, risk = 0.80, 12, 4.9, 0.9
	case Lob:
		mul, g, depth, risk = 0.55, 11, 5.2, 0.9
	}
	speed := Lerp(27, 49, q) * mul * Lerp(0.9, 1, p.Speed/RunSpeed)
	err := Lerp(1.2, 0.24, q) * risk
	if perfect {
		speed *= 1.10
	}
	if super {
		speed, err = 50, 0.1
		p.Meter = 0
	}
	aim := Clamp(in.Aim.X*1.2, -1, 1)
	target := V2{
		bx + aim*(SinglesW/2-0.22) + m.rng.Gauss()*err*0.7,
		bz * (depth + m.rng.Gauss()*err*0.8),
	}
	margin := 0.16 + m.rng.Gauss()*err*0.12
	m.launch(target, speed, g, margin)
	m.Ball.Super = super
	m.Phase, m.PhaseT = Rally, 0
	m.RallyLen = 1
	shown := m.Ball.V.Len()
	p.Side = Overhead
	p.Strike = SwingLead * 0.7
	p.Recover = 0.18
	p.Stats.TopServe = math.Max(p.Stats.TopServe, shown)
	m.emit(Event{Kind: EvHit, Who: s, Pos: m.Ball.P, Hit: HitServe, Power: q, Perfect: perfect, Super: super, Speed: shown})
}

// launch sends the ball from where it is to land on target, clearing the net by margin.
// Slower, loftier flights are tried until the net is cleared.
func (m *Match) launch(target V2, speed, g, margin float64) {
	b := &m.Ball
	d := target.Sub(b.P.XZ())
	y0 := b.P.Y - BallR
	t := math.Max(d.Len(), 1) / speed
	if b.P.Z*target.Y < 0 {
		f := math.Abs(b.P.Z) / (math.Abs(b.P.Z) + math.Abs(target.Y))
		h := NetHeight(b.P.X+d.X*f) + margin
		for range 60 {
			vy := -y0/t + 0.5*g*t
			tn := t * f
			if y0+vy*tn-0.5*g*tn*tn >= h {
				break
			}
			t *= 1.035
		}
	}
	b.V = V3{d.X / t, -y0/t + 0.5*g*t, d.Y / t}
	b.G = g
	m.predict()
}

func (m *Match) tickPlayer(i int, in Input) {
	incoming := m.CanHit(i)
	p := &m.Players[i]
	ball := m.Ball
	// A tap arms a normal shot, holding the button charges it.
	if incoming && p.Armed == NoShot && p.Recover <= 0 {
		p.Armed = in.Pressed
		if p.Armed == NoShot {
			p.Armed = in.Held
		}
		p.released = -1
	}
	p.super = in.Super && p.Meter >= 1
	if !incoming {
		p.stopSwing()
	}
	if p.Armed != NoShot {
		if in.Held == p.Armed && p.released < 0 {
			p.Charge = math.Min(1, p.Charge+DT/chargeTime)
		} else {
			if in.Pressed != NoShot {
				p.Armed = in.Pressed // a change of mind is allowed
			}
			p.released = math.Max(p.released, 0) + DT
		}
	}

	k := 1.0
	if p.Armed != NoShot && p.released < 0 {
		k = Lerp(0.9, 0.55, p.Charge)
	}
	if p.Recover > 0 {
		k *= 0.35
	}
	if p.Stagger > 0 {
		k *= 0.25
	}
	if p.Lunge > 0 {
		p.Lunge -= DT
		p.Vel = p.lungeVel
		if p.Lunge <= 0 {
			p.Recover = math.Max(p.Recover, 0.38)
		}
		m.advance(i)
	} else {
		m.drive(i, in.Move, k)
	}
	if p.Armed == NoShot || m.Phase != Rally {
		return
	}

	// When and how closely will the ball pass?
	rel := ball.P.XZ().Sub(p.Pos.XZ())
	relv := ball.V.XZ().Sub(p.Vel)
	tca := -rel.Dot(relv) / math.Max(relv.Dot(relv), 0.01)
	t := math.Max(tca, 0)
	near := rel.Add(relv.Mul(t))
	miss := near.Len()
	yAt := ball.P.Y + ball.V.Y*t - 0.5*ball.G*t*t

	if p.Strike < 0 {
		x := near.X
		if tca <= 0 || tca >= 0.5 {
			x = m.flightXNear(p.Pos.Z) - p.Pos.X
		}
		switch {
		case yAt > 2.0 && ball.P.Y > 1.9:
			p.Side = Overhead
		case x*p.ZS() >= -0.05:
			p.Side = Forehand
		default:
			p.Side = Backhand
		}
	}
	// Gentle footwork help: shuffle so that the ball passes at arm's length.
	if tca > 0 && tca < 0.6 && miss < 2.4 && p.Lunge <= 0 {
		want := 0.95 * Sign(near.X)
		p.Pos.X = Clamp(p.Pos.X+Clamp((near.X-want)/math.Max(tca, 0.1), -2.6, 2.6)*DT, -maxX, maxX)
	}
	dive := lungeReach
	if ball.Serve {
		dive = 2.1 // there is no time to throw yourself at a big serve
	}
	if p.Lunge <= 0 && p.Recover <= 0 && tca > 0.04 && tca < 0.26 &&
		miss > reach*0.92 && miss < dive && yAt < 2.3 {
		p.Lunge = 0.26
		p.lungeVel = near.Norm().Mul(math.Min((miss-1)/math.Max(tca, 0.13), 12))
		m.emit(Event{Kind: EvLunge, Who: i})
		return
	}
	if ball.Serve && ball.Bounces == 0 {
		return // a serve must bounce first
	}
	if tca < SwingLead && miss < reach && yAt < maxHitY && p.Strike < 0 {
		p.Strike = math.Max(SwingLead-tca, 0)
		p.ContactY = yAt
	}
	if tca <= DT && rel.Len() < reach && ball.P.Y < maxHitY {
		m.strike(i, in)
	}
}

// flightXNear is the predicted X of the ball as it passes the given depth.
func (m *Match) flightXNear(z float64) float64 {
	for _, s := range m.Flight {
		if s.T >= m.Time && math.Abs(s.P.Z-z) < 0.8 {
			return s.P.X
		}
	}
	return m.Ball.P.X
}

type stroke struct{ speed, g, depth, margin, scatter float64 }

var strokes = [...]stroke{
	HitTop:   {25.5, 18, 9.2, 0.42, 0.80},
	HitFlat:  {32, 11, 9.7, 0.18, 1.15},
	HitSlice: {19.5, 8, 8.8, 0.28, 0.75},
	HitLob:   {10.5, 11, 10.3, 3.2, 0.80},
	HitDrop:  {10.5, 10.5, 2.5, 0.35, 0.50},
	HitSmash: {40, 11, 8, 0.15, 0.80},
}

func (m *Match) strike(i int, in Input) {
	p := &m.Players[i]
	ball := m.Ball
	zs := p.ZS()
	lunging := p.Lunge > 0
	dist := ball.P.XZ().Sub(p.Pos.XZ()).Len()
	stretch := Clamp01((dist - 1.15) / (reach - 1.15))
	if lunging {
		stretch += 0.5
	}
	perfect := p.Charge > 0.45 && p.released >= 0 && p.released < 0.12 && !lunging
	super := p.super && !lunging

	// The stick picks a side and a depth.
	aim := in.Aim.Limit(1)
	ax := Clamp(aim.X*1.2, -1, 1)
	forward := -aim.Y * zs
	var kind Hit
	switch {
	case ball.P.Y > 2.05 && p.Armed != Lob:
		kind = HitSmash
	case p.Armed == Slice && forward < -0.35:
		kind = HitDrop
	default:
		kind = Hit(p.Armed - Top)
	}
	s := strokes[kind]
	if kind != HitDrop && kind != HitLob {
		if forward > 0 {
			s.depth += forward * 1.2
		} else {
			s.depth += forward * 3.4
		}
		s.speed *= 0.84 + 0.30*p.Charge
		if math.Abs(p.Pos.Z) < 6 {
			s.depth -= 1.6 // short angles come naturally at the net
		}
	}
	err := 0.22 + 0.9*stretch + 0.28*p.Charge
	// Pace is hard to control, and concentration fades as a rally drags on.
	err += math.Max(ball.V.XZ().Len()-18, 0) * 0.018
	err += p.Sloppy * (1 + float64(m.RallyLen)*0.07)
	if ball.Super {
		err += 0.6
		s.speed *= 0.8
	}
	if p.Stagger > 0 || lunging {
		s.speed *= 0.82
	}
	// Long rallies heat up, so that every point comes to a head.
	s.speed *= 1 + float64(min(m.RallyLen, 24))*0.018
	if perfect {
		err = 0.12
		s.speed *= 1.10
	}
	if super {
		err = 0.08
		s.speed = 47
	}
	err *= s.scatter
	tx := ax * (m.HalfW() - 0.45)
	if math.Abs(ax) < 0.15 {
		tx = -ball.P.X * 0.35 // with a neutral stick the ball goes gently cross-court
	}
	target := V2{tx + m.rng.Gauss()*err*0.7, -zs * (s.depth + m.rng.Gauss()*err)}
	margin := s.margin + m.rng.Gauss()*err*0.16

	m.Ball = Ball{P: ball.P, Kind: kind, Hitter: i, Super: super, Visible: true}
	m.Ball.P.Y = math.Max(ball.P.Y, 0.35)
	m.launch(target, s.speed, s.g, margin)
	m.RallyLen++
	m.LongestRally = max(m.LongestRally, m.RallyLen)

	power := p.Charge
	p.Strike = math.Max(p.Strike, SwingLead)
	p.ContactY = ball.P.Y
	p.Recover = math.Max(p.Recover, 0.10)
	p.Meter = math.Min(1, p.Meter+0.055+0.03*power)
	if perfect {
		p.Stats.Perfects++
		p.Meter = math.Min(1, p.Meter+0.11)
	}
	if super {
		p.Meter, p.Recover = 0, 0.28
	}
	if ball.Super {
		p.Stagger = 0.5
	}
	p.stopSwing()
	m.emit(Event{Kind: EvHit, Who: i, Pos: m.Ball.P, Hit: kind, Power: power, Perfect: perfect, Super: super, Speed: m.Ball.V.Len()})
}

func (b *Ball) bounce(s Surface) {
	e, h := s.bounce()
	switch b.Kind {
	case HitTop:
		e += 0.06
		h += 0.06
	case HitSlice:
		e *= 0.72
		h *= 0.92
	case HitDrop:
		e *= 0.75
		h *= 0.5
	case HitLob:
		e *= 0.9
	}
	b.P.Y = BallR
	b.V = V3{b.V.X * h, math.Min(-b.V.Y*e, 8.6), b.V.Z * h}
	b.G = 16
	b.Bounces++
}

func (b *Ball) fly(dt float64) {
	b.P = b.P.Add(b.V.Mul(dt))
	b.P.Y -= 0.5 * b.G * dt * dt
	b.V.Y -= b.G * dt
}

func (m *Match) predict() {
	const dt = 1.0 / 60
	b, t := m.Ball, m.Time
	m.Flight = m.Flight[:0]
	for range 220 {
		m.Flight = append(m.Flight, Sample{t, b.P, b.Bounces})
		b.fly(dt)
		t += dt
		if b.P.Y < BallR && b.V.Y < 0 {
			b.bounce(m.Surface)
			if b.Bounces >= 2 {
				m.Flight = append(m.Flight, Sample{t, b.P, b.Bounces})
				break
			}
		}
	}
	m.FlightID++
}

// Landing is the next predicted touch of the ground.
func (m *Match) Landing() (Sample, bool) {
	for _, s := range m.Flight {
		if s.Bounces > m.Ball.Bounces {
			return s, true
		}
	}
	return Sample{}, false
}

// IsIn reports whether a first bounce at p is good for whoever hit the ball.
func (m *Match) IsIn(p V3) bool {
	if p.Z*m.Players[m.Ball.Hitter].ZS() > 0 {
		return false
	}
	if m.Ball.Serve {
		bx, _ := m.ServiceBox()
		return math.Abs(p.Z) < ServiceZ+lineSlack && math.Abs(p.X-bx) < SinglesW/2+lineSlack
	}
	return math.Abs(p.X) < m.HalfW()+lineSlack && math.Abs(p.Z) < HalfLen+lineSlack
}

func (m *Match) tickBall() {
	b := &m.Ball
	if !b.Visible {
		return
	}
	before := b.P
	b.fly(DT)

	if before.Z*b.P.Z <= 0 && before.Z != b.P.Z {
		f := before.Z / (before.Z - b.P.Z)
		x, y := Lerp(before.X, b.P.X, f), Lerp(before.Y, b.P.Y, f)
		h := NetHeight(x)
		if math.Abs(x) < NetPost && y-BallR < h {
			m.emit(Event{Kind: EvNet, Pos: V3{x, math.Min(y, h), 0}})
			if y > h-0.05 { // net cord: it trickles over
				b.V = V3{b.V.X * 0.4, 2.4, b.V.Z * 0.36}
				b.P.Y = h + BallR + 0.02
				b.Cord = true
			} else {
				b.P.Z = Sign(before.Z) * 0.12
				b.V = V3{b.V.X * 0.12, math.Min(b.V.Y, 0) * 0.2, -b.V.Z * 0.05}
			}
			b.G = 16
			m.predict()
		}
	}

	if b.P.Y < BallR && b.V.Y < 0 {
		power, pos := -b.V.Y, b.P
		good := b.Bounces == 0 && m.IsIn(pos)
		b.bounce(m.Surface)
		if power > 1 {
			m.emit(Event{Kind: EvBounce, Pos: V3{pos.X, 0, pos.Z}, Power: power})
		}
		if m.Phase == Rally {
			switch {
			case b.Bounces >= 2:
				m.rallyWon()
			case !good:
				m.rallyLost(pos)
			case b.Serve && b.Cord:
				m.emit(Event{Kind: EvLet})
				m.Phase, m.Left = Over, 1.1
			default:
				m.predict()
			}
		}
	}

	// Off the back or side walls.
	hit := false
	wall := func(p, v *float64, lim float64) {
		if math.Abs(*p) > lim {
			*p = Sign(*p) * lim
			*v *= -0.35
			hit = true
		}
	}
	wall(&b.P.X, &b.V.X, 12.6)
	wall(&b.P.Z, &b.V.Z, 19.0)
	if hit && m.Phase == Rally {
		if b.Bounces > 0 {
			m.rallyWon()
		} else {
			m.rallyLost(b.P)
		}
	}
}

// rallyWon: the other side failed to return a good ball.
func (m *Match) rallyWon() {
	who := m.Ball.Hitter
	p := &m.Players[who]
	if m.Ball.Serve {
		p.Stats.Aces++
		m.finish(p.Team, who, Ace)
	} else {
		p.Stats.Winners++
		m.finish(p.Team, who, Winner)
	}
}

// rallyLost: the last hitter missed, long, wide, into the net, or with a service fault.
func (m *Match) rallyLost(at V3) {
	who := m.Ball.Hitter
	p := &m.Players[who]
	if m.Ball.Serve {
		m.Faults++
		if m.Faults < 2 {
			m.emit(Event{Kind: EvFault, Who: who})
			m.Phase, m.Left = Over, 1.0
			return
		}
		p.Stats.DoubleFaults++
		m.finish(1-p.Team, who, DoubleFault)
		return
	}
	p.Stats.Errors++
	if at.Z*p.ZS() > 0 {
		m.finish(1-p.Team, who, IntoNet)
	} else {
		m.finish(1-p.Team, who, Out)
	}
}

func (m *Match) finish(team, who int, reason Reason) {
	m.Faults = 0
	for i := range m.Players {
		if p := &m.Players[i]; p.Team == team {
			p.Meter = math.Min(1, p.Meter+0.08)
		}
	}
	won := m.Score.Point(team)
	m.emit(Event{Kind: EvPoint, Team: team, Who: who, Reason: reason, Won: won})
	m.Phase, m.PhaseT = Over, 0
	m.Left = [...]float64{1.7, 2.4, 3.4, 3.4}[won]
}
