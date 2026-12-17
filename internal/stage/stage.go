package stage

import (
	_ "embed"
	"image"
	"math"
	"sort"

	"zeroc8.topspin/internal/draw"
	. "zeroc8.topspin/internal/geom"
	"zeroc8.topspin/internal/tennis"

	"github.com/hajimehoshi/ebiten/v2"
)

//go:embed court.kage
var courtSrc []byte

//go:embed bright.kage
var brightSrc []byte

//go:embed blur.kage
var blurSrc []byte

//go:embed final.kage
var finalSrc []byte

// Ring marks a human player. Meter runs from 0 to 1.
type Ring struct {
	P     V2
	Meter float64
	Col   draw.Color
}

// Scene is everything that changes from frame to frame.
type Scene struct {
	Surface    tennis.Surface
	Base       V3 // where the camera looks, relative to the middle of the court
	Pan        V3 // small movements of the camera around that
	Zoom       float64
	View       View
	People     []Person
	Ball       *tennis.Ball
	FX         *FX
	Time       float64
	HalfW      float64
	Rings      []Ring
	Marker     V2
	MarkerR    float64 // 0 hides the marker
	MarkerCol  draw.Color
	Box        V2
	ShowBox    bool
	Marks      []V3 // x, z and strength
	Excite     float64
	Flash, Dim float64
	CRT        bool
	Fine       bool // draw at double size and scale down
}

// Stage draws scenes. It keeps what can be reused between frames.
type Stage struct {
	court, bright, blur, final *ebiten.Shader
	shadowImg                  *ebiten.Image
	big, frame                 *ebiten.Image
	glow                       [2]*ebiten.Image
	shapes, shadows            *draw.Shapes
	// Built for one camera and theme.
	key     stageKey
	cam     Cam
	stadium *stadium
	props   []prop
	net     []solid
}

type stageKey struct {
	w, h    int
	view    View
	surface tennis.Surface
	zoom    float64
	base    V3
}

func New() *Stage {
	return &Stage{
		court: draw.MustShader(courtSrc), bright: draw.MustShader(brightSrc),
		blur: draw.MustShader(blurSrc), final: draw.MustShader(finalSrc),
		shadowImg: ebiten.NewImage(shadowW, shadowH),
		shapes:    draw.NewShapes(), shadows: draw.NewShapes(),
	}
}

func remake(img **ebiten.Image, w, h int) {
	if *img != nil {
		(*img).Deallocate()
	}
	*img = ebiten.NewImageWithOptions(image.Rect(0, 0, w, h), &ebiten.NewImageOptions{Unmanaged: true})
}

// Camera is the camera a scene will be drawn with on a screen of the given size.
func Camera(s *Scene, w, h float64) Cam {
	c := NewCam(s.View, w, h)
	if s.Zoom > 0 {
		c.Scale *= s.Zoom
	}
	c.Target = c.Target.Add(s.Base).Add(s.Pan)
	return c
}

func (st *Stage) prepare(s *Scene, w, h, k int) {
	key := stageKey{w * k, h * k, s.View, s.Surface, s.Zoom, s.Base}
	if st.frame == nil || st.frame.Bounds().Dx() != w || st.frame.Bounds().Dy() != h {
		remake(&st.frame, w, h)
		for i := range st.glow {
			remake(&st.glow[i], max(w/4, 1), max(h/4, 1))
		}
	}
	if st.key == key {
		return
	}
	if k == 1 {
		if st.big != nil {
			st.big.Deallocate()
		}
		st.big = nil
	} else if st.big == nil || st.key.w != key.w || st.key.h != key.h {
		remake(&st.big, w*k, h*k)
	}
	st.key = key
	flat := *s
	flat.Pan = V3{}
	st.cam = Camera(&flat, float64(w*k), float64(h*k))
	t := &Themes[s.Surface]
	st.stadium = newStadium(&st.cam, t)
	st.props = props(&st.cam, t)
	st.net = netSolids(t)
}

