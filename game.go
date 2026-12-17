package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"zeroc8.topspin/internal/draw"
	. "zeroc8.topspin/internal/geom"
	"zeroc8.topspin/internal/stage"
	"zeroc8.topspin/internal/synth"
	"zeroc8.topspin/internal/tennis"
)

// entrant is who plays in one place of a match.
type entrant struct {
	device Device
	number int // 1-4 for people, 0 for the computer
	name   string
	look   *stage.Look
	shirt  draw.Color
	skill  float64
}

var playerColors = [4]draw.Color{draw.Hex(0xf03a44), draw.Hex(0x2f86f0), draw.Hex(0x35c254), draw.Hex(0xf7c21c)}

type banner struct {
	text, sub string
	stops     []uint32
	t, life   float64
}
type popup struct {
	at   V3
	text string
	col  draw.Color
	size float64
	t    float64
}

// Game is a match as the players experience it: it turns controls into inputs, runs the
// simulation and turns its events into sound, sparks, rumble and the on-screen score.
type Game struct {
	m        *tennis.Match
	entrants []entrant
	brains   []*tennis.Brain
	human    []bool
	inputs   []tennis.Input
	fx       stage.FX
	marks    []V3
	banner   *banner
	popups   []popup
	rng      *RNG
	time     float64
	acc      float64
	freeze   float64
	slow     float64
	shake    float64
	flash    float64
	excite   float64
	pan      V2
	result   int // team that won the last point, -1 while undecided
	ticks    int
	hint     float64
	wasFull  []bool
	demo     bool // demo matches run behind the menus without sound or text
}

// shownSpeed turns simulated speed into the km/h on display, scaled up to suit arcade time.
func shownSpeed(v float64) string { return fmt.Sprintf("%.0f KM/H", v*3.6*1.25) }

func hitColor(k tennis.Hit, super bool) draw.Color {
	if super {
		return draw.Hex(0xff7a18)
	}
	return [...]draw.Color{
		tennis.HitTop: draw.Hex(0x7dff5a), tennis.HitFlat: draw.Hex(0xff5a4a), tennis.HitSlice: draw.Hex(0x5ab4ff),
		tennis.HitLob: draw.Hex(0xffe04a), tennis.HitDrop: draw.Hex(0x5ab4ff), tennis.HitSmash: draw.Hex(0xff50d8),
		tennis.HitServe: draw.Hex(0xf4f8ff),
	}[k]
}

func newGame(es []entrant, surface tennis.Surface, f tennis.Format, seed uint64, demo bool) *Game {
	g := &Game{m: tennis.NewMatch(len(es) == 4, surface, f, seed), entrants: es, rng: NewRNG(seed ^ 0x5555),
		excite: 0.2, result: -1, hint: 14, demo: demo, wasFull: make([]bool, len(es)), inputs: make([]tennis.Input, len(es))}
	g.fx.RNG = NewRNG(seed ^ 0x77)
	for i, e := range es {
		g.human = append(g.human, e.device != noDevice)
		g.brains = append(g.brains, tennis.NewBrain(e.skill, seed+uint64(i)*7919+1))
		if e.device == noDevice {
			tennis.Handicap(&g.m.Players[i], e.skill)
		}
	}
	return g
}

func (g *Game) finished() bool      { return g.m.Phase == tennis.Finished }
func (g *Game) theme() *stage.Theme { return &stage.Themes[g.m.Surface] }

func (g *Game) teamName(team int) string {
	n := g.m.PerTeam()
	var names []string
	for _, e := range g.entrants[team*n : team*n+n] {
		s := e.name
		if n == 2 && e.number == 0 {
			s, _, _ = strings.Cut(s, " ")
		}
		names = append(names, s)
	}
	return strings.Join(names, " & ")
}
func (g *Game) teamHuman(team int) bool {
	n := g.m.PerTeam()
	for _, h := range g.human[team*n : team*n+n] {
		if h {
			return true
		}
	}
	return false
}
func (g *Game) anyHuman() bool { return g.teamHuman(0) || g.teamHuman(1) }

