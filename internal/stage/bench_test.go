package stage

import (
	"testing"

	"zeroc8.topspin/internal/draw"
	. "zeroc8.topspin/internal/geom"
	"zeroc8.topspin/internal/tennis"
)

// BenchmarkFrame covers the work the processor does for every picture of a doubles match.
func BenchmarkFrame(b *testing.B) {
	cam := NewCam(Iso, 2560, 1440)
	t := &Themes[0]
	st := newStadium(&cam, t)
	net := netSolids(t)
	m := tennis.NewMatch(true, tennis.Hard, tennis.Format{Games: 3, Sets: 1}, 1)
	sh, shadow := draw.NewShapes(), draw.NewShapes()
	b.ReportMetric(float64(len(st.shapes.V)), "stadium-vertices")
	for b.Loop() {
		sh.Reset()
		shadow.Reset()
		sh.Append(st.shapes, 1, 1)
		for i := range net {
			cam.put(sh, &net[i], 0, net[i].col, net[i].glow)
		}
		for i := range m.Players {
			q := Person{Player: &m.Players[i], Look: &Cast[i], Shirt: draw.White, Toss: -1, Playing: true, Ball: V3{0, 1, 0}}
			ss := q.solids(&cam)
			cam.figure(sh, ss, 2)
			for j := range ss {
				shade(shadow, &ss[j], t.sun)
			}
		}
	}
}
