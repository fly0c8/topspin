package main

import (
	"testing"

	"zeroc8.topspin/internal/draw"
	. "zeroc8.topspin/internal/geom"
	"zeroc8.topspin/internal/stage"
	"zeroc8.topspin/internal/tennis"
)

// rig is the app without a window: one scripted controller in slot one.
type rig struct {
	*App
	t *testing.T
}

func newRig(t *testing.T) rig {
	a := &App{opts: Options{}, audio: NewAudio(true), rng: NewRNG(3), ui: &draw.UI{}, length: 1, level: 1, host: keysLeft}
	a.demo = newDemo(0, 1)
	a.in.script = &controls{}
	return rig{a, t}
}

// tap presses controls for a moment and lets go.
func (r rig) tap(c controls) {
	for _, s := range []controls{c, {}} {
		*r.in.script = s
		for range 18 {
			r.step(tennis.DT)
		}
	}
}

var (
	btnA  = controls{shots: [4]bool{true}}
	btnB  = controls{shots: [4]bool{false, true}}
	start = controls{start: true}
	down  = controls{stick: V2{X: 0, Y: 1}}
	right = controls{stick: V2{X: 1, Y: 0}}
)

func (r rig) want(s screen) {
	r.t.Helper()
	if r.screen != s {
		r.t.Fatalf("on screen %d, want %d", r.screen, s)
	}
}

// finish lets a computer brain work the controller until the match ends.
func (r rig) finish() {
	r.t.Helper()
	g := r.game
	for i := range g.entrants {
		if g.entrants[i].device == pad0 {
			for n := 0; r.screen == play; n++ {
				if n > 3000*tennis.TPS {
					r.t.Fatal("match never ends")
				}
				*r.in.script = script(g.brains[i].Think(g.m, i, g.human), &r.opts)
				r.step(tennis.DT)
			}
		}
	}
	*r.in.script = controls{}
	r.wait(2)
}

func (r rig) wait(secs float64) {
	for range int(secs * tennis.TPS) {
		r.step(tennis.DT)
	}
}

func TestSinglePlayerFlow(t *testing.T) {
	r := newRig(t)
	r.tap(btnA)
	r.want(setup)
	r.tap(btnB)
	r.want(title)
	r.tap(btnA)
	r.tap(down) // wraps round to FORMAT
	r.tap(right)
	if !r.doubles {
		t.Fatal("format did not change")
	}
	r.tap(right)
	for range 4 {
		r.tap(down)
	}
	r.tap(btnA)
	r.want(lobby)
	r.tap(right)
	if len(r.seats) != 1 || r.seats[0].team != 1 || r.seats[0].device != pad0 {
		t.Fatal("seat", r.seats)
	}
	r.tap(down)
	if r.seats[0].look != 1 {
		t.Fatal("look did not change")
	}
	r.tap(btnA)
	r.want(play)
	if !r.game.human[1] || r.game.human[0] {
		t.Fatal("the person should be on the far side")
	}
	r.tap(start)
	r.want(paused)
	r.tap(start)
	r.want(play)
	r.finish()
	r.want(results)
	r.tap(btnA)
	r.want(play) // rematch
	r.tap(start)
	for range 3 {
		r.tap(down)
	}
	r.tap(btnA)
	r.want(title)
}

func TestWorldTour(t *testing.T) {
	r := newRig(t)
	r.tap(down)
	r.tap(down)
	r.tap(btnA)
	r.want(lobby)
	r.tap(btnA)
	r.want(versus)
	for round := range rounds {
		names := r.lineup()
		if names[0].look == names[1].look {
			t.Fatal("playing against yourself")
		}
		r.wait(0.5) // the screen ignores presses that come too soon
		r.tap(btnA)
		r.want(play)
		if r.game.m.Surface != rounds[round].surface {
			t.Fatal("wrong court")
		}
		// Skip the tennis: hand the person a lead of match point.
		m := r.game.m
		m.Score.Games, m.Score.Pts = [2]int{2, 0}, [2]int{3, 0}
		for m.Score.Winner < 0 && m.Score.Games[0] < 3 {
			if m.Score.Point(0) == tennis.WonMatch {
				break
			}
		}
		m.Phase = tennis.Finished
		r.tap(controls{})
		r.want(results)
		r.wait(1)
		r.tap(btnA)
	}
	if r.screen != title {
		t.Fatal("the champion returns to the title, not to", r.screen)
	}
}

func TestLobbyFillsUp(t *testing.T) {
	a := newRig(t).App
	a.mode, a.doubles = multi, true
	for d := range Device(5) {
		if got := a.join(d); got != (d < 4) {
			t.Fatalf("device %d joined: %v", d, got)
		}
	}
	teams, looks, numbers := [2]int{}, map[int]bool{}, map[int]bool{}
	for _, s := range a.seats {
		teams[s.team]++
		looks[s.look] = true
		numbers[s.number] = true
	}
	if teams != [2]int{2, 2} || len(looks) != 4 || len(numbers) != 4 {
		t.Fatal("seats", a.seats)
	}
	for _, e := range a.lineup() {
		if e.device == noDevice {
			t.Fatal("a person lost their place")
		}
	}
	a.changeTeam(0, 1)
	if len(a.lineup()) != 4 {
		t.Fatal("swapping sides lost someone")
	}
	a.doubles = false
	a.screenT = 0
	a.updateLobby()
	if len(a.seats) != 2 {
		t.Fatal("singles has two places, not", len(a.seats))
	}
}

func TestStickFollowsScreen(t *testing.T) {
	for _, v := range []stage.View{stage.Iso, stage.IsoFlipped, stage.TV} {
		c := stage.NewCam(v, 1000, 1000)
		o := c.Px(V3{})
		for _, s := range []V2{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}} {
			g := c.Ground(s)
			if d := c.Px(V3{X: g.X, Z: g.Y}).Sub(o).Norm(); d.Dot(s) < 0.99 {
				t.Errorf("view %d: stick %v moves the player %v on screen", v, s, d)
			}
		}
	}
}

func TestPlayersStayInView(t *testing.T) {
	m := tennis.NewMatch(true, tennis.Hard, lengths[1].format, 1)
	for m.Phase != tennis.Serving {
		m.Tick(make([]tennis.Input, 4))
	}
	for _, v := range []stage.View{stage.Iso, stage.IsoFlipped, stage.TV} {
		c := stage.NewCam(v, 1280, 720)
		for _, dir := range []V2{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}, {X: 1, Y: 1}, {X: -1, Y: -1}, {X: 1, Y: -1}, {X: -1, Y: 1}} {
			in := make([]tennis.Input, 4)
			for i := range in {
				in[i].Move = dir
			}
			for range 6 * tennis.TPS {
				m.Tick(in)
			}
			for _, p := range m.Players {
				// The waist has to be on the screen.
				if s := c.Px(p.Pos.Add(V3{Y: 1.2})); s.X < 10 || s.Y < 10 || s.X > 1270 || s.Y > 710 {
					t.Errorf("view %d: player at %v is off screen at %v", v, p.Pos, s)
				}
			}
		}
	}
}