func (g *Game) input(i int, in *Input, cam *stage.Cam, o *Options) tennis.Input {
	d := g.entrants[i].device
	if d == noDevice {
		return g.brains[i].Think(g.m, i, g.human)
	}
	c := in.now[d]
	w := c.stick
	if !o.CourtStick {
		w = cam.Ground(w)
	}
	return tennis.Input{Move: w, Aim: w, Pressed: in.TakeShot(d), Held: in.HeldShot(d), Super: c.shoulder}
}

func (g *Game) update(dt float64, in *Input, au *Audio, o *Options) {
	g.time += dt
	cam := stage.NewCam(o.View, 1, 1)
	k := 1.0
	if g.freeze > 0 {
		g.freeze -= dt
		k = 0.04
	} else if g.slow > 0 {
		g.slow -= dt
		k = 0.35
	}
	g.acc = math.Min(g.acc+dt*k, tennis.DT*14)
	for g.acc >= tennis.DT-1e-9 {
		g.acc -= tennis.DT
		for i := range g.inputs {
			g.inputs[i] = g.input(i, in, &cam, o)
		}
		g.m.Tick(g.inputs)
		for _, e := range g.m.Events {
			g.onEvent(e, in, au)
		}
		g.m.Events = g.m.Events[:0]
		g.ticks++
		b := &g.m.Ball
		if b.Visible && g.ticks%2 == 0 {
			w := 0.115
			if b.Super {
				w = 0.30
				if g.m.Phase == tennis.Rally {
					r := g.rng
					g.fx.Add(stage.Particle{P: b.P, V: V3{r.Gauss(), r.Gauss(), r.Gauss()}.Mul(0.7), G: -2,
						Life: r.Range(0.2, 0.5), Size: 0.22, Grow: -0.3, Glow: true,
						Col: draw.Mix(draw.Hex(0xffd040), draw.Hex(0xff3010), r.Float())})
				}
			}
			g.fx.Trail(b.P, hitColor(b.Kind, b.Super), w)
		}
		if b.Visible {
			g.fx.TrimTrail(22)
		} else {
			g.fx.TrimTrail(max(g.fx.TrailLen()-1, 0))
		}
		if g.m.Phase == tennis.Setup {
			g.result = -1
		}
	}

	dust := draw.Hex(g.theme().Dust)
	for i := range g.m.Players {
		p := &g.m.Players[i]
		if p.Vel.Len() > 4 && g.rng.Chance(dt*14) {
			g.fx.Dust(p.Pos, 1, 0.55, dust)
		}
		full := p.Meter >= 1
		if full && !g.wasFull[i] && g.human[i] {
			au.Play(synth.Full, 0.8)
			g.popup(p.Pos.Add(V3{0, 2.9, 0}), "SUPER READY!", draw.Hex(0xffd23e), 24)
		}
		g.wasFull[i] = full
	}
	if g.m.Score.Winner >= 0 && !g.demo {
		if g.rng.Chance(dt * 100) {
			g.fx.Confetti()
		}
		g.excite = math.Max(g.excite, 0.8)
	}
	g.fx.Update(dt * math.Max(k, 0.3))
	for i := range g.marks {
		g.marks[i].Z -= dt * 0.05
	}
	live := g.popups[:0]
	for _, p := range g.popups {
		if p.t += dt; p.t < 1.1 {
			live = append(live, p)
		}
	}
	g.popups = live
	if b := g.banner; b != nil {
		if b.t += dt; b.t > b.life {
			g.banner = nil
		}
	}
	g.hint -= dt
	g.shake *= math.Exp(-dt * 9)
	g.flash *= math.Exp(-dt * 12)
	calm := 0.12 + math.Min(float64(g.m.RallyLen)*0.03, 0.35)
	g.excite += (calm - g.excite) * Approach(0.8, dt)
	want := V2{}
	if g.m.Ball.Visible {
		want = g.m.Ball.P.XZ().Limit(16).Mul(0.07)
	}
	g.pan = g.pan.Add(want.Sub(g.pan).Mul(Approach(2.5, dt)))
}

func (g *Game) popup(at V3, s string, c draw.Color, size float64) {
	if !g.demo {
		g.popups = append(g.popups, popup{at, s, c, size, 0})
	}
}
func (g *Game) say(s, sub string, stops []uint32, life float64) {
	if !g.demo {
		g.banner = &banner{s, sub, stops, 0, life}
	}
}

