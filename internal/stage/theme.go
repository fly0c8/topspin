package stage

import (
	. "zeroc8.topspin/internal/geom"
	"zeroc8.topspin/internal/tennis"
)

// Theme is the look of one court.
type Theme struct {
	Name, Blurb                      string
	inner, outer, ground, line, wall uint32
	seats                            [2]uint32
	sun, sunCol, sky, bounce         V3
	Dust                             uint32
	grade                            [4]float32 // colour multiplier and saturation
	bloom                            float64
	net                              uint32
}

// Themes are in the order of tennis.Surface.
var Themes = [...]Theme{
	tennis.Hard: {
		Name: "SUNSET HARD", Blurb: "TRUE BOUNCE, ALL-ROUND PACE",
		inner: 0x2a62c8, outer: 0x1f9a8c, ground: 0x18706c, line: 0xffffff, wall: 0x1c2f6e,
		seats: [2]uint32{0x3a5fc0, 0xe86a4a},
		sun:   V3{-0.55, 1, 0.28}, sunCol: V3{1.12, 0.98, 0.80}, sky: V3{0.46, 0.52, 0.72}, bounce: V3{0.30, 0.26, 0.30},
		Dust: 0xd8e4ff, grade: [4]float32{1.04, 1.0, 0.98, 1.10}, bloom: 0.40, net: 0x10141c,
	},
	tennis.Clay: {
		Name: "RED CLAY", Blurb: "HIGH AND SLOW, LONG RALLIES",
		inner: 0xc85a30, outer: 0xb84e2a, ground: 0x94401f, line: 0xfff4e4, wall: 0x1e4a32,
		seats: [2]uint32{0x2e6a48, 0xe8dcc0},
		sun:   V3{-0.62, 1, 0.20}, sunCol: V3{1.14, 1.00, 0.80}, sky: V3{0.46, 0.50, 0.64}, bounce: V3{0.36, 0.24, 0.20},
		Dust: 0xe89060, grade: [4]float32{1.04, 1.0, 0.96, 1.08}, bloom: 0.40, net: 0x10141c,
	},
	tennis.Grass: {
		Name: "ROYAL GRASS", Blurb: "LOW AND QUICK, SHORT POINTS",
		inner: 0x55ae3a, outer: 0x3f9432, ground: 0x2f7a2a, line: 0xffffff, wall: 0x3a1f66,
		seats: [2]uint32{0x4a2f86, 0x2f7a44},
		sun:   V3{-0.50, 1, 0.34}, sunCol: V3{1.12, 1.04, 0.84}, sky: V3{0.44, 0.54, 0.70}, bounce: V3{0.24, 0.32, 0.20},
		Dust: 0xc8e890, grade: [4]float32{1.02, 1.02, 0.98, 1.08}, bloom: 0.40, net: 0x10141c,
	},
	tennis.Neon: {
		Name: "NEON NIGHT", Blurb: "FAST AND LIVELY, NO MERCY",
		inner: 0x241a5c, outer: 0x160f3c, ground: 0x0c0826, line: 0x64f4ff, wall: 0x180c3c,
		seats: [2]uint32{0x2c1a60, 0x5a1a6a},
		sun:   V3{-0.45, 1, 0.40}, sunCol: V3{0.80, 0.78, 1.05}, sky: V3{0.38, 0.30, 0.66}, bounce: V3{0.40, 0.14, 0.42},
		Dust: 0xff60e0, grade: [4]float32{1.02, 0.98, 1.06, 1.12}, bloom: 0.85, net: 0xff5ae0,
	},
}
