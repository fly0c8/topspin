package main

import (
	"image"
	"image/png"
	"log"
	"os"
	"slices"
	"strconv"
	"strings"

	. "zeroc8.topspin/internal/geom"
	"zeroc8.topspin/internal/stage"
	"zeroc8.topspin/internal/tennis"

	"github.com/hajimehoshi/ebiten/v2"
)

// shooter plays a scene without a person and saves a picture of it:
//
//	topspin --shot <scene>[:n] <seconds> <file.png> [tv] [flip] [crt] [fast]
//
// Scenes are title, setup, lobby, versus, help, options, singles, doubles, results and
// paused; n picks the court or the round. It is for checking the game on machines without
// controllers.
type shooter struct {
	*App
	secs float64
	file string
	img  *ebiten.Image
	drew int
}

func shoot(args []string) {
	o := Options{Fine: !slices.Contains(args, "fast"), CRT: slices.Contains(args, "crt")}
	if slices.Contains(args, "tv") {
		o.View = stage.TV
	} else if slices.Contains(args, "flip") {
		o.View = stage.IsoFlipped
	}
	secs, err := strconv.ParseFloat(args[1], 64)
	if err != nil {
		log.Fatal(err)
	}
	s := &shooter{App: newApp(o, true, 7), secs: secs, file: args[2]}
	s.stageScene(args[0])
	if err := ebiten.RunGame(s); err != nil {
		log.Fatal(err)
	}
}

func (s *shooter) stageScene(name string) {
	name, num, _ := strings.Cut(name, ":")
	n, _ := strconv.Atoi(num)
	a := s.App
	a.court, a.host, a.level = n%4, pad0, 2
	a.in.script = &controls{}
	a.demo = newDemo(a.court, 3)
	switch name {
	case "title":
	case "setup":
		a.go_(setup, 1)
	case "help":
		a.go_(help, 0)
	case "options":
		a.go_(options, 2)
	case "lobby":
		a.mode, a.doubles = multi, n >= 4
		a.join(pad0)
		a.join(pad0 + 1)
		if a.doubles {
			a.join(keysLeft)
		}
		a.go_(lobby, 0)
	case "versus":
		a.mode, a.round = tour, n%4
		a.join(pad0)
		a.go_(versus, 0)
	default:
		a.mode, a.doubles = multi, name == "doubles"
		if name == "results" {
			a.length = 0
		} else {
			a.join(pad0)
			if a.doubles {
				a.join(pad0 + 1)
				a.join(pad0 + 2)
			}
		}
		a.startMatch()
		if name == "paused" {
			a.go_(paused, 1)
		}
	}
}

func (s *shooter) Update() error {
	if s.drew > 1 {
		return s.save()
	}
	if s.secs > 0 {
		for t := 0; t < int(s.secs*tennis.TPS); t++ {
			if s.game != nil {
				// Let a computer brain work the first controller.
				me := slices.IndexFunc(s.game.entrants, func(e entrant) bool { return e.device == pad0 })
				if me >= 0 {
					b := s.game.brains[me].Think(s.game.m, me, s.game.human)
					*s.in.script = script(b, &s.opts)
				}
			}
			s.step(tennis.DT)
		}
		s.secs = 0
	}
	return nil
}

func script(b tennis.Input, o *Options) (c controls) {
	cam := stage.NewCam(o.View, 1, 1)
	// Undo the conversion from screen to court.
	r, u := cam.Right.XZ(), cam.Fwd.XZ().Norm()
	c.stick = V2{b.Move.Dot(r), -b.Move.Dot(u)}
	shot := b.Held
	if shot == tennis.NoShot {
		shot = b.Pressed
	}
	if shot != tennis.NoShot {
		c.shots[shot-tennis.Top] = true
	}
	c.shoulder = b.Super
	return
}

func (s *shooter) Draw(dst *ebiten.Image) {
	s.App.Draw(dst)
	if s.secs == 0 {
		s.drew++
		if s.img == nil {
			s.img = ebiten.NewImage(dst.Bounds().Dx(), dst.Bounds().Dy())
		}
		s.img.DrawImage(dst, nil)
	}
}

func (s *shooter) save() error {
	b := s.img.Bounds()
	out := image.NewRGBA(b)
	s.img.ReadPixels(out.Pix)
	f, err := os.Create(s.file)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := png.Encode(f, out); err != nil {
		return err
	}
	return ebiten.Termination
}