func (g *Game) onEvent(e tennis.Event, in *Input, au *Audio) {
	play := func(s synth.Sfx, v float64) {
		if !g.demo {
			au.Play(s, v)
		}
	}
	rumble := func(who int, strong, weak float64, ms int) {
		if !g.demo && g.human[who] {
			in.Rumble(g.entrants[who].device, strong, weak, ms)
		}
	}
	dust := draw.Hex(g.theme().Dust)
	switch e.Kind {
	case tennis.EvToss:
		play(synth.Toss, 0.8)
	case tennis.EvHit:
		c := hitColor(e.Hit, e.Super)
		s, v := synth.HitSoft, 0.7
		switch {
		case e.Super:
			s, v = synth.HitSuper, 1
		case e.Hit == tennis.HitFlat || e.Hit == tennis.HitSmash || e.Hit == tennis.HitServe:
			s, v = synth.HitFlat, 0.95
		case e.Hit == tennis.HitTop:
			s, v = synth.HitTop, 0.85
		}
		play(s, v)
		n, sp := 5+int(e.Power*8), 4.5
		if e.Super {
			n, sp = 46, 9
		} else if e.Perfect {
			n = 22
		}
		g.fx.Burst(e.Pos, n, sp, c)
		head := g.m.Players[e.Who].Pos.Add(V3{0, 2.9, 0})
		switch {
		case e.Super:
			g.freeze, g.shake, g.flash = 0.10, 0.35, 0.22
			g.popup(head, "SUPER SHOT!", draw.Hex(0xff9a20), 32)
			rumble(e.Who, 1, 1, 260)
		case e.Hit == tennis.HitSmash:
			g.freeze, g.shake = 0.05, 0.18
			g.popup(head, "SMASH!", c, 28)
			rumble(e.Who, 0.7, 0.7, 140)
		case e.Perfect:
			g.freeze, g.shake = 0.03, 0.07
			play(synth.Perfect, 0.6)
			g.popup(head, "PERFECT!", draw.Hex(0xffe860), 24)
			rumble(e.Who, 0.5, 0.8, 110)
		default:
			rumble(e.Who, 0.15+0.35*e.Power, 0.3, 60)
		}
		if e.Hit == tennis.HitServe {
			g.popup(head.Add(V3{0, 0.55, 0}), shownSpeed(e.Speed), draw.White, 20)
		}
	case tennis.EvBounce:
		play(synth.Bounce, math.Min(e.Power*0.09, 0.8))
		g.fx.Dust(e.Pos, 5, Clamp(e.Power*0.12, 0.4, 1.2), dust)
		g.marks = append([]V3{{e.Pos.X, e.Pos.Z, 1}}, g.marks[:min(len(g.marks), 7)]...)
	case tennis.EvNet:
		play(synth.Net, 0.9)
		g.fx.Dust(e.Pos, 4, 0.5, draw.White)
	case tennis.EvLunge:
		g.fx.Dust(g.m.Players[e.Who].Pos, 7, 0.9, dust)
		play(synth.Toss, 0.9)
	case tennis.EvFault:
		play(synth.Fault, 0.8)
		g.say("FAULT", "SECOND SERVE", draw.Chrome, 1)
	case tennis.EvLet:
		play(synth.Fault, 0.6)
		g.say("LET", "PLAY IT AGAIN", draw.Chrome, 1)
	case tennis.EvPoint:
		g.onPoint(e, play)
	}
}

