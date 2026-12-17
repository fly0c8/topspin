package main

import (
	"bytes"

	. "zeroc8.topspin/internal/geom"
	"zeroc8.topspin/internal/synth"

	"github.com/hajimehoshi/ebiten/v2/audio"
)

type tune int

const (
	menuTune tune = iota
	matchTune
	noTune
)

// Audio plays effects and music. Sounds are made on a background goroutine at start-up, so
// the title appears at once; anything not ready yet is simply silent.
type Audio struct {
	ctx      *audio.Context // nil when muted for tests
	sfx      [synth.Count][]byte
	ready    chan struct{}
	live     []*audio.Player
	tunes    [2]*audio.Player
	ambience *audio.Player
	playing  tune
	level    float64

	MusicVol, SfxVol float64
}

func NewAudio(mute bool) *Audio {
	a := &Audio{playing: noTune, ready: make(chan struct{})}
	if mute {
		return a
	}
	a.ctx = audio.NewContext(synth.Rate)
	var loops [3][]byte
	go func() {
		for s := range synth.Count {
			a.sfx[s] = synth.Stereo16(synth.Make(s), nil)
		}
		loops[0] = synth.Stereo16(synth.MenuTune.Render())
		loops[1] = synth.Stereo16(synth.MatchTune.Render())
		loops[2] = synth.Stereo16(synth.Ambience(), nil)
		for i, b := range loops {
			p, err := a.ctx.NewPlayer(audio.NewInfiniteLoop(bytes.NewReader(b), int64(len(b))))
			if err != nil {
				continue // no music is better than no game
			}
			if i < 2 {
				a.tunes[i] = p
			} else {
				a.ambience = p
			}
		}
		close(a.ready)
	}()
	return a
}

func (a *Audio) ok() bool {
	if a.ctx == nil {
		return false
	}
	select {
	case <-a.ready:
		return true
	default:
		return false
	}
}

func (a *Audio) Play(s synth.Sfx, vol float64) {
	if !a.ok() || vol*a.SfxVol <= 0 {
		return
	}
	live := a.live[:0]
	for _, p := range a.live {
		if p.IsPlaying() {
			live = append(live, p)
		} else {
			p.Close()
		}
	}
	a.live = live
	if len(a.live) > 20 {
		return
	}
	p := a.ctx.NewPlayerFromBytes(a.sfx[s])
	p.SetVolume(Clamp01(vol * a.SfxVol))
	p.Play()
	a.live = append(a.live, p)
}

// Update fades the wanted tune in. crowd is the loudness of the stadium.
func (a *Audio) Update(t tune, gain, crowd, dt float64) {
	if !a.ok() {
		return
	}
	if a.playing != t {
		if a.playing != noTune && a.tunes[a.playing] != nil {
			a.tunes[a.playing].Pause()
		}
		a.playing, a.level = t, 0
		if p := a.tunes[t]; p != nil {
			_ = p.Rewind()
		}
	}
	a.level += (gain - a.level) * Approach(3, dt)
	set := func(p *audio.Player, v float64) {
		if p == nil {
			return
		}
		p.SetVolume(Clamp01(v))
		if !p.IsPlaying() && v > 0.001 {
			p.Play()
		} else if p.IsPlaying() && v <= 0.001 {
			p.Pause()
		}
	}
	set(a.tunes[t], a.level*a.MusicVol)
	set(a.ambience, crowd*a.SfxVol)
}