// Draw renders the scene to dst.
func (st *Stage) Draw(dst *ebiten.Image, s *Scene, ui *draw.UI) {
	w, h := dst.Bounds().Dx(), dst.Bounds().Dy()
	k := 1
	if s.Fine && h <= 1500 {
		k = 2
	}
	st.prepare(s, w, h, k)
	t := &Themes[s.Surface]
	cam := Camera(s, float64(w*k), float64(h*k))
	light := cam.light(t)

	// Who stands where, from far to near. The net goes between the two halves.
	type thing struct {
		z, depth float64
		ss       []solid
		outline  float64
	}
	var things []thing
	for i := range st.props {
		p := &st.props[i]
		things = append(things, thing{p.at.Z, cam.Depth(p.at), p.out, 0})
	}
	for i := range s.People {
		p := s.People[i].Player.Pos
		things = append(things, thing{p.Z, cam.Depth(p), s.People[i].solids(&cam), 1.4 * cam.Scale / 60})
	}
	if b := s.Ball; b != nil && b.Visible {
		c := draw.Hex(0xe4ff3a)
		if b.Super {
			c = draw.Hex(0xffa030)
		}
		things = append(things, thing{b.P.Z, cam.Depth(V3{b.P.X, 0, b.P.Z}),
			[]solid{ball(b.P, tennis.BallR*1.1, c)}, 1.2 * cam.Scale / 60})
	}
	sort.SliceStable(things, func(i, j int) bool { return things[i].depth > things[j].depth })

	// Shadows.
	st.shadows.Reset()
	for i := range things {
		for j := range things[i].ss {
			shade(st.shadows, &things[i].ss[j], t.sun)
		}
	}
	for i := range st.net {
		if st.net[i].col.A > 0.9 {
			shade(st.shadows, &st.net[i], t.sun)
		}
	}
	st.shadowImg.Clear()
	st.shadows.Draw(st.shadowImg, light, 3.5)

	world := st.frame
	if k > 1 {
		world = st.big
	}
	st.drawCourt(world, s, &cam, t)

	// Stadium, moved by however far the camera has wandered.
	sh := st.shapes
	sh.Reset()
	off := st.cam.Dir(st.cam.Target.Sub(cam.Target))
	sh.Append(st.stadium.shapes, float32(off.X), float32(off.Y))
	for _, f := range st.stadium.crowd {
		e := Clamp01(s.Excite*1.5 - Fract(f.phase*7.13)*0.5)
		if e <= 0 {
			continue
		}
		y := float32(math.Abs(math.Sin(s.Time*(6+2*Fract(f.phase*3.7))+f.phase*6.28)) * 0.30 * e * cam.Scale)
		for i := f.from; i < f.to; i++ {
			sh.V[i].DstY -= y
		}
	}
	sh.Draw(world, light, 1)
	st.drawSigns(world, &cam, ui, t)

	sh.Reset()
	netDone := false
	for pass := range 2 {
		for i := range things {
			if (things[i].z >= 0) == (pass == 1) {
				cam.figure(sh, things[i].ss, things[i].outline)
			}
		}
		if !netDone {
			for i := range st.net {
				n := &st.net[i]
				cam.put(sh, n, 0, n.col, n.glow)
			}
			netDone = true
		}
	}
	sh.Draw(world, light, 1)
	s.FX.draw(world, &cam)

	st.finish(dst, s, t, k)
}

func (st *Stage) drawCourt(dst *ebiten.Image, s *Scene, c *Cam, t *Theme) {
	o, dx, dy := c.ground()
	v2 := func(v V2) []float32 { return []float32{float32(v.X), float32(v.Y)} }
	rgb := func(h uint32) []float32 { return draw.Hex(h).Vec()[:3] }
	v3 := func(v V3) []float32 { return []float32{float32(v.X), float32(v.Y), float32(v.Z)} }
	rings, ringCol, marks := make([]float32, 16), make([]float32, 16), make([]float32, 32)
	for i, r := range s.Rings[:min(len(s.Rings), 4)] {
		copy(rings[i*4:], []float32{float32(r.P.X), float32(r.P.Y), float32(r.Meter)})
		copy(ringCol[i*4:], r.Col.Vec())
	}
	for i, m := range s.Marks[:min(len(s.Marks), 8)] {
		copy(marks[i*4:], []float32{float32(m.X), float32(m.Y), float32(m.Z)})
	}
	boxA := float32(0)
	if s.ShowBox {
		boxA = 1
	}
	w, h := float32(c.W), float32(c.H)
	vs := []ebiten.Vertex{{DstX: 0, DstY: 0}, {DstX: w, DstY: 0}, {DstX: w, DstY: h}, {DstX: 0, DstY: h}}
	op := &ebiten.DrawTrianglesShaderOptions{Blend: ebiten.BlendCopy, Uniforms: map[string]any{
		"Centre": []float32{w / 2, h / 2}, "Origin": v2(o), "DX": v2(dx), "DY": v2(dy),
		"Time": float32(math.Mod(s.Time, 1000)), "Px": float32(math.Max(1/c.Scale, 0.006)), "Kind": float32(s.Surface),
		"HalfW": float32(s.HalfW), "Excite": float32(s.Excite),
		"Inner": rgb(t.inner), "Outer": rgb(t.outer), "Ground": rgb(t.ground), "LineCol": rgb(t.line),
		"SunCol": v3(t.sunCol), "Sky": v3(t.sky), "Rings": rings, "RingCol": ringCol,
		"Marker": []float32{float32(s.Marker.X), float32(s.Marker.Y), float32(s.MarkerR), 0}, "MarkerCol": s.MarkerCol.Vec(),
		"Box":  []float32{float32(s.Box.X), float32(s.Box.Y), tennis.SinglesW / 2, tennis.ServiceZ / 2},
		"BoxA": boxA, "Marks": marks,
	}}
	op.Images[0] = st.shadowImg
	dst.DrawTrianglesShader(vs, []uint16{0, 1, 2, 0, 2, 3}, st.court, op)
}