func (g *Game) onPoint(e tennis.Event, play func(synth.Sfx, float64)) {
	g.result = e.Team
	s := &g.m.Score
	good := e.Reason == tennis.Ace || e.Reason == tennis.Winner
	big := e.Won != tennis.WonPoint
	long := g.m.RallyLen >= 10
	text, stops := "", draw.Chrome
	switch e.Reason {
	case tennis.Ace:
		text, stops = "ACE!", draw.Copper
	case tennis.Winner:
		text, stops = [...]string{"WINNER!", "TOO GOOD!", "WHAT A SHOT!"}[g.rng.Intn(3)], draw.Copper
		if g.m.Ball.Super {
			text = "SUPER WINNER!"
		}
	case tennis.Out:
		text = "OUT!"
	case tennis.IntoNet:
		text = "NET!"
	case tennis.DoubleFault:
		text = "DOUBLE FAULT"
	}
	name := g.teamName(e.Team)
	switch {
	case e.Won == tennis.WonMatch:
		g.say("GAME, SET & MATCH", name, draw.Copper, 4)
	case e.Won == tennis.WonSet:
		g.say(text, "SET  "+name, stops, 1.7)
	case e.Won == tennis.WonGame:
		g.say(text, fmt.Sprintf("GAME  %s   %d - %d", name, s.Games[0], s.Games[1]), stops, 1.7)
	case s.IsDeuce():
		g.say(text, "DEUCE", stops, 1.7)
	case good:
		g.say(text, "POINT  "+g.entrants[e.Who].name, stops, 1.7)
	default:
		g.say(text, "POINT  "+name, stops, 1.7)
	}
	if big {
		play(synth.Game, 0.7)
	}
	switch {
	case big || long || (good && g.m.Ball.Super):
		play(synth.Cheer, 0.9)
		g.excite = 1.2
	case !good && g.teamHuman(1-e.Team) && !g.teamHuman(e.Team):
		play(synth.Aww, 0.7) // the crowd is on the side of the people
		g.excite = 0.4
	case good:
		play(synth.Clap, 0.9)
		g.excite = 0.9
	default:
		play(synth.Clap, 0.5)
		g.excite = 0.5
	}
	if good {
		g.slow = 0.30
	}
}

// scene describes the current picture.
func (g *Game) scene(o *Options) *stage.Scene {
	t := g.time * 60
	s := &stage.Scene{Surface: g.m.Surface, View: o.View, Ball: &g.m.Ball, FX: &g.fx, Time: g.time, HalfW: g.m.HalfW(),
		Marks: g.marks, Excite: g.excite, Flash: g.flash, CRT: o.CRT, Fine: o.Fine}
	cam := stage.NewCam(o.View, 1, 1)
	s.Pan = V3{g.pan.X, 0, g.pan.Y}.Add(cam.Right.Mul(math.Sin(t*1.1) * g.shake)).Add(cam.Up.Mul(math.Cos(t*1.7) * g.shake))
	playing := g.m.Phase == tennis.Setup || g.m.Phase == tennis.Serving || g.m.Phase == tennis.Rally || g.result < 0
	for i := range g.m.Players {
		p, e := &g.m.Players[i], &g.entrants[i]
		q := stage.Person{Player: p, Look: e.look, Shirt: e.shirt, Toss: -1, Playing: playing,
			Time: g.time + float64(i)*0.37, Ball: g.m.Ball.P, Cheer: -1}
		if g.m.Phase == tennis.Serving && i == g.m.Server {
			q.Toss = g.m.Toss
		}
		if p.Team == g.result {
			q.Cheer = 1
		}
		s.People = append(s.People, q)
		if e.number > 0 && !g.demo {
			s.Rings = append(s.Rings, stage.Ring{P: p.Pos.XZ(), Meter: p.Meter, Col: playerColors[e.number-1]})
		}
	}
	// Show where the ball will land whenever a person has to play it.
	b := &g.m.Ball
	if !g.demo && g.m.Phase == tennis.Rally && b.Bounces == 0 &&
		(g.teamHuman(1-g.m.Players[b.Hitter].Team) || !g.anyHuman()) {
		if l, ok := g.m.Landing(); ok {
			s.Marker, s.MarkerR = l.P.XZ(), 0.26+(l.T-g.m.Time)*0.75
			s.MarkerCol = draw.Hex(0xfff27a).Alpha(0.85)
			if !g.m.IsIn(l.P) {
				s.MarkerCol = draw.Hex(0xff4a4a).Alpha(0.85)
			}
		}
	}
	if g.m.Phase == tennis.Serving && !g.demo {
		x, z := g.m.ServiceBox()
		s.Box, s.ShowBox = V2{x, z * tennis.ServiceZ / 2}, true
	}
	return s
}

// ---------------------------------------------------------------- on-screen display

