package main

import (
	"fmt"
	"time"

	. "zeroc8.topspin/internal/geom"
	"zeroc8.topspin/internal/tennis"

	"github.com/hajimehoshi/ebiten/v2"
)

// Device is where a player's commands come from: four controller slots, then two halves of
// the keyboard.
type Device int

const (
	pad0     Device = iota
	keysLeft Device = iota + 3
	keysRight
	deviceCount
	noDevice Device = -1
)

func (d Device) isPad() bool { return d >= 0 && d < keysLeft }
func (d Device) String() string {
	switch d {
	case keysLeft:
		return "WASD KEYS"
	case keysRight:
		return "ARROW KEYS"
	}
	return fmt.Sprintf("CONTROLLER %d", d+1)
}

// pads is what a device's controls look like right now.
type controls struct {
	stick    V2      // right and down positive, length at most 1
	shots    [4]bool // A, B, X, Y in the order of tennis.Top, Flat, Slice, Lob
	shoulder bool
	start    bool
	escape   bool
}

// Input reads Xbox controllers and the keyboard.
type Input struct {
	slots  [4]ebiten.GamepadID
	used   [4]bool
	now    [deviceCount]controls
	old    [deviceCount]controls
	queued [deviceCount]tennis.Shot // presses the simulation has not seen yet
	repeat [deviceCount]float64
	nav    [deviceCount][2]int
	script *controls // drives the first controller in automated checks
}

// assign keeps each controller in the same slot for as long as it is plugged in.
func (in *Input) assign() {
	ids := ebiten.AppendGamepadIDs(nil)
	has := func(id ebiten.GamepadID) bool {
		for _, i := range ids {
			if i == id {
				return true
			}
		}
		return false
	}
	for s := range in.slots {
		if in.used[s] && !has(in.slots[s]) {
			in.used[s] = false
		}
	}
next:
	for _, id := range ids {
		free := -1
		for s := range in.slots {
			if in.used[s] && in.slots[s] == id {
				continue next
			}
			if !in.used[s] && free < 0 {
				free = s
			}
		}
		if free >= 0 {
			in.slots[free], in.used[free] = id, true
		}
	}
}

func (in *Input) Connected(d Device) bool { return !d.isPad() || in.used[d] || in.script != nil }
func (in *Input) Pads() (n int) {
	for _, u := range in.used {
		if u {
			n++
		}
	}
	return
}

func axis(neg, pos bool) (v float64) {
	if neg {
		v--
	}
	if pos {
		v++
	}
	return
}

func readPad(id ebiten.GamepadID) (c controls) {
	std := ebiten.IsStandardGamepadLayoutAvailable(id)
	var x, y float64
	if std {
		b := func(b ebiten.StandardGamepadButton) bool { return ebiten.IsStandardGamepadButtonPressed(id, b) }
		x = ebiten.StandardGamepadAxisValue(id, ebiten.StandardGamepadAxisLeftStickHorizontal)
		y = ebiten.StandardGamepadAxisValue(id, ebiten.StandardGamepadAxisLeftStickVertical)
		c.shots = [4]bool{b(ebiten.StandardGamepadButtonRightBottom), b(ebiten.StandardGamepadButtonRightRight),
			b(ebiten.StandardGamepadButtonRightLeft), b(ebiten.StandardGamepadButtonRightTop)}
		c.shoulder = b(ebiten.StandardGamepadButtonFrontTopLeft) || b(ebiten.StandardGamepadButtonFrontTopRight) ||
			b(ebiten.StandardGamepadButtonFrontBottomLeft) || b(ebiten.StandardGamepadButtonFrontBottomRight)
		c.start = b(ebiten.StandardGamepadButtonCenterRight)
		c.escape = b(ebiten.StandardGamepadButtonCenterLeft)
		dpad := V2{axis(b(ebiten.StandardGamepadButtonLeftLeft), b(ebiten.StandardGamepadButtonLeftRight)),
			axis(b(ebiten.StandardGamepadButtonLeftTop), b(ebiten.StandardGamepadButtonLeftBottom))}
		if dpad.Len() > 0.5 {
			c.stick = dpad.Norm()
			return
		}
	} else {
		// Unknown pads: hope that the first stick and four buttons are in the usual order.
		x, y = ebiten.GamepadAxisValue(id, 0), ebiten.GamepadAxisValue(id, 1)
		for i := range 4 {
			c.shots[i] = ebiten.IsGamepadButtonPressed(id, ebiten.GamepadButton(i))
		}
		c.shoulder = ebiten.IsGamepadButtonPressed(id, 4) || ebiten.IsGamepadButtonPressed(id, 5)
		c.start = ebiten.IsGamepadButtonPressed(id, 7)
	}
	// Round dead zone, rescaled so that movement starts smoothly.
	const dead = 0.22
	if l := (V2{x, y}).Len(); l > dead {
		c.stick = V2{x, y}.Norm().Mul(min((l-dead)/0.70, 1))
	}
	return
}

