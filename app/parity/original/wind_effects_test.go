package wind

// Copied into a scratch copy of internal/ui/wind by effects.sh. It plays the
// script of app/parity/effects against the original texture and renders the
// wind's field and the glyphs it lights, on MyGo's CPU renderer.

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

const viewSource = `package main

var Alpha float

func Fragment(dst vec4, pos vec2) vec4 {
	c := image0At(pos)
	return vec4(mix(c.rgb, vec3(c.a), Alpha), 1)
}
`

func writePNG(t *testing.T, name string, img image.Image) {
	f, err := os.Create(filepath.Join(os.Getenv("NOVA_EFFECTS"), name+".png"))
	if err != nil {
		t.Error(err)
		return
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Error(err)
	}
}

func TestDumpWind(t *testing.T) {
	if os.Getenv("NOVA_EFFECTS") == "" {
		t.Skip("set NOVA_EFFECTS=<dir>")
	}
	view := shader.MustCompile(viewSource)
	const w, h, scale = 480, 320, 2
	a := newAtlas(13, scale)
	aw, ah := a.bitmap.Size()
	writePNG(t, "wind-atlas", ui.RenderDraw(aw, ah, 1, func(p *ui.Painter, r ui.Rect) {
		view.Draw(p, r, shader.Options{Uniforms: map[string]any{"Alpha": float32(1)}, Images: [4]*ui.Bitmap{a.bitmap}})
	}))
	g, _ := gridOf(w*scale, h*scale, scale)
	r := ui.Rect{W: w, H: h}

	var wg sync.WaitGroup
	slots := make(chan struct{}, 6)
	shoot := func(name string, tex *texture, now time.Time, dark bool) {
		tex.uniforms(g, a, r, dark, now)
		wind, glyphs := tex.windValues, tex.glyphValues
		render := func(name string, w, h int, scale float32, paint func(p *ui.Painter, field *ui.Bitmap)) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				slots <- struct{}{}
				defer func() { <-slots }()
				writePNG(t, name, ui.RenderDraw(w, h, scale, func(p *ui.Painter, _ ui.Rect) {
					field := ui.NewCanvas(g.cols, 2*g.rows)
					field.Draw(p, func(cp *ui.Painter) {
						windShader.Draw(cp, ui.Rect{W: float32(g.cols), H: float32(2 * g.rows)}, shader.Options{Uniforms: wind})
					})
					paint(p, field.Bitmap())
				}))
			}()
		}
		if dark {
			for i, part := range []string{"field", "shown"} {
				render(name+"-"+part, g.cols, 2*g.rows, 1, func(p *ui.Painter, field *ui.Bitmap) {
					view.Draw(p, ui.Rect{W: float32(g.cols), H: float32(2 * g.rows)}, shader.Options{
						Uniforms: map[string]any{"Alpha": float32(i)}, Images: [4]*ui.Bitmap{field}})
				})
			}
		}
		mode, bg := "light", s.Hex("#ffffff")
		if dark {
			mode, bg = "dark", s.Hex("#111113")
		}
		render(name+"-"+mode, w, h, scale, func(p *ui.Painter, field *ui.Bitmap) {
			p.Fill(r, bg, 0)
			const k = 1.0 / scale
			dst := ui.Rect{X: float32(g.left) * k, Y: float32(g.top) * k, W: float32(g.cols*g.cellW) * k, H: float32(g.rows*g.cellH) * k}
			p.Clip(r, 0, func() {
				glyphShader.Draw(p, dst, shader.Options{Uniforms: glyphs, Images: [4]*ui.Bitmap{field, a.bitmap}})
			})
		})
	}

	for _, seed := range []uint32{42, 987654321} {
		tex := newTexture(seed, nil)
		start := time.Unix(1_000_000, 0)
		for i := 0; i <= 1500; i++ {
			now := start.Add(time.Duration(i) * 40 * time.Millisecond)
			tex.clock(now) // As draw does, from its first frame.
			if i >= 25 && i <= 50 {
				tex.move(60+float32(i-25)*14, 90+float32(i-25)*5, now)
			}
			switch i {
			case 37:
				tex.tap(200, 120, now)
			case 65:
				tex.tap(300, 200, now)
			case 75:
				tex.tap(240, 160, now)
			}
			if tex.shown.IsZero() {
				tex.shown = now
			}
			tex.step(now)
			switch i {
			case 5, 26, 38, 50, 68, 80, 125, 240, 1500:
				for _, dark := range []bool{true, false} {
					shoot(fmt.Sprintf("wind-%d-%04d", seed, i), tex, now, dark)
				}
			}
		}
		tex.still = true
		shoot(fmt.Sprintf("wind-%d-still", seed), tex, start.Add(60*time.Second), true)
	}
	wg.Wait()
}
