package main

import (
	"encoding/json"

	"zeroc8.topspin/internal/stage"
)

// Options are the player's preferences. They are kept between sessions where possible.
type Options struct {
	Music, Sound int // 0 to 10
	View         stage.View
	CourtStick   bool // stick up means "away along the court", not "up the screen"
	CRT          bool
	Fine         bool // smoother edges at four times the pixels
	Fullscreen   bool
}

func loadOptions() Options {
	o := Options{Music: 6, Sound: 8, Fine: fineByDefault}
	if b := loadSettings(); b != nil {
		// A damaged file just leaves the defaults in place.
		_ = json.Unmarshal(b, &o)
	}
	o.Music, o.Sound = min(max(o.Music, 0), 10), min(max(o.Sound, 0), 10)
	if o.View < stage.Iso || o.View > stage.TV {
		o.View = stage.Iso
	}
	return o
}

func (o *Options) save() {
	if b, err := json.MarshalIndent(o, "", "  "); err == nil {
		saveSettings(b)
	}
}