// drawSigns letters the advertising boards, sheared into the plane of each wall.
func (st *Stage) drawSigns(dst *ebiten.Image, c *Cam, ui *draw.UI, t *Theme) {
	plain, gold := draw.Mix(draw.Hex(t.line), draw.White, 0.5), draw.Hex(0xffd23e)
	board := func(s string, at, right V3, col draw.Color) {
		if right.Dot(c.Right) < 0.1 {
			return // this wall is seen from behind
		}
		mask, px := ui.Mask(s, 40)
		k := 0.80 / px // metres per mask pixel
		r, d := c.Dir(right.Mul(k)), c.Dir(V3{0, -k, 0})
		o := c.Px(at)
		op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
		b := mask.Bounds()
		op.GeoM.Translate(-float64(b.Dx())/2, -float64(b.Dy())/2)
		m := ebiten.GeoM{}
		m.SetElement(0, 0, r.X)
		m.SetElement(1, 0, r.Y)
		m.SetElement(0, 1, d.X)
		m.SetElement(1, 1, d.Y)
		op.GeoM.Concat(m)
		op.GeoM.Translate(o.X, o.Y)
		op.ColorScale.Scale(float32(col.R), float32(col.G), float32(col.B), 1)
		dst.DrawImage(mask, op)
	}
	pick := func(i int) draw.Color {
		if i%2 == 0 {
			return plain
		}
		return gold
	}
	for i, s := range []string{"TOPSPIN", "COPPER COLA", "512K", "GURU ENERGY", "TOPSPIN"} {
		board(s, V3{-10.2 + float64(i)*5.1, 0.57, -wallZ + 0.02}, V3{1, 0, 0}, pick(i))
	}
	side := []string{"CHIP RAM CRISPS", "TOPSPIN", "BLITTER BALLS", "FAST RAM", "TOPSPIN", "COPPER COLA"}
	for i, s := range side {
		z := 16 - float64(i)*6.4
		board(s, V3{-wallX + 0.02, 0.57, z}, V3{0, 0, -1}, pick(i+1))
		board(s, V3{wallX - 0.02, 0.57, -z}, V3{0, 0, 1}, pick(i+1))
	}
}

// finish scales down, adds bloom and grades the picture onto the screen.
func (st *Stage) finish(dst *ebiten.Image, s *Scene, t *Theme, k int) {
	if k > 1 {
		op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear, Blend: ebiten.BlendCopy}
		op.GeoM.Scale(1/float64(k), 1/float64(k))
		st.frame.DrawImage(st.big, op)
	}
	fw, fh := st.frame.Bounds().Dx(), st.frame.Bounds().Dy()
	gw, gh := st.glow[0].Bounds().Dx(), st.glow[0].Bounds().Dy()
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear, Blend: ebiten.BlendCopy}
	op.GeoM.Scale(float64(gw)/float64(fw), float64(gh)/float64(fh))
	st.glow[0].DrawImage(st.frame, op)
	pass := func(sh *ebiten.Shader, from, to *ebiten.Image, u map[string]any) {
		op := &ebiten.DrawRectShaderOptions{Uniforms: u, Blend: ebiten.BlendCopy}
		op.Images[0] = from
		to.DrawRectShader(gw, gh, sh, op)
	}
	pass(st.bright, st.glow[0], st.glow[1], nil)
	cur := 1
	for _, d := range [4][]float32{{1, 0}, {0, 1}, {2, 0}, {0, 2}} {
		pass(st.blur, st.glow[cur], st.glow[1-cur], map[string]any{"Dir": d})
		cur = 1 - cur
	}
	op = &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear, Blend: ebiten.BlendLighter}
	op.GeoM.Scale(float64(fw)/float64(gw), float64(fh)/float64(gh))
	op.ColorScale.Scale(float32(t.bloom), float32(t.bloom), float32(t.bloom), 1)
	st.frame.DrawImage(st.glow[cur], op)

	crt := float32(0)
	if s.CRT {
		crt = 1
	}
	fo := &ebiten.DrawRectShaderOptions{Blend: ebiten.BlendCopy, Uniforms: map[string]any{
		"Grade": t.grade[:], "CRT": crt, "Lines": float32(math.Min(float64(fh)/3, 360)),
		"Flash": float32(s.Flash), "Dim": float32(s.Dim),
	}}
	fo.Images[0] = st.frame
	dst.DrawRectShader(fw, fh, st.final, fo)
}