func readKeys(d Device) (c controls) {
	k := func(ks ...ebiten.Key) bool {
		for _, k := range ks {
			if ebiten.IsKeyPressed(k) {
				return true
			}
		}
		return false
	}
	if d == keysLeft {
		c.stick = V2{axis(k(ebiten.KeyA), k(ebiten.KeyD)), axis(k(ebiten.KeyW), k(ebiten.KeyS))}.Limit(1)
		c.shots = [4]bool{k(ebiten.KeyJ), k(ebiten.KeyK), k(ebiten.KeyH), k(ebiten.KeyU)}
		c.shoulder = k(ebiten.KeySpace)
		c.escape = k(ebiten.KeyEscape)
		return
	}
	c.stick = V2{axis(k(ebiten.KeyArrowLeft), k(ebiten.KeyArrowRight)), axis(k(ebiten.KeyArrowUp), k(ebiten.KeyArrowDown))}.Limit(1)
	c.shots = [4]bool{k(ebiten.KeyEnter, ebiten.KeyNumpad2, ebiten.KeyNumpadEnter), k(ebiten.KeyPeriod, ebiten.KeyNumpad3),
		k(ebiten.KeyComma, ebiten.KeyNumpad1), k(ebiten.KeyL, ebiten.KeyNumpad5)}
	c.shoulder = k(ebiten.KeyShiftRight, ebiten.KeyNumpad0)
	c.escape = k(ebiten.KeyBackspace)
	return
}

func (in *Input) Poll(dt float64) {
	in.assign()
	in.old = in.now
	for d := range deviceCount {
		c := controls{}
		switch {
		case in.script != nil:
			if d == pad0 {
				c = *in.script
			}
		case d.isPad():
			if in.used[d] {
				c = readPad(in.slots[d])
			}
		default:
			c = readKeys(d)
		}
		in.now[d] = c
		for i := range 4 {
			if c.shots[i] && !in.old[d].shots[i] {
				in.queued[d] = tennis.Top + tennis.Shot(i)
			}
		}
		// Menu steps: once on push, then repeating while held.
		a, b := direction(c.stick), direction(in.old[d].stick)
		in.repeat[d] -= dt
		in.nav[d] = [2]int{}
		if a != ([2]int{}) && (a != b || in.repeat[d] <= 0) {
			in.repeat[d] = 0.11
			if a != b {
				in.repeat[d] = 0.40
			}
			in.nav[d] = a
		}
	}
}

func direction(s V2) [2]int {
	switch {
	case s.Len() < 0.55:
		return [2]int{}
	case s.X > 0 && s.X > max(s.Y, -s.Y):
		return [2]int{1, 0}
	case s.X < 0 && -s.X > max(s.Y, -s.Y):
		return [2]int{-1, 0}
	case s.Y > 0:
		return [2]int{0, 1}
	}
	return [2]int{0, -1}
}

func (in *Input) edge(d Device, f func(*controls) bool) bool { return f(&in.now[d]) && !f(&in.old[d]) }
func (in *Input) Confirm(d Device) bool {
	return in.edge(d, func(c *controls) bool { return c.shots[0] }) || in.Start(d)
}
func (in *Input) Back(d Device) bool {
	return in.edge(d, func(c *controls) bool { return c.shots[1] }) || in.Escape(d)
}
func (in *Input) Start(d Device) bool  { return in.edge(d, func(c *controls) bool { return c.start }) }
func (in *Input) Escape(d Device) bool { return in.edge(d, func(c *controls) bool { return c.escape }) }

// Any is the first device for which f holds, or noDevice.
func (in *Input) Any(f func(Device) bool) Device {
	for d := range deviceCount {
		if f(d) {
			return d
		}
	}
	return noDevice
}
func (in *Input) AnyNav() (dx, dy int) {
	for _, n := range in.nav {
		if n != ([2]int{}) {
			return n[0], n[1]
		}
	}
	return 0, 0
}

func (in *Input) TakeShot(d Device) tennis.Shot {
	s := in.queued[d]
	in.queued[d] = tennis.NoShot
	return s
}
func (in *Input) Forget() { in.queued = [deviceCount]tennis.Shot{} }
func (in *Input) HeldShot(d Device) tennis.Shot {
	for i, h := range in.now[d].shots {
		if h {
			return tennis.Top + tennis.Shot(i)
		}
	}
	return tennis.NoShot
}

// Rumble shakes a controller; it does nothing for keyboards.
func (in *Input) Rumble(d Device, strong, weak float64, ms int) {
	if d.isPad() && in.used[d] {
		ebiten.VibrateGamepad(in.slots[d], &ebiten.VibrateGamepadOptions{
			Duration: time.Duration(ms) * time.Millisecond, StrongMagnitude: strong, WeakMagnitude: weak,
		})
	}
}
