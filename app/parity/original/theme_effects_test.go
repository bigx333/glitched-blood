package theme

// Copied into a scratch copy of internal/ui/theme by effects.sh. It renders
// each effect as a GPU window shows it, on MyGo's CPU renderer, at the times
// app/parity/effects draws the port at.

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

func writePNG(t *testing.T, name string, img image.Image) {
	f, err := os.Create(filepath.Join(os.Getenv("NOVA_EFFECTS"), name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// TestDumpSounds writes each cue's samples as 32-bit floats.
func TestDumpSounds(t *testing.T) {
	dir := os.Getenv("NOVA_EFFECTS")
	if dir == "" {
		t.Skip("set NOVA_EFFECTS=<dir>")
	}
	for name, snd := range NewSoundPlayer().sounds {
		var b []byte
		samples := reflect.ValueOf(snd).Elem().FieldByName("samples")
		for i := range samples.Len() {
			b = binary.LittleEndian.AppendUint32(b, math.Float32bits(float32(samples.Index(i).Float())))
		}
		if err := os.WriteFile(filepath.Join(dir, "sound-"+name+".f32"), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDumpEffects(t *testing.T) {
	if os.Getenv("NOVA_EFFECTS") == "" {
		t.Skip("set NOVA_EFFECTS=<dir>")
	}
	for _, dark := range []bool{true, false} {
		mode := "light"
		if dark {
			mode = "dark"
		}
		// view renders build in a w by h window over the canvas color.
		view := func(name string, w, h float32, o ui.TesterOptions, build func(Palette)) {
			t.Run(name+"-"+mode, func(t *testing.T) {
				tt := ui.NewTesterWith(func() {
					ApplyTheme(dark, s.Color{})
					pal := Current()
					ui.Current().Root().Style(s.Background(pal.Canvas))
					build(pal)
				}, w, h, o)
				tt.SetScale(2)
				writePNG(t, name+"-"+mode, tt.Image())
			})
		}
		draw := func(name string, w, h float32, fn func(*ui.Painter, ui.Rect, Palette)) {
			view(name, w, h, ui.TesterOptions{}, func(pal Palette) {
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) { fn(p, r, pal) })
			})
		}

		for _, at := range []float32{0.5, 5, 100, 4000} {
			draw(fmt.Sprintf("aurora-%g", at), 360, 225, func(p *ui.Painter, r ui.Rect, pal Palette) {
				drawAuroraEffect(p, r, pal, at, false, 100, 80)
			})
		}
		draw("aurora-still", 360, 225, func(p *ui.Painter, r ui.Rect, pal Palette) {
			drawAuroraEffect(p, r, pal, 3, true, 100, 80)
		})
		draw("dots-pointer", 360, 225, func(p *ui.Painter, r ui.Rect, pal Palette) { drawDotsEffect(p, r, pal, 150, 90) })
		draw("dots-rest", 360, 225, func(p *ui.Painter, r ui.Rect, pal Palette) { drawDotsEffect(p, r, pal, -1, -1) })
		for _, at := range []float32{12, 40, 500} {
			draw(fmt.Sprintf("stars-%g", at), 900, 600, func(p *ui.Painter, r ui.Rect, pal Palette) { drawStarsEffect(p, r, pal, at) })
		}
		for _, at := range []float32{0.3, 0.8, 1.2} {
			draw(fmt.Sprintf("shimmer-%g", at), 200, 40, func(p *ui.Painter, r ui.Rect, pal Palette) {
				box := ui.Rect{X: 10, Y: 10, W: 180, H: 13 * 1.4}
				layout := p.ShapeText("Thinking about the parser", s.FontSize(13), 0)
				prog, uTime, uBase, uShine := loadShimmerShader()
				prog.Text(p, box.X, box.Y+(box.H-layout.Height)/2, "Thinking about the parser", 13, shader.Options{
					Values: prog.NewValues().Float(uTime, at).Color(uBase, pal.TextMuted).Color(uShine, pal.Text),
				})
			})
		}
		for _, ultra := range []bool{false, true} {
			kind := "fast"
			if ultra {
				kind = "ultra"
			}
			electric := func(name string, at float64, k float32, still bool) {
				draw("electric-"+kind+"-"+name, 160, 68, func(p *ui.Painter, _ ui.Rect, _ Palette) {
					seconds, k := at, k
					if ultra {
						seconds *= 1.7
						k *= 1.15
					}
					drawElectricity(p, loadElectricShader(), ui.Rect{X: 7, Y: 7, W: 146, H: 54}, 7, seconds, still, k, dark, ultra)
				})
			}
			for _, at := range []float64{0.1, 0.37, 1, 5.3, 20.1} {
				electric(fmt.Sprintf("%g", at), at, 1, false)
			}
			electric("struck", 0.2, 1+0.6*fxStrobe(0.2/0.45), false)
			electric("still", 0, 1, true)
		}
		for i, w := range []wave{
			{phase: 0},
			{phase: 3},
			{phase: 40.5, pressure: 1, pointer: ui.Point{X: 200, Y: 40}},
			{phase: 7, pressure: 0.4, pointer: ui.Point{X: 500, Y: 100}},
		} {
			draw(fmt.Sprintf("wave-%d", i), 600, 140, func(p *ui.Painter, r ui.Rect, _ Palette) {
				th := p.Theme()
				colors := spectrum(th.Dark, th.Accent)
				var pulse pulseFrame
				if i == 3 {
					var e editPulse
					at := time.Unix(1, 0)
					e.trigger(at)
					pulse = e.at(at.Add(250 * time.Millisecond))
				}
				w.sample(r, colors, pulse, th.Dark)
				w.bloom(p, r, colors, th.Dark)
				w.axis(p, r, colors)
				waveProgram().DrawInstances(p, w.dots, shader.Options{})
			})
		}
		// The composer's surface at rest, and lit by a run, its light held still.
		for _, running := range []bool{false, true} {
			name := "contour-rest"
			if running {
				name = "contour-running"
			}
			view(name, 440, 184, ui.TesterOptions{ReduceMotion: true}, func(pal Palette) {
				outline := NotchedContour(22, Notch{Width: 45, Height: 45, Radius: 23})
				ui.Box().Style(s.Position(s.Absolute), s.Left(20), s.Top(20), s.Width(400), s.Height(144)).Children(func() {
					ContourSurface(ContourSpec{Outline: outline, Fill: func() s.Color { return pal.Card }, Border: func() s.Color { return pal.Border }})
					ContourEdge(running, outline, SpectralEdge{Moving: func() bool { return false }, Focus: func() float32 { return 0 }}, pal.Accent, func() string { return "" })
				})
			})
		}
		view("effort", 160, 68, ui.TesterOptions{ReduceMotion: true}, func(pal Palette) {
			ui.Box().Style(s.Position(s.Absolute), s.Left(20), s.Top(20), s.Width(120), s.Height(28), s.Background(pal.Card), s.Radius(7)).Children(func() {
				EffortGlow(ui.Element{}, func() float32 { return 1 }, nil, true, 7)
			})
		})
	}
}