func (g *Game) hud(u *draw.UI, cam *stage.Cam) {
	// The flipped camera has the far player in the top left corner, so the score moves over.
	flipped := cam.View == stage.IsoFlipped
	g.scoreboard(u, flipped)
	for i, e := range g.entrants {
		if e.number > 0 {
			s := cam.UI(g.m.Players[i].Pos.Add(V3{0, 3.0, 0}), u)
			u.Round(s.X-17, s.Y-12, 34, 21, 6, draw.Ink.Alpha(0.75))
			u.Text(draw.Sport, "P"+strconv.Itoa(e.number), s.X, s.Y-10, 17, 0.5, draw.Mix(playerColors[e.number-1], draw.White, 0.25))
		}
	}
	if g.m.Phase == tennis.Serving && g.human[g.m.Server] {
		g.serveMeter(u, cam)
	}
	for _, p := range g.popups {
		s := cam.UI(p.at.Add(V3{0, (1 - math.Exp(-p.t*5)) * 0.9, 0}), u)
		u.LabelZoom(draw.Sport, p.text, s.X, s.Y-p.size, p.size, 0.5, 1+0.5*math.Exp(-p.t*16), p.col.Alpha((1.1-p.t)*4))
	}
	if g.m.RallyLen >= 6 && (g.m.Phase == tennis.Rally || g.m.Phase == tennis.Over) {
		y := 20.0
		if flipped {
			y = 108
		}
		u.Label(draw.Sport, "RALLY", u.W-30, y, 20, 1, draw.Hex(0xbfe9ff))
		u.Headline(strconv.Itoa(g.m.RallyLen), u.W-38, y+22, 58, 1, 1, draw.Copper, 1, -1)
	}
	if b := g.banner; b != nil {
		a := Smooth(b.t*9) * Clamp01((b.life-b.t)*5)
		size := math.Floor(84 * math.Min(1, u.W*0.8/u.Width(draw.Sport, b.text, 84)))
		y := u.H * 0.235
		u.Headline(b.text, u.W/2, y-size/2, size, 0.5, 1+0.9*math.Exp(-b.t*14), b.stops, a, b.t*1.8-0.3)
		if b.sub != "" {
			w := u.Width(draw.Sport, b.sub, 24) + 44
			u.Round(u.W/2-w/2, y+50, w, 38, 19, draw.Ink.Alpha(0.75*a))
			u.Text(draw.Sport, b.sub, u.W/2, y+57, 24, 0.5, draw.White.Alpha(a))
		}
	} else if g.m.Phase == tennis.Setup || g.m.Phase == tennis.Serving {
		g.stakes(u)
	}
	if g.hint > 0 && g.anyHuman() {
		g.buttonHint(u)
	}
}

func (g *Game) buttonHint(u *draw.UI) {
	a := Clamp01(g.hint)
	items := [...][2]string{{"A", "TOPSPIN"}, {"B", "POWER"}, {"X", "SLICE"}, {"Y", "LOB"}}
	const charge, super = "HOLD = CHARGE", "+RB SUPER"
	w := 0.0
	for _, it := range items {
		w += u.Width(draw.Sport, it[1], 20) + 56
	}
	w += u.Width(draw.Sport, charge, 20) + 26 + u.Width(draw.Sport, super, 20)
	x, y := u.W/2-w/2, u.H-40
	u.Round(x-20, y-22, w+40, 44, 22, draw.Ink.Alpha(0.72*a))
	if a < 0.6 {
		return
	}
	for _, it := range items {
		u.Button(it[0], x+12, y, 12)
		u.Text(draw.Sport, it[1], x+31, y-10, 20, 0, draw.White)
		x += u.Width(draw.Sport, it[1], 20) + 56
	}
	u.Text(draw.Sport, charge, x, y-10, 20, 0, draw.Hex(0xffd23e))
	u.Text(draw.Sport, super, x+u.Width(draw.Sport, charge, 20)+26, y-10, 20, 0, draw.Hex(0xff9a40))
}

func (g *Game) stakes(u *draw.UI) {
	s := &g.m.Score
	serving := g.m.Players[g.m.Server].Team
	text, sub := "", ""
	for team := range 2 {
		switch w := s.Stake(team); {
		case w == tennis.WonMatch:
			text = "MATCH POINT"
		case w == tennis.WonSet:
			text = "SET POINT"
		case w == tennis.WonGame && team != serving && !s.TieBreak:
			text = "BREAK POINT"
		default:
			continue
		}
		sub = g.teamName(team)
	}
	if text == "" && s.IsDeuce() {
		text = "DEUCE"
	}
	if text == "" {
		return
	}
	y := 22 + math.Sin(g.time*4)*2
	u.Headline(text, u.W/2, y, 40, 0.5, 1, draw.Copper, 1, Fract(g.time*0.7)*2-0.5)
	u.Label(draw.Sport, sub, u.W/2, y+50, 18, 0.5, draw.White)
}

