// Topspin is an isometric arcade tennis game in the spirit of the Amiga classics.
package main

import (
	"log"
	"math"
	"os"
	"time"

	"zeroc8.topspin/internal/tennis"

	"github.com/hajimehoshi/ebiten/v2"
)

func sin(x float64) float64 { return math.Sin(x) }
func cos(x float64) float64 { return math.Cos(x) }
func exp(x float64) float64 { return math.Exp(x) }

// mod is the remainder that is never negative.
func mod(x, m float64) float64 { return x - m*math.Floor(x/m) }

func main() {
	ebiten.SetWindowTitle("Topspin")
	ebiten.SetWindowSize(1280, 720)
	ebiten.SetWindowSizeLimits(800, 450, -1, -1)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetTPS(tennis.TPS)
	if len(os.Args) > 4 && os.Args[1] == "--shot" {
		shoot(os.Args[2:])
		return
	}
	o := loadOptions()
	ebiten.SetCursorMode(ebiten.CursorModeHidden)
	ebiten.SetFullscreen(o.Fullscreen && !onWeb)
	if err := ebiten.RunGame(newApp(o, false, uint64(time.Now().UnixNano()))); err != nil {
		log.Fatal(err)
	}
}
