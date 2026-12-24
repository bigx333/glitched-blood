package usage

// Copied into a scratch copy of internal/ui/usage by effects.sh. It renders the
// ring icons and account summaries that app/parity/effects draws with the port.

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"glitched-nova/internal/protocol"
	"glitched-nova/internal/ui/theme"
)

func TestDumpUsage(t *testing.T) {
	dir := os.Getenv("NOVA_EFFECTS")
	if dir == "" {
		t.Skip("set NOVA_EFFECTS=<dir>")
	}
	time.Local = time.UTC
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	window := func(id string, kind protocol.RateLimitWindowKind, label string, mins int, used float64, hours int) protocol.RateLimitWindow {
		at := now.Add(time.Duration(hours) * time.Hour)
		return protocol.RateLimitWindow{ID: id, Kind: kind, Label: label, WindowDurationMins: mins, UsedPercent: &used, ResetsAt: &at}
	}
	seen := now.Add(-time.Minute)
	account := func(provider string, windows ...protocol.RateLimitWindow) protocol.ProviderRateLimits {
		return protocol.ProviderRateLimits{ProviderID: provider, HostID: "local", PlanLabel: "Max", UpdatedAt: &seen, Windows: windows}
	}
	refused := window("five_hour", protocol.RateLimitSession, "Session (5h)", 300, 100, 2)
	refused.Status = protocol.RateLimitStatusRejected
	fable := window("fable", protocol.RateLimitWeekly, "Weekly (Fable)", 10080, 97, 150)
	fable.Scope = "Fable"
	stale := account("codex", window("five_hour", protocol.RateLimitSession, "Session (5h)", 300, 37, 2))
	stale.Stale = true
	for i, rl := range []protocol.ProviderRateLimits{
		account("claude", window("five_hour", protocol.RateLimitSession, "Session (5h)", 300, 42, 2), window("seven_day", protocol.RateLimitWeekly, "Weekly", 10080, 85, 96), fable),
		account("claude", refused, window("seven_day", protocol.RateLimitWeekly, "Weekly", 10080, 1, 96)),
		stale,
	} {
		for _, dark := range []bool{true, false} {
			mode := "light"
			if dark {
				mode = "dark"
			}
			shoot := func(name string, w, h float32, build func(theme.Palette)) {
				tt := ui.NewTester(func() {
					p := theme.ApplyTheme(dark, s.Color{})
					ui.Current().Root().Style(s.Background(p.Canvas))
					build(p)
				}, w, h)
				tt.SetScale(2)
				f, err := os.Create(filepath.Join(dir, name+"-"+mode+".png"))
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				if err := png.Encode(f, tt.Image()); err != nil {
					t.Fatal(err)
				}
			}
			for _, size := range []float32{28, 96} {
				shoot(fmt.Sprintf("usage-rings-%d-%g", i, size), size+12, size+12, func(p theme.Palette) {
					ui.Box().Style(s.Position(s.Absolute), s.Left(6), s.Top(6), s.Width(size), s.Height(size)).Draw(func(pt *ui.Painter, r ui.Rect) {
						PaintProviderRingIcon(pt, r, rl.ProviderID, ProviderRings(rl, now), p, false)
					})
				})
			}
			shoot(fmt.Sprintf("usage-summary-%d", i), 280, 260, func(p theme.Palette) {
				ui.Column().Style(s.Width(280), s.Padding(12), s.Gap(10)).Children(func() { ProviderSummary("sum", nil, p, rl, now) })
			})
		}
	}
}