func (g *Game) serveMeter(u *draw.UI, cam *stage.Cam) {
	s := cam.UI(g.m.Players[g.m.Server].Pos.Add(V3{0, 1.2, 0}), u)
	x, y, h := s.X-78, s.Y-64, 128.0
	u.Round(x-5, y-5, 26, h+10, 9, draw.Ink.Alpha(0.85))
	u.GradV(x, y, 16, h, 5, draw.Hex(0x2b4a9a), draw.Hex(0x1a2048))
	// The sweet spot is the top of the toss.
	u.GradV(x, y, 16, h*0.20, 5, draw.Hex(0xffe860), draw.Hex(0xff8a1e))
	u.GradV(x, y+h*0.20, 16, h*0.28, 0, draw.Hex(0x46c83c), draw.Hex(0x2b4a9a))
	t := math.Max(g.m.Toss, 0)/tennis.TossApex - 1
	by := y + h - h*Clamp01(1-t*t)*0.93 - 4
	u.Round(x-9, by-3, 34, 7, 3, draw.White)
	u.Circle(x+8, by, 8, draw.Hex(0xe4ff3a))
	msg := "TOSS"
	if g.m.Toss >= 0 {
		msg = "HIT!"
	}
	switch g.entrants[g.m.Server].device {
	case keysLeft:
		u.Label(draw.Sport, "J: "+msg, x+8, y+h+14, 21, 0.5, draw.White)
	case keysRight:
		u.Label(draw.Sport, "ENTER: "+msg, x+8, y+h+14, 21, 0.5, draw.White)
	default:
		u.Button("A", x-6, y+h+25, 12)
		u.Label(draw.Sport, msg, x+12, y+h+14, 21, 0, draw.White)
	}
}

func (g *Game) scoreboard(u *draw.UI, right bool) {
	s := &g.m.Score
	const y, rh = 20.0, 36.0
	names := [2]string{g.teamName(0), g.teamName(1)}
	nw := math.Max(120, math.Max(u.Width(draw.Sport, names[0], 21), u.Width(draw.Sport, names[1], 21))) + 58
	cols := len(s.Sets)
	if s.Format.Games > 0 {
		cols++
	}
	w := nw + float64(cols)*34 + 58
	x := 24.0
	if right {
		x = u.W - w - 24
	}
	u.Round(x-3, y-3, w+6, rh*2+8, 10, draw.White.Alpha(0.16))
	u.Round(x, y, w, rh*2+2, 7, draw.Hex(0x0c0a28).Alpha(0.90))
	serving := g.m.Players[g.m.Server].Team
	for t := range 2 {
		ry := y + float64(t)*(rh+2)
		u.Round(x+8, ry+7, 7, rh-14, 2, g.entrants[t*g.m.PerTeam()].shirt)
		u.Text(draw.Sport, names[t], x+24, ry+7, 21, 0, draw.White)
		if t == serving {
			u.Circle(x+nw-18, ry+rh/2, 6, draw.Hex(0xe4ff3a))
			if g.m.Faults > 0 {
				u.Circle(x+nw-33, ry+rh/2, 4, draw.Hex(0xff5a4a))
			}
		}
		cx := x + nw + 17
		for _, set := range s.Sets {
			c := draw.Hex(0x8088b0)
			if set[t] > set[1-t] {
				c = draw.White
			}
			u.Text(draw.Sport, strconv.Itoa(set[t]), cx, ry+6, 23, 0.5, c)
			cx += 34
		}
		if s.Format.Games > 0 {
			u.Text(draw.Sport, strconv.Itoa(s.Games[t]), cx, ry+6, 23, 0.5, draw.Hex(0x8fe0ff))
		}
		px := x + w - 52
		u.GradV(px, ry+2, 48, rh-3, 5, draw.Hex(0xffc83a), draw.Hex(0xf07a1e))
		u.Text(draw.Sport, s.PointsText(t), px+24, ry+5, 24, 0.5, draw.Hex(0x1a0c20))
	}
}
