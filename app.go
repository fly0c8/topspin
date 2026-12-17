package main

import (
	"strconv"
	"strings"

	"zeroc8.topspin/internal/draw"
	. "zeroc8.topspin/internal/geom"
	"zeroc8.topspin/internal/stage"
	"zeroc8.topspin/internal/synth"
	"zeroc8.topspin/internal/tennis"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

type screen int

const (
	title screen = iota
	setup
	lobby
	help
	options
	versus
	play
	paused
	results
)

type mode int

const (
	single mode = iota
	multi
	tour
)

var lengths = [...]struct {
	name   string
	format tennis.Format
}{
	{"TIE-BREAK TO 7", tennis.Format{Games: 0, Sets: 1}},
	{"SHORT SET (3 GAMES)", tennis.Format{Games: 3, Sets: 1}},
	{"FULL SET (6 GAMES)", tennis.Format{Games: 6, Sets: 1}},
	{"BEST OF 3 SETS", tennis.Format{Games: 6, Sets: 2}},
}

var levels = [...]struct {
	name  string
	skill float64
}{{"ROOKIE", 0.02}, {"CLUB", 0.22}, {"TOUR", 0.42}, {"LEGEND", 0.80}}

var rounds = [...]struct {
	title   string
	surface tennis.Surface
	skill   float64
}{
	{"FIRST ROUND", tennis.Clay, 0.04},
	{"QUARTER-FINAL", tennis.Grass, 0.18},
	{"SEMI-FINAL", tennis.Hard, 0.32},
	{"THE FINAL", tennis.Neon, 0.50},
}

// seat is a person who has joined in the lobby.
type seat struct {
	device       Device
	number, team int
	look         int
}

// App moves between the screens and draws them.
type App struct {
	screen    screen
	screenT   float64
	time      float64
	cursor    int
	mode      mode
	fromPause bool
	doubles   bool
	court     int
	length    int
	level     int
	host      Device
	seats     []seat
	round     int
	champion  bool
	lostPad   bool
	quit      bool
	eased     bool
	slowFor   float64

	opts  Options
	in    Input
	audio *Audio
	game  *Game
	demo  *Game
	rng   *RNG
	ui    *draw.UI
	stage *stage.Stage
	fx    stage.FX // empty, for the lobby
}

func newApp(o Options, mute bool, seed uint64) *App {
	a := &App{opts: o, audio: NewAudio(mute), rng: NewRNG(seed), ui: draw.NewUI(), stage: stage.New(),
		length: 1, level: 1, host: keysLeft}
	a.demo = newDemo(0, seed)
	return a
}

func computer(look int, skill float64) entrant {
	l := &stage.Cast[look%len(stage.Cast)]
	return entrant{device: noDevice, name: l.Name, look: l, shirt: draw.Hex(l.Shirt), skill: skill}
}

func newDemo(court int, seed uint64) *Game {
	var es []entrant
	for i := range 4 {
		es = append(es, computer(int(seed%8)+i*3, 0.75))
	}
	return newGame(es, tennis.Surface(court), tennis.Format{Games: 6, Sets: 2}, seed, true)
}

func (a *App) go_(s screen, cursor int) {
	a.screen, a.cursor, a.screenT = s, cursor, 0
	a.in.Forget()
}
func (a *App) blip(s synth.Sfx) { a.audio.Play(s, 0.8) }

// Layout makes one drawing pixel one real pixel, also on high density displays.
func (a *App) Layout(w, h int) (int, int) { panic("LayoutF is used instead") }
func (a *App) LayoutF(w, h float64) (float64, float64) {
	k := ebiten.Monitor().DeviceScaleFactor()
	return w * k, h * k
}

func (a *App) Update() error {
	a.step(1.0 / tennis.TPS)
	if a.quit {
		return ebiten.Termination
	}
	return nil
}

func (a *App) step(dt float64) {
	a.time += dt
	a.screenT += dt
	a.in.Poll(dt)
	if inpututil.IsKeyJustPressed(ebiten.KeyF11) {
		a.toggleFullscreen()
	}
	a.easeGraphics()
	a.audio.MusicVol, a.audio.SfxVol = float64(a.opts.Music)/10, float64(a.opts.Sound)/10
	a.update(dt)

	t, gain, crowd := menuTune, 0.85, 0.0
	switch a.screen {
	case play:
		t, gain, crowd = matchTune, 0.45, 0.35+0.5*a.game.excite
	case paused:
		t, gain = matchTune, 0.18
	}
	a.audio.Update(t, gain, crowd, dt)
}

// easeGraphics drops to the faster drawing mode, once, if this computer cannot keep up.
func (a *App) easeGraphics() {
	if a.eased || !a.opts.Fine || a.in.script != nil || a.time < 5 {
		return
	}
	fps := ebiten.ActualFPS()
	if fps > 1 && fps < 42 && ebiten.IsFocused() {
		if a.slowFor += 1.0 / tennis.TPS; a.slowFor > 2 {
			a.eased, a.opts.Fine = true, false
		}
	} else {
		a.slowFor = 0
	}
}

func (a *App) toggleFullscreen() {
	a.opts.Fullscreen = !ebiten.IsFullscreen()
	ebiten.SetFullscreen(a.opts.Fullscreen)
	a.opts.save()
}

// menu moves the cursor. It reports whether the row was chosen and any left/right step.
func (a *App) menu(rows int) (chosen bool, dx int) {
	dx, dy := a.in.AnyNav()
	if dy != 0 {
		a.cursor = (a.cursor + dy + rows) % rows
		a.blip(synth.Move)
	}
	if d := a.in.Any(a.in.Confirm); d != noDevice {
		a.host = d
		a.blip(synth.Select)
		return true, dx
	}
	return false, dx
}

func (a *App) backed() bool {
	if a.in.Any(a.in.Back) == noDevice {
		return false
	}
	a.blip(synth.Back)
	return true
}

func (a *App) newDemo() { a.demo = newDemo(a.court, uint64(a.rng.Intn(9999))) }

func (a *App) update(dt float64) {
	if a.screen < play && !(a.screen == options && a.fromPause) {
		a.demo.update(dt, &a.in, a.audio, &a.opts)
		if a.demo.finished() {
			a.newDemo()
		}
	}
	switch a.screen {
	case title:
		a.updateTitle()
	case setup:
		a.updateSetup()
	case lobby:
		a.updateLobby()
	case help:
		if a.backed() || a.in.Any(a.in.Confirm) != noDevice {
			a.go_(title, 3)
		}
	case options:
		a.updateOptions()
	case versus:
		if a.screenT > 0.4 && a.in.Any(a.in.Confirm) != noDevice {
			a.blip(synth.Select)
			a.startMatch()
		} else if a.backed() {
			a.openLobby()
		}
	case play:
		a.updatePlay(dt)
	case paused:
		a.updatePaused()
	case results:
		a.updateResults(dt)
	}
}

func (a *App) titleItems() []string {
	items := []string{"SINGLE PLAYER", "MULTIPLAYER", "WORLD TOUR", "HOW TO PLAY", "OPTIONS", "QUIT"}
	if onWeb {
		items = items[:5] // a web page closes with its tab
	}
	return items
}

func (a *App) updateTitle() {
	ok, _ := a.menu(len(a.titleItems()))
	if !ok {
		return
	}
	switch a.cursor {
	case 0, 1:
		a.mode = mode(a.cursor)
		a.seats = nil
		a.go_(setup, 4)
	case 2:
		a.mode, a.doubles, a.round, a.seats = tour, false, 0, nil
		a.openLobby()
	case 3:
		a.go_(help, 0)
	case 4:
		a.fromPause = false
		a.go_(options, 0)
	default:
		a.quit = true
	}
}

func (a *App) updateSetup() {
	ok, dx := a.menu(5)
	if a.cursor == 4 {
		if ok {
			a.openLobby()
		} else if a.backed() {
			a.go_(title, int(a.mode))
		}
		return
	}
	if ok {
		dx = 1
	}
	if dx == 0 {
		if a.backed() {
			a.go_(title, int(a.mode))
		}
		return
	}
	turn := func(v *int) { *v = (*v + dx + 4) % 4 }
	switch a.cursor {
	case 0:
		a.doubles = !a.doubles
	case 1:
		turn(&a.court)
		a.newDemo()
	case 2:
		turn(&a.length)
	case 3:
		turn(&a.level)
	}
	a.blip(synth.Move)
}

func (a *App) updatePlay(dt float64) {
	g := a.game
	g.update(dt, &a.in, a.audio, &a.opts)
	a.lostPad = false
	for _, s := range a.seats {
		a.lostPad = a.lostPad || !a.in.Connected(s.device)
	}
	pause := a.in.Any(func(d Device) bool { return a.in.Start(d) || a.in.Escape(d) }) != noDevice
	switch {
	case g.finished():
		a.champion = a.mode == tour && g.m.Score.Winner == 0 && a.round == len(rounds)-1
		a.go_(results, 0)
	case pause || a.lostPad:
		a.blip(synth.Back)
		a.go_(paused, 0)
	}
}

func (a *App) updatePaused() {
	ok, _ := a.menu(4)
	resume := a.screenT > 0.2 && a.in.Any(func(d Device) bool { return a.in.Start(d) || a.in.Back(d) }) != noDevice
	switch {
	case resume || (ok && a.cursor == 0):
		a.go_(play, 0)
	case !ok:
	case a.cursor == 1:
		a.fromPause = true
		a.go_(options, 0)
	case a.cursor == 2:
		a.startMatch()
	default:
		a.leave()
	}
}

func (a *App) updateResults(dt float64) {
	a.game.update(dt, &a.in, a.audio, &a.opts)
	if a.screenT < 0.8 {
		return
	}
	ok, _ := a.menu(2)
	switch {
	case !ok:
	case a.cursor == 1 || a.champion:
		a.leave()
	case a.mode == tour:
		if a.game.m.Score.Winner == 0 {
			a.round++
		}
		a.go_(versus, 0)
	default:
		a.startMatch()
	}
}

func (a *App) leave() {
	a.game = nil
	a.go_(title, 0)
}

// ---------------------------------------------------------------- lobby

func (a *App) perTeam() int {
	if a.doubles {
		return 2
	}
	return 1
}

func (a *App) openLobby() {
	if a.seatOf(a.host) < 0 {
		a.seats = nil
		a.join(a.host)
	}
	a.go_(lobby, 0)
}

func (a *App) seatOf(d Device) int {
	for i, s := range a.seats {
		if s.device == d {
			return i
		}
	}
	return -1
}

func (a *App) lookTaken(look, except int) bool {
	for i, s := range a.seats {
		if i != except && s.look == look {
			return true
		}
	}
	return false
}

func (a *App) join(d Device) bool {
	count := [2]int{}
	taken := [5]bool{}
	for _, s := range a.seats {
		count[s.team]++
		taken[s.number] = true
	}
	if len(a.seats) >= a.perTeam()*2 {
		return false
	}
	s := seat{device: d, number: 1}
	for taken[s.number] {
		s.number++
	}
	if count[0] > count[1] || count[0] >= a.perTeam() {
		s.team = 1
	}
	for a.lookTaken(s.look, -1) {
		s.look++
	}
	a.seats = append(a.seats, s)
	return true
}

func (a *App) updateLobby() {
	// Doubles may have become singles since people joined.
	room := [2]int{a.perTeam(), a.perTeam()}
	kept := a.seats[:0]
	for _, s := range a.seats {
		if room[s.team] > 0 {
			room[s.team]--
			kept = append(kept, s)
		}
	}
	a.seats = kept
	if a.screenT < 0.1 {
		return
	}
	for d := range deviceCount {
		i := a.seatOf(d)
		if i < 0 {
			switch {
			case a.in.Confirm(d) && (a.mode == multi || len(a.seats) == 0):
				if a.join(d) {
					a.blip(synth.Join)
				} else {
					a.blip(synth.Fault)
				}
			case a.in.Back(d) && len(a.seats) == 0:
				a.leaveLobby()
				return
			}
			continue
		}
		s := &a.seats[i]
		n := a.in.nav[d]
		if n[1] != 0 {
			for {
				s.look = (s.look + n[1] + len(stage.Cast)) % len(stage.Cast)
				if !a.lookTaken(s.look, i) {
					break
				}
			}
			a.blip(synth.Move)
		}
		if n[0] != 0 && a.mode != tour {
			a.changeTeam(i, (n[0]+1)/2)
		}
		switch {
		case a.in.Back(d):
			a.blip(synth.Back)
			if a.mode == multi && len(a.seats) > 1 {
				a.seats = append(a.seats[:i], a.seats[i+1:]...)
			} else {
				a.leaveLobby()
			}
			return
		case a.in.Confirm(d):
			a.blip(synth.Select)
			if a.mode == tour {
				a.go_(versus, 0)
			} else {
				a.startMatch()
			}
			return
		}
	}
}

// changeTeam moves a seat over, swapping with the last to join if that side is full.
func (a *App) changeTeam(i, team int) {
	if a.seats[i].team == team {
		return
	}
	n, last := 0, -1
	for j, s := range a.seats {
		if s.team == team {
			n, last = n+1, j
		}
	}
	if n >= a.perTeam() {
		a.seats[last].team = 1 - team
	}
	a.seats[i].team = team
	a.blip(synth.Move)
}

func (a *App) leaveLobby() {
	if a.mode == tour {
		a.go_(title, 2)
	} else {
		a.go_(setup, 4)
	}
}

// lineup is who will play where: people first on each side, then the computer.
func (a *App) lineup() (es []entrant) {
	skill := levels[a.level].skill
	if a.mode == tour {
		skill = rounds[a.round].skill
	}
	var spare []int
	for i := range stage.Cast {
		l := len(stage.Cast) - 1 - i
		if !a.lookTaken(l, -1) {
			spare = append(spare, l)
		}
	}
	if a.mode == tour {
		spare = spare[a.round:] // a new opponent every round
	}
	for team := range 2 {
		n, people := 0, 0
		for _, s := range a.seats {
			if s.team == team {
				l := &stage.Cast[s.look]
				es = append(es, entrant{device: s.device, number: s.number, name: "PLAYER " + strconv.Itoa(s.number),
					look: l, shirt: playerColors[s.number-1], skill: 1})
				n, people = n+1, people+1
			}
		}
		for ; n < a.perTeam(); n++ {
			sk := skill
			if people > 0 {
				sk += 0.1 // a computer partner should not let anyone down
			}
			es = append(es, computer(spare[0], sk))
			spare = spare[1:]
		}
	}
	return
}

func (a *App) startMatch() {
	surface, format := tennis.Surface(a.court), lengths[a.length].format
	if a.mode == tour {
		surface, format = rounds[a.round].surface, lengths[1].format
	}
	a.game = newGame(a.lineup(), surface, format, uint64(a.rng.Intn(1<<24)), false)
	a.go_(play, 0)
}

// ---------------------------------------------------------------- options

type optionRow struct {
	label, value string
	change       func(dx int)
}

func (a *App) optionRows() []optionRow {
	o := &a.opts
	vol := func(v int) string {
		if v == 0 {
			return "OFF"
		}
		return strconv.Itoa(v)
	}
	pick := func(b bool, yes, no string) string {
		if b {
			return yes
		}
		return no
	}
	step := func(v *int) func(int) { return func(dx int) { *v = min(max(*v+dx, 0), 10) } }
	return []optionRow{
		{"MUSIC", vol(o.Music), step(&o.Music)},
		{"SOUND", vol(o.Sound), step(&o.Sound)},
		{"CAMERA", [...]string{"ISOMETRIC", "ISOMETRIC FLIPPED", "BEHIND THE BASELINE"}[o.View],
			func(dx int) { o.View = (o.View + stage.View(dx) + 3) % 3 }},
		{"STICK UP MEANS", pick(o.CourtStick, "ALONG THE COURT", "UP THE SCREEN"), func(int) { o.CourtStick = !o.CourtStick }},
		{"CRT SCANLINES", pick(o.CRT, "ON", "OFF"), func(int) { o.CRT = !o.CRT }},
		{"GRAPHICS", pick(o.Fine, "FINE", "FAST"), func(int) { o.Fine = !o.Fine }},
		{"FULL SCREEN", pick(ebiten.IsFullscreen(), "ON", "OFF"), func(int) { a.toggleFullscreen() }},
		{"DONE", "", nil},
	}
}

func (a *App) updateOptions() {
	rows := a.optionRows()
	ok, dx := a.menu(len(rows))
	if a.backed() || (ok && a.cursor == len(rows)-1) {
		a.opts.save()
		if a.fromPause {
			a.go_(paused, 1)
		} else {
			a.go_(title, 4)
		}
		return
	}
	if ok {
		dx = 1
	}
	if f := rows[a.cursor].change; f != nil && dx != 0 {
		f(dx)
		a.blip(synth.Move)
	}
}

// ---------------------------------------------------------------- drawing

func (a *App) Draw(dst *ebiten.Image) {
	a.ui.Begin(dst)
	w, h := float64(dst.Bounds().Dx()), float64(dst.Bounds().Dy())
	var s *stage.Scene
	inMatch := a.game != nil && (a.screen >= play || (a.screen == options && a.fromPause))
	switch {
	case inMatch:
		s = a.game.scene(&a.opts)
	case a.screen == lobby || a.screen == versus:
		s = a.lobbyScene(w / h)
	default:
		o := a.opts
		o.View = stage.Iso
		s = a.demo.scene(&o)
	}
	switch a.screen {
	case play, lobby, versus:
	case title:
		s.Dim = 0.50
	default:
		s.Dim = 0.75
	}
	a.stage.Draw(dst, s, a.ui)
	cam := stage.Camera(s, w, h)
	switch a.screen {
	case title:
		a.drawTitle()
	case setup:
		a.drawSetup()
	case lobby, versus:
		a.drawLobby(s, &cam)
	case help:
		a.drawHelp()
	case options:
		a.drawOptions()
	case play:
		a.game.hud(a.ui, &cam)
	case paused:
		a.drawPaused()
	case results:
		a.drawResults()
	}
}

func (a *App) shine() float64 { return Fract(a.time*0.35)*3 - 0.6 }

func (a *App) heading(s string) {
	u := a.ui
	size := 64.0
	if w := u.Width(draw.Sport, s, size); w > u.W*0.9 {
		size = float64(int(size * u.W * 0.9 / w))
	}
	u.Headline(s, u.W/2, 34, size, 0.5, 1, draw.Copper, 1, a.shine())
}

func (a *App) row(i int, y, w float64, label, value string) {
	u, x := a.ui, a.ui.W/2
	on := i == a.cursor
	if on {
		p := 0.5 + 0.5*sin(a.time*5)
		u.Round(x-w/2-3, y-3, w+6, 48, 14, draw.Hex(0xffd23e).Alpha(0.45+0.4*p))
		u.GradV(x-w/2, y, w, 42, 11, draw.Hex(0xff9a28), draw.Hex(0xd8283c))
	} else {
		u.Round(x-w/2, y, w, 42, 11, draw.Hex(0x140e3a).Alpha(0.80))
	}
	c, lc := draw.Hex(0xc4cdf4), draw.Hex(0x9aa6dc)
	if on {
		c, lc = draw.White, draw.Hex(0xfff0c0)
	}
	if value == "" {
		u.Label(draw.Sport, label, x, y+8, 26, 0.5, c)
		return
	}
	u.Label(draw.Sport, label, x-w/2+24, y+9.5, 23, 0, lc)
	vx := x + w/2 - 46
	u.Label(draw.Sport, value, vx, y+9.5, 23, 1, c)
	if on {
		n := sin(a.time*6) * 2
		u.Label(draw.Sport, "<", vx-u.Width(draw.Sport, value, 23)-12-n, y+9.5, 23, 1, draw.White)
		u.Label(draw.Sport, ">", vx+12+n, y+9.5, 23, 0, draw.White)
	}
}

func (a *App) footer(items ...[2]string) {
	u := a.ui
	w := -26.0
	for _, it := range items {
		w += u.Width(draw.Sport, it[1], 20) + 56
	}
	x, y := u.W/2-w/2, u.H-34
	u.Round(x-18, y-20, w+36, 40, 20, draw.Ink.Alpha(0.74))
	for _, it := range items {
		u.Button(it[0], x+12, y, 12)
		u.Text(draw.Sport, it[1], x+31, y-10, 20, 0, draw.White)
		x += u.Width(draw.Sport, it[1], 20) + 56
	}
}

func (a *App) drawTitle() {
	u := a.ui
	// Glowing raster bars, the signature Amiga copper effect.
	for i, h := range [...]uint32{0xff3a3a, 0xff9a20, 0xffe040, 0x40e070, 0x40a0ff, 0xc050ff} {
		p := a.time*1.1 + float64(i)*0.55
		y, k := 128+sin(p)*74, 0.34+0.20*cos(p)
		c := draw.Hex(h)
		hi := draw.Mix(c, draw.White, 0.35).Alpha(k)
		u.Glow(0, y-10, u.W, 10, c.Alpha(0), hi)
		u.Glow(0, y, u.W, 10, hi, c.Alpha(0))
	}
	u.Headline("TOPSPIN", u.W/2, 44, 168, 0.5, 1+0.5*exp(-a.screenT*6), draw.Copper, 1, a.shine())
	u.Label(draw.Pixel, "ARCADE TENNIS", u.W/2, 226, 20, 0.5, draw.Hex(0xbfe9ff))
	for i, s := range a.titleItems() {
		a.row(i, 272+float64(i)*53, 400, s, "")
	}
	msg, c := "NO CONTROLLER FOUND - KEYBOARD WORKS TOO", draw.Hex(0xffc890)
	if onWeb {
		msg = "PRESS A BUTTON ON YOUR CONTROLLER, OR USE THE KEYBOARD"
	}
	if n := a.in.Pads(); n == 1 {
		msg, c = "1 CONTROLLER READY", draw.Hex(0x9cff9c)
	} else if n > 1 {
		msg, c = strconv.Itoa(n)+" CONTROLLERS READY", draw.Hex(0x9cff9c)
	}
	u.Label(draw.Sport, msg, u.W/2, u.H-118, 18, 0.5, c)
	u.Label(draw.Pixel, "\u00a9 2026 ZEROC8", u.W-18, 16, 12, 1, draw.Hex(0xbfe9ff).Alpha(0.8))
	a.scroller()
}

const scrollText = "WELCOME TO TOPSPIN ...  GRAB AN XBOX CONTROLLER AND HIT THE COURT ...  ONE TO FOUR PLAYERS, " +
	"SINGLES OR DOUBLES ...  HOLD A BUTTON TO CHARGE, LET GO JUST AS THE BALL ARRIVES FOR A PERFECT SHOT ...  " +
	"FILL THE GOLD RING, THEN HOLD RB FOR A SUPER SHOT ...  PULL BACK WITH SLICE FOR A SNEAKY DROP SHOT ...  " +
	"NO DISKS WERE SWAPPED IN THE MAKING OF THIS GAME ...        "

func (a *App) scroller() {
	u := a.ui
	const size = 20.0
	total := size * float64(len(scrollText))
	for i, ch := range scrollText {
		x := mod(float64(i)*size-a.time*130, total) - size
		if ch == ' ' || x > u.W {
			continue
		}
		y := u.H - 48 + sin(x*0.012+a.time*3)*13
		hue := x*0.004 + a.time*0.6
		c := draw.Color{R: 0.59 + 0.41*sin(hue), G: 0.59 + 0.41*sin(hue+2.1), B: 0.59 + 0.41*sin(hue+4.2), A: 1}
		u.Text(draw.Pixel, string(ch), x+2.5, y+2.5, size, 0, draw.Hex(0x080418))
		u.Text(draw.Pixel, string(ch), x, y, size, 0, draw.Mix(c, draw.White, 0.35))
	}
}

func (a *App) drawSetup() {
	u, t := a.ui, &stage.Themes[a.court]
	a.heading([...]string{"SINGLE PLAYER", "MULTIPLAYER"}[a.mode])
	format, note := "SINGLES", "ONE AGAINST ONE"
	if a.doubles {
		format, note = "DOUBLES", "TWO AGAINST TWO - EMPTY PLACES GO TO THE COMPUTER"
	}
	a.row(0, 170, 640, "FORMAT", format)
	a.row(1, 226, 640, "COURT", t.Name)
	a.row(2, 282, 640, "LENGTH", lengths[a.length].name)
	a.row(3, 338, 640, "COMPUTER", levels[a.level].name)
	a.row(4, 424, 400, "CONTINUE", "")
	switch a.cursor {
	case 1:
		note = t.Blurb
	case 3:
		note = "HOW GOOD THE COMPUTER PLAYERS ARE"
	case 2, 4:
		note = ""
	}
	u.Label(draw.Sport, note, u.W/2, 500, 20, 0.5, draw.Hex(0xbfe9ff))
	a.footer([2]string{"A", "SELECT"}, [2]string{"B", "BACK"})
}

// lobbyScene lines the players up in front of the camera.
func (a *App) lobbyScene(aspect float64) *stage.Scene {
	surface := tennis.Surface(a.court)
	if a.mode == tour {
		surface = rounds[a.round].surface
	}
	s := &stage.Scene{Surface: surface, Base: V3{0.6, -0.05, 8.2}, Zoom: min(2.45, 2.45*aspect/1.78), FX: &a.fx,
		Time: a.time, HalfW: tennis.DoublesW, Excite: 0.3, CRT: a.opts.CRT, Fine: a.opts.Fine}
	if a.fx.RNG == nil {
		a.fx.RNG = NewRNG(1)
	}
	cam := stage.NewCam(stage.Iso, 1, 1)
	model := tennis.NewMatch(false, surface, lengths[0].format, 1).Players[1] // faces the camera
	for i, e := range a.lineup() {
		x := float64(i)*6 - 3
		if a.doubles {
			x = float64(i)*2.9 - 4.35 + float64(i/2)*0.8 - 0.4
		}
		p := model
		p.Pos = V3{s.Base.X, 0, s.Base.Z}.Add(cam.Right.Mul(x))
		s.People = append(s.People, stage.Person{Player: &p, Look: e.look, Shirt: e.shirt, Toss: -1, Playing: true,
			Time: a.time + float64(i)*0.8, Ball: p.Pos.Add(V3{3, 0, 4})})
		if e.number > 0 {
			s.Rings = append(s.Rings, stage.Ring{P: p.Pos.XZ(), Col: playerColors[e.number-1]})
		}
	}
	return s
}

func (a *App) drawLobby(s *stage.Scene, cam *stage.Cam) {
	u := a.ui
	switch {
	case a.screen == versus:
		a.heading(rounds[a.round].title)
	case a.mode == multi:
		a.heading("TAKE YOUR PLACES")
	default:
		a.heading("CHOOSE YOUR PLAYER")
	}
	if a.mode == tour {
		t := &stage.Themes[s.Surface]
		u.Label(draw.Sport, t.Name+"   -   "+t.Blurb, u.W/2, 116, 20, 0.5, draw.Hex(0xbfe9ff))
	}
	u.Headline("VS", u.W/2, u.H*0.46, 72, 0.5, 1, draw.Chrome, 1, a.shine())
	for i, e := range a.lineup() {
		x := cam.UI(s.People[i].Player.Pos, u).X
		const w = 206.0
		y := u.H * 0.735
		c, head := draw.Hex(0x6a74a8), "COMPUTER"
		if e.number > 0 {
			c, head = playerColors[e.number-1], e.name
		}
		u.Round(x-w/2-2.5, y-2.5, w+5, 99, 13, c)
		u.Round(x-w/2, y, w, 94, 11, draw.Hex(0x0e0a2c).Alpha(0.94))
		u.Text(draw.Sport, head, x, y+9, 25, 0.5, draw.Mix(c, draw.White, 0.35))
		u.Text(draw.Sport, e.look.Name, x, y+40, 18, 0.5, draw.White)
		switch {
		case e.device != noDevice:
			u.Text(draw.Sport, e.device.String(), x, y+65, 16, 0.5, draw.Hex(0x9aa6dc))
		case a.mode == multi && Fract(a.time*1.6) < 0.65:
			u.Text(draw.Sport, "PRESS A TO JOIN", x, y+65, 16, 0.5, draw.Hex(0xffd23e))
		}
	}
	look, side := [2]string{"|", "LOOK"}, [2]string{"-", "SIDE"}
	switch {
	case a.screen == versus:
		a.footer([2]string{"A", "PLAY"}, [2]string{"B", "BACK"})
	case a.mode == multi:
		a.footer([2]string{"A", "JOIN / START"}, side, look, [2]string{"B", "LEAVE"})
	case a.mode == single:
		a.footer([2]string{"A", "START"}, side, look, [2]string{"B", "BACK"})
	default:
		a.footer([2]string{"A", "CONTINUE"}, look, [2]string{"B", "BACK"})
	}
}

func (a *App) drawHelp() {
	u := a.ui
	a.heading("HOW TO PLAY")
	x := u.W/2 - 500
	u.Round(x, 124, 1000, 516, 16, draw.Hex(0x0e0a2c).Alpha(0.90))
	soft, gold, grey := draw.Hex(0xc4cdf4), draw.Hex(0xffd23e), draw.Hex(0x9aa6dc)
	u.Text(draw.Sport, "ON THE KEYBOARD", x+838, 136, 15, 0.5, grey)
	u.Text(draw.Sport, "WITH WASD", x+762, 157, 14, 0.5, grey)
	u.Text(draw.Sport, "WITH ARROWS", x+908, 157, 14, 0.5, grey)
	for i, r := range [...][5]string{
		{"A", "TOPSPIN", "Safe. Dips in and kicks up.", "J", "ENTER"},
		{"B", "POWER", "Flat and fast. Risky when fully charged.", "K", ". (DOT)"},
		{"X", "SLICE", "Slow and low. Pull back for a drop shot.", "H", ", (COMMA)"},
		{"Y", "LOB", "Over the head of a player at the net.", "U", "L"},
		{"RB", "SUPER", "Hold with any shot when the gold ring is full.", "SPACE", "RIGHT SHIFT"},
	} {
		y := 196 + float64(i)*42
		if r[0] == "RB" {
			u.Round(x+28, y-13, 36, 26, 8, draw.Hex(0x5a6078))
			u.Text(draw.Sport, "RB", x+46, y-9, 18, 0.5, draw.White)
		} else {
			u.Button(r[0], x+46, y, 15)
		}
		u.Text(draw.Sport, r[1], x+80, y-12, 24, 0, draw.White)
		u.Text(draw.Sport, r[2], x+216, y-10, 20, 0, soft)
		u.Text(draw.Sport, r[3], x+762, y-10, 20, 0.5, gold)
		u.Text(draw.Sport, r[4], x+908, y-10, 20, 0.5, gold)
	}
	u.GradH(x+30, 398, 940, 2, 0, draw.Hex(0xff9a28), draw.Hex(0xa01a6a))
	for i, t := range [...][2]string{
		{"AIM", "The stick aims as you swing: to the corners, or towards the net for depth."},
		{"CHARGE", "Hold the button before the ball arrives. Longer is harder, but you run slower."},
		{"TIMING", "Let go of a charged shot just as the ball reaches you for a PERFECT hit."},
		{"SERVE", "Press once to toss, again at the very top of the toss. Aim with the stick."},
		{"DIVE", "Press a shot when the ball is just out of reach and you will lunge for it."},
	} {
		y := 420 + float64(i)*42
		u.Text(draw.Sport, t[0], x+34, y, 21, 0, gold)
		u.Text(draw.Sport, t[1], x+150, y+0.5, 20, 0, draw.White)
	}
	a.footer([2]string{"B", "BACK"})
}

func (a *App) drawOptions() {
	a.heading("OPTIONS")
	for i, r := range a.optionRows() {
		y, w := 140+float64(i)*54, 700.0
		if r.change == nil {
			y, w = y+14, 300
		}
		a.row(i, y, w, r.label, r.value)
	}
	a.footer([2]string{"A", "CHANGE"}, [2]string{"B", "BACK"})
}

func (a *App) drawPaused() {
	a.heading("PAUSED")
	if a.lostPad {
		a.ui.Label(draw.Sport, "A CONTROLLER WAS DISCONNECTED", a.ui.W/2, 150, 24, 0.5, draw.Hex(0xffb060))
	}
	for i, s := range []string{"RESUME", "OPTIONS", "RESTART MATCH", "QUIT TO TITLE"} {
		a.row(i, 230+float64(i)*58, 420, s, "")
	}
}

func (a *App) drawResults() {
	u, g := a.ui, a.game
	m := g.m
	w := m.Score.Winner
	name := g.teamName(w)
	switch {
	case a.champion:
		a.heading("WORLD CHAMPION!")
	case strings.Contains(name, "&"):
		a.heading(name + " WIN!")
	default:
		a.heading(name + " WINS!")
	}
	x := u.W/2 - 340
	u.Round(x, 138, 680, 396, 16, draw.Hex(0x0e0a2c).Alpha(0.90))
	var sets []string
	for _, s := range m.Score.Sets {
		sets = append(sets, strconv.Itoa(s[0])+" - "+strconv.Itoa(s[1]))
	}
	u.Text(draw.Sport, strings.Join(sets, "    "), u.W/2, 154, 40, 0.5, draw.Hex(0xffd23e))
	var st [2]tennis.Stats
	for i := range m.Players {
		p := &m.Players[i]
		t := &st[p.Team]
		t.Aces += p.Stats.Aces
		t.Winners += p.Stats.Winners
		t.Perfects += p.Stats.Perfects
		t.Errors += p.Stats.Errors
		t.DoubleFaults += p.Stats.DoubleFaults
		t.TopServe = max(t.TopServe, p.Stats.TopServe)
	}
	rows := [...]struct {
		label string
		value func(*tennis.Stats) string
	}{
		{"ACES", func(s *tennis.Stats) string { return strconv.Itoa(s.Aces) }},
		{"WINNERS", func(s *tennis.Stats) string { return strconv.Itoa(s.Winners) }},
		{"PERFECT SHOTS", func(s *tennis.Stats) string { return strconv.Itoa(s.Perfects) }},
		{"ERRORS", func(s *tennis.Stats) string { return strconv.Itoa(s.Errors) }},
		{"DOUBLE FAULTS", func(s *tennis.Stats) string { return strconv.Itoa(s.DoubleFaults) }},
		{"FASTEST SERVE", func(s *tennis.Stats) string { return shownSpeed(s.TopServe) }},
	}
	for t := range 2 {
		cx := x + 130 + 420*float64(t)
		u.Text(draw.Sport, g.teamName(t), cx, 210, 20, 0.5, draw.Hex(0xbfe9ff))
		for i, r := range rows {
			u.Text(draw.Sport, r.value(&st[t]), cx, 248+float64(i)*39, 23, 0.5, draw.White)
		}
	}
	for i, r := range rows {
		y := 248 + float64(i)*39
		if i%2 == 0 {
			u.Round(x+20, y-5, 640, 34, 8, draw.White.Alpha(0.06))
		}
		u.Text(draw.Sport, r.label, u.W/2, y+1, 21, 0.5, draw.Hex(0x9aa6dc))
	}
	u.Text(draw.Sport, "LONGEST RALLY  "+strconv.Itoa(m.LongestRally), u.W/2, 492, 22, 0.5, draw.Hex(0xffd23e))
	if a.screenT < 0.8 {
		return
	}
	first := "REMATCH"
	if a.mode == tour {
		first = "TRY AGAIN"
		if w == 0 {
			first = "NEXT ROUND"
		}
		if a.champion {
			first = "TAKE A BOW"
		}
	}
	a.row(0, 556, 380, first, "")
	a.row(1, 612, 380, "QUIT TO TITLE", "")
}
