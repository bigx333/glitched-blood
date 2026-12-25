//go:build !android && !ios

package main

// The original's version of the port's scenes of pages, Drive, side panes, Settings and visuals, from `page_scenes`,
// `drive_scenes`, `pane_scenes`, `settings_scenes` and `visual_scenes` in app/gallery. TestAreas writes them to
// NOVA_DUMP. NOVA_SETTINGS names app/ui/settings/testdata/gallery.json, the hub's answers for Settings.

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"glitched-nova/internal/protocol"
	"glitched-nova/internal/ui/shell"
	"glitched-nova/internal/ui/state"
	"glitched-nova/internal/ui/theme"
	"glitched-nova/internal/ui/visuals"
	"glitched-nova/internal/visual"
)

type areaScene struct {
	name    string
	answers map[string]string // what the hub answers, by method, beside the fixture's
	narrow  bool              // 1064 pt wide at the right of the picture, as beside the port's sidebar of 640
	tall    bool
	view    func(g *gallery, dark bool) func()
	setup   func(g *gallery)
}

// answering is the gallery's hub with more answers.
type answering struct {
	galleryBackend
	answers map[string]string
}

func (b answering) Call(ctx context.Context, m string, p any, result any) error {
	if a, ok := b.answers[m]; ok {
		if result == nil {
			return nil
		}
		return json.Unmarshal([]byte(a), result)
	}
	return b.galleryBackend.Call(ctx, m, p, result)
}

func at(g *gallery, x, y float32) {
	g.tt.ClickAt(ui.Point{X: x, Y: y})
	g.settle()
}

func over(g *gallery, x, y float32) {
	g.tt.MoveTo(ui.Point{X: x, Y: y})
	g.settle()
}

func push(g *gallery, m ui.Modifiers, ks ...ui.Key) {
	for _, k := range ks {
		g.tt.Key(m, k)
		g.settle()
	}
}

// drag presses at the first point and goes to the others, without letting go.
func drag(g *gallery, from ui.Point, to ...ui.Point) {
	g.tt.MoveTo(from)
	g.tt.PressButton(from, 0, 1)
	for _, p := range to {
		g.tt.MoveTo(p)
	}
}

func types(g *gallery, text string) {
	for _, c := range text {
		g.tt.Type(string(c))
		g.tt.Frame()
	}
	g.settle()
}

// press clicks what is named so, each once the page is still.
func press(g *gallery, names ...string) {
	for _, n := range names {
		g.settle()
		if err := g.tt.Click(n); err != nil {
			g.t.Fatalf("click %q: %v; texts %q", n, err, g.tt.Texts())
		}
		g.settle()
	}
}

func to(r state.Route, names ...string) func(*gallery) {
	return func(g *gallery) {
		g.st.Navigate(r)
		g.settle()
		press(g, names...)
		if len(names) > 0 {
			over(g, -1, -1)
		}
	}
}

func js(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

const (
	areaTable = "name,requests,p95 ms,region\napi,12000,41.5,eu-west\nworker,900,120,us-east\nweb,,18,eu-west\nbilling,45,9.5,\n"
	areaCode  = "package main\n\nimport \"fmt\"\n\n// main greets.\nfunc main() {\n\tfor i := range 3 {\n\t\tfmt.Println(\"hello\", i)\n\t}\n}\n"
	areaPatch = "@@ -10,6 +10,7 @@ func (q *Queue) Next() *Item {\n \tq.mu.Lock()\n \tdefer q.mu.Unlock()\n-\tif len(q.items) == 0 {\n+\tif q.len() == 0 {\n+\t\tq.idle = true\n \t\treturn nil\n \t}\n \tit := q.items[0]\n"
	areaWeb   = "http://127.0.0.1:39117/ramp.png"
)

func pageAreas() []areaScene {
	page := func(k state.RouteKind) state.Route { return state.Route{Kind: k} }
	issue := state.Route{Kind: state.RouteIssueDetail, ID: galleryIssueID}
	pull := state.Route{Kind: state.RoutePullDetail, ID: galleryPullID}
	diff := map[string]string{protocol.MethodPRDiff: js(protocol.PRDiffResult{Files: []protocol.PullDiffFile{
		{DiffFile: protocol.DiffFile{Path: "internal/review/queue.go", Additions: 2, Deletions: 1, Patch: areaPatch}},
		{DiffFile: protocol.DiffFile{Path: "internal/ui/pages/pulls.go", Additions: 40, Patch: "@@ -0,0 +1,1 @@\n+package pages\n"}, Viewed: true},
	}})}
	var asked protocol.PullRequest
	for _, pr := range galleryPulls() {
		if pr.ID == galleryPullID {
			asked = pr
			asked.Body = areaPullBody
		}
	}
	search := func(r state.Route, field string) func(*gallery) {
		return func(g *gallery) {
			to(r, field)(g)
			types(g, "zebra")
		}
	}
	return []areaScene{
		{name: "120-threads-selected", setup: to(page(state.RouteThreads), "Toggle selection")},
		{name: "121-threads-projects", setup: to(page(state.RouteThreads), "Projects")},
		{name: "122-threads-folders", setup: to(page(state.RouteThreads), "Folders")},
		{name: "123-threads-nomatch", setup: search(page(state.RouteThreads), "Search threads by title, code, branch...")},
		{name: "124-threads-narrow", narrow: true, setup: to(page(state.RouteThreads))},
		{name: "125-issues-selected", setup: to(page(state.RouteIssues), "Toggle selection")},
		{name: "126-issues-nomatch", setup: search(page(state.RouteIssues), "Search issues (code, title, assignee)...")},
		{name: "127-issues-new", setup: to(page(state.RouteIssues), "New Issue")},
		{name: "128-issue-editing", setup: to(issue, "Edit")},
		{name: "129-issue-scrolled", setup: func(g *gallery) {
			to(issue)(g)
			over(g, 1200, 600)
			g.tt.Wheel(ui.Point{X: 1200, Y: 600}, 0, 2000, true, 0)
		}},
		{name: "130-issues-board-panel", setup: to(issue, "Board")},
		{name: "131-issues-menu", setup: to(page(state.RouteIssues), "Priority")},
		{name: "132-issues-narrow", narrow: true, setup: to(page(state.RouteIssues))},
		{name: "133-issues-escaped", setup: func(g *gallery) {
			to(page(state.RouteIssues), "New Issue")(g)
			push(g, 0, ui.KeyEscape)
		}},
		{name: "134-pulls-all", setup: to(page(state.RoutePulls), "All")},
		{name: "135-pulls-narrow", narrow: true, setup: to(page(state.RoutePulls))},
		{name: "136-pulls-new", setup: to(page(state.RoutePulls), "New PR")},
		{name: "137-pull-guide", setup: to(pull, "Guide")},
		{name: "138-pull-diff", setup: to(pull, "Diff (9)")},
		{name: "139-pull-chat", setup: to(pull, "Chat with Nova")},
		{name: "140-pull-scrolled", setup: func(g *gallery) {
			to(pull)(g)
			over(g, 850, 600)
			g.tt.Wheel(ui.Point{X: 850, Y: 600}, 0, 2000, true, 0)
		}},
		{name: "141-automation-new", setup: to(page(state.RouteAutomations), "New Automation")},
		{name: "142-automation-model", setup: to(state.Route{Kind: state.RouteAutomationDetail, ID: galleryAutomationID}, "Model: OpenAI · GPT-5.3 Codex")},
		{name: "143-automations-hover", setup: func(g *gallery) { to(page(state.RouteAutomations))(g); over(g, 800, 226) }},
		{name: "144-pull-diff-split", answers: diff, setup: to(pull, "Diff (9)")},
		{name: "145-pull-diff-unified", answers: diff, setup: to(pull, "Diff (9)", "Unified")},
		{name: "146-issues-hover", setup: func(g *gallery) { to(page(state.RouteIssues))(g); over(g, 800, 340) }},
		{name: "147-issues-dragging", setup: func(g *gallery) {
			to(page(state.RouteIssues), "Board")(g)
			g.tt.PressButton(ui.Point{X: 560, Y: 215}, 0, 1)
			g.tt.MoveTo(ui.Point{X: 600, Y: 260})
			over(g, 1120, 420)
		}},
		{name: "148-issue-diagram", setup: func(g *gallery) {
			for i := range g.st.Issues {
				if g.st.Issues[i].ID == galleryIssueID {
					g.st.Issues[i].Description = "The way of a card:\n\n```mermaid\nflowchart LR\n  Todo --> Doing\n  Doing --> Done\n```\n\nThat is all."
				}
			}
			to(issue)(g)
			time.Sleep(2 * time.Second)
		}},
		{name: "149-pull-diagram", answers: map[string]string{protocol.MethodPRGet: js(asked)}, setup: func(g *gallery) {
			to(pull)(g)
			time.Sleep(2 * time.Second)
		}},
	}
}

const areaPullBody = "How a review goes:\n\n```mermaid\nsequenceDiagram\n  participant A as Author\n  participant N as Nova\n  A->>N: Ask for a review\n  N-->>A: Two comments\n  A->>N: Fixed\n```\n\nThat is all."

func driveAreas() []areaScene {
	file := state.Route{Kind: state.RouteDrive, ID: galleryVolumeID, SubPath: "notes/roadmap.md"}
	part := func(p string) state.Route { return state.Route{Kind: state.RouteDrive, Section: p} }
	click := func(r state.Route, names ...string) func(*gallery) {
		return func(g *gallery) {
			to(r)(g)
			press(g, names...)
		}
	}
	return []areaScene{
		{name: "230-drive-new-file", setup: click(file, "New File")},
		{name: "231-drive-new-volume", setup: click(file, "New Volume")},
		{name: "232-drive-preview", setup: click(file, "Preview")},
		{name: "233-drive-tree-focus", setup: func(g *gallery) { click(file, "research")(g); push(g, 0, ui.KeyRight) }},
		{name: "234-drive-directory", setup: func(g *gallery) {
			for i := range 11 {
				it := protocol.SkillRegistryItem{ID: fmt.Sprintf("reg-%d", i), Source: "vercel-labs/agent-skills", SkillID: fmt.Sprintf("skill-%d", i),
					Name: fmt.Sprintf("React Best Practices %d", i), Installs: i * 1700,
					Description: "Modern React patterns and a performance checklist that goes on for longer than the two lines there are for it on a card."}
				if i == 3 {
					it.Name = "A skill whose name is far too long for the card it is on"
				}
				if i%3 == 0 {
					it.Description = "Modern React patterns."
				}
				if i == 1 {
					it.Installed, it.InstalledScope = true, "global"
				}
				g.st.SkillRegistryResults = append(g.st.SkillRegistryResults, it)
			}
			click(part("skills"), "skills.sh Directory")(g)
		}},
		{name: "235-drive-files-narrow", narrow: true, setup: to(file)},
		{name: "240-drive-mcp-narrow", narrow: true, setup: to(part("mcp"))},
		{name: "241-drive-memory-narrow", narrow: true, setup: to(part("memory"))},
		{name: "242-drive-skills-narrow", narrow: true, setup: to(part("skills"))},
	}
}

func paneAreas() []areaScene {
	text := func(content string) map[string]string {
		m := map[string]string{protocol.MethodProjectSetupGet: js(protocol.ProjectSetup{ProjectID: "p1", Version: 2, InstallScript: "go mod download", RunScript: "go run ./cmd/nova",
			LastStatus: "succeeded", LastLog: "==> Running go mod download\nok", Hooks: []protocol.ProjectSetupHook{{Name: "Vet", Command: "go tool mygo vet ./..."}}})}
		if content != "" {
			m[protocol.MethodFSRead] = js(protocol.FileContent{Kind: "text", Content: content, TotalLines: strings.Count(content, "\n") + 1})
		}
		return m
	}
	pane := func(tab state.PaneTab, then func(*gallery)) func(*gallery) {
		tab.Closable = true
		return func(g *gallery) {
			g.st.OpenOrFocusThread(galleryStreamThread)
			g.settle()
			g.st.OpenPaneTab(galleryStreamThread, "", tab)
			g.settle()
			if then != nil {
				then(g)
			}
		}
	}
	code := state.PaneTab{Kind: state.PaneFile, Title: "main.go", Path: "cmd/hello/main.go"}
	diffs := func(then func(*gallery)) func(*gallery) {
		return func(g *gallery) {
			openThreadWithPane(galleryStreamThread, state.PaneDiffs, "Diffs")(g)
			g.settle()
			then(g)
		}
	}
	return []areaScene{
		{name: "140-pane-file-go", answers: text(areaCode), setup: pane(code, nil)},
		{name: "141-pane-file-markdown", answers: text(""), setup: pane(state.PaneTab{Kind: state.PaneFile, Title: "roadmap.md", Path: "notes/roadmap.md"}, func(g *gallery) { press(g, "Preview") })},
		{name: "142-pane-file-table", answers: text(areaTable), setup: pane(state.PaneTab{Kind: state.PaneFile, Title: "load.csv", Path: "load.csv"}, func(g *gallery) { press(g, "requests") })},
		{name: "143-pane-setup", answers: text(""), setup: pane(state.PaneTab{Kind: state.PaneSetup, Title: "Setup"}, nil)},
		{name: "144-pane-task", answers: text(""), setup: pane(state.PaneTab{Kind: state.PaneTask, Title: "Task", ResourceID: galleryChatThread}, nil)},
		{name: "145-pane-pull", answers: text(""), setup: pane(state.PaneTab{Kind: state.PanePR, Title: "PR", ResourceID: galleryPullID}, nil)},
		{name: "146-pane-issue", answers: text(""), setup: pane(state.PaneTab{Kind: state.PaneIssue, Title: "Issue", ResourceID: galleryIssueID}, nil)},
		{name: "147-pane-captain-issues", answers: text(""), setup: func(g *gallery) {
			for i := range g.st.Issues {
				g.st.Issues[i].CaptainID = "captain"
			}
			pane(state.PaneTab{Kind: state.PaneCaptainIssues, Title: "Captain issues", ResourceID: "captain"}, nil)(g)
		}},
		{name: "148-pane-preview", answers: text(""), setup: pane(state.PaneTab{Kind: state.PanePreview, Title: "Preview"}, nil)},
		{name: "149-pane-file-carets", answers: text(areaCode), setup: pane(code, func(g *gallery) { at(g, 1035, 250); push(g, ui.Super, ui.KeyD, ui.KeyD) })},
		{name: "150-pane-file-find", answers: text(areaCode), setup: pane(code, func(g *gallery) {
			at(g, 1300, 420)
			push(g, ui.Super, ui.KeyF)
			types(g, "m.in")
			press(g, "Use regular expression")
		})},
		{name: "151-pane-file-fold", answers: text(areaCode), setup: pane(code, func(g *gallery) { over(g, 950, 250); at(g, 950, 250); over(g, 950, 231) })},
		{name: "152-pane-file-replace", answers: text(areaCode), setup: pane(code, func(g *gallery) {
			at(g, 1300, 420)
			push(g, ui.Super, ui.KeyA)
			push(g, ui.Super|ui.Alt, ui.KeyF)
			types(g, "main")
			press(g, "Find in selection")
		})},
		{name: "153-pane-diff-find", setup: diffs(func(g *gallery) {
			at(g, 1300, 420)
			push(g, ui.Super, ui.KeyF)
			types(g, "pr")
			over(g, 1300, 420)
		})},
		{name: "154-pane-file-web", answers: text(""), setup: pane(state.PaneTab{Kind: state.PaneFile, Title: "ramp.png", Path: areaWeb}, func(g *gallery) { time.Sleep(300 * time.Millisecond) })},
		{name: "156-pane-diff-caret", setup: diffs(func(g *gallery) {
			at(g, 1380, 300)
			push(g, 0, ui.KeyRight, ui.KeyDown, ui.KeyDown)
			push(g, ui.Shift|ui.Alt, ui.KeyRight)
			push(g, ui.Shift, ui.KeyDown)
		})},
		{name: "157-pane-diff-carets", setup: diffs(func(g *gallery) {
			at(g, 1380, 300)
			push(g, ui.Shift|ui.Super, ui.KeyRight)
			at(g, 1225, 196)
			push(g, ui.Super, ui.KeyD, ui.KeyD)
		})},
		{name: "243-pane-diff-comment", setup: diffs(func(g *gallery) {
			at(g, 1314, 272)
			g.settle()
			types(g, "Why not the other way round?")
		})},
	}
}

// settingsAnswers reads the hub's answers: {{t:<seconds>}} is a time that far from the scene's, {{ms:<seconds>}} its number.
func settingsAnswers(t *testing.T) map[string]string {
	raw, err := os.ReadFile(os.Getenv("NOVA_SETTINGS"))
	if err != nil {
		t.Skip("set NOVA_SETTINGS=<gallery.json>")
	}
	text := regexp.MustCompile(`\{\{(t|ms):(-?\d+)\}\}`).ReplaceAllStringFunc(string(raw), func(m string) string {
		p := strings.Split(strings.Trim(m, "{}"), ":")
		n, _ := strconv.ParseInt(p[1], 10, 64)
		at := time.Unix(1_000_000+n, 0).UTC()
		if p[0] == "ms" {
			return strconv.FormatInt(at.UnixMilli(), 10)
		}
		return at.Format(time.RFC3339)
	})
	all := map[string]json.RawMessage{}
	if err := json.Unmarshal([]byte(text), &all); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for k, v := range all {
		out[k] = string(v)
	}
	return out
}

// savedHubs is what Settings needs to offer another hub: it only lists them.
type savedHubs []state.HubProfileView

func (h savedHubs) ListHubs(context.Context) ([]state.HubProfileView, string, error) {
	return h, h[0].ID, nil
}
func (savedHubs) SwitchHub(context.Context, string) error { return nil }
func (savedHubs) AddAndConnectHub(context.Context, state.HubConnectParams) (state.HubProfileView, error) {
	return state.HubProfileView{}, nil
}
func (savedHubs) TestHub(context.Context, state.HubConnectParams) (state.HubProfileView, error) {
	return state.HubProfileView{}, nil
}
func (savedHubs) RemoveHub(context.Context, string) error { return nil }
func (savedHubs) JoinCurrentHubAsPeer(context.Context, string) (protocol.Host, error) {
	return protocol.Host{}, nil
}

func settingsAreas(answers map[string]string) []areaScene {
	then := func(name, section string, more func(*gallery), labels ...string) areaScene {
		return areaScene{name: name, tall: true, answers: answers, setup: func(g *gallery) {
			g.st.Navigate(state.Route{Kind: state.RouteSettings, Section: section})
			g.settle()
			g.st.DaemonInfo = &protocol.DaemonInfo{Version: "0.9.2"}
			g.st.Preferences.CompletionSound = "chime"
			g.st.SavedHubs = savedHubs{state.DefaultLocalHubProfile(), {ID: "hub-vps", Name: "vps", Kind: "remote", Address: "https://vps.tail.ts.net:28480", Platform: "linux", Arch: "amd64", Version: "0.9.2"}}
			g.st.Hubs = savedHubs(g.st.SavedHubs)
			g.st.Touch(state.DomainData, state.DomainConnection)
			press(g, labels...)
			if more != nil {
				more(g)
			}
		}}
	}
	sx := func(name, section string, labels ...string) areaScene { return then(name, section, nil, labels...) }
	return []areaScene{
		sx("201-sx-general", "general"),
		sx("202-sx-custom-theme", "appearance", "Custom", "Image"),
		sx("203-sx-profile", "profile"),
		sx("204-sx-notifications", "notifications"),
		sx("205-sx-shortcuts", "shortcuts"),
		sx("206-sx-accounts", "accounts"),
		sx("207-sx-accounts-panels", "accounts", "Add API key", "Sign in to Codex", "Show advanced pool settings", "Remove Side"),
		sx("208-sx-accounts-signin", "accounts", "Sign in to Claude"),
		sx("209-sx-projects", "projects"),
		sx("210-sx-project", "projects", "glitched-nova"),
		sx("211-sx-devices", "devices"),
		sx("212-sx-devices-add", "devices", "Discover Tailscale", "Add machine", "Pair vps-1", "New sandbox", "Configure Docker / OrbStack", "Show stopped (1)"),
		sx("213-sx-devices-ssh", "devices", "Add machine", "SSH"),
		sx("214-sx-boat-email", "devices", "Sign in to boat.dev again"),
		sx("215-sx-import", "import"),
		sx("216-sx-instructions", "instructions"),
		sx("217-sx-threads", "threads"),
		sx("218-sx-git", "git"),
		sx("219-sx-issue-states", "issue-states"),
		sx("220-sx-moved", "mcp"),
		{name: "221-sx-search", tall: true, setup: func(g *gallery) {
			g.st.Sidebar.SettingsSearch = "sidebar"
			g.st.DaemonInfo = &protocol.DaemonInfo{Version: "0.9.2"}
			g.st.Navigate(state.Route{Kind: state.RouteSettings, Section: "general"})
		}},
		then("222-sx-boat-code", "devices", func(g *gallery) { types(g, "nova@boat.test"); press(g, "Get code") }, "Sign in to boat.dev again"),
		sx("223-sx-boat-advanced", "devices", "Sign in to boat.dev again", "Advanced"),
		sx("224-sx-prompt-edit", "instructions", "Edit"),
		sx("225-sx-color-picker", "appearance", "Custom", "Accent color"),
		then("226-sx-color-alpha", "appearance", func(g *gallery) { push(g, ui.Super, ui.KeyA); types(g, "#f9731680") }, "Custom", "Background color", "Orange", "Hex"),
	}
}

// everyNode is EVERY_NODE of app/gallery/visual_scenes.blood, which NOVA_WIDGET names a copy of.
func everyNode() string { b, _ := os.ReadFile(os.Getenv("NOVA_WIDGET")); return string(b) }

func visualAreas() []areaScene {
	easel := func(raw func() string) func(*gallery, bool) func() {
		return func(g *gallery, dark bool) func() {
			spec, err := visual.ValidateWidgetRaw([]byte(raw()))
			if err != nil {
				g.t.Fatal(err)
			}
			return func() {
				ui.Current().SetMenuPresentation(ui.PopoverMenus)
				theme.ApplyTheme(dark, s.Color{})
				ws := visuals.NewWidgetState("w", 1, spec.State, "", nil)
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(40), s.Align(s.Start), s.Background(func() s.Color { return theme.Current().Panel })).Children(func() {
					ui.Column().Style(s.Width(880)).Children(func() { visuals.RenderWidget("w", spec, ws, theme.Current(), "", visuals.HostActions{}) })
				})
			}
		}
	}
	prints := func(open bool) func(*gallery, bool) func() {
		return func(g *gallery, dark bool) func() {
			cache := visuals.NewImageCache(nil, func(f func()) { f() }, 8)
			items := []visuals.ImageItem{{ID: "a", Version: 1, Title: "Architecture Diagram", Description: "Overview", Width: 400, Height: 240}, {ID: "b", Version: 1, Title: "Latency Heatmap", Width: 300, Height: 300}, {ID: "c", Version: 1, Title: "Flamegraph", Width: 240, Height: 320}}
			for i, c := range []color.NRGBA{{139, 124, 246, 255}, {20, 184, 166, 255}, {245, 158, 11, 255}} {
				img := image.NewNRGBA(image.Rect(0, 0, items[i].Width, items[i].Height))
				for p := 0; p < len(img.Pix); p += 4 {
					img.Pix[p], img.Pix[p+1], img.Pix[p+2], img.Pix[p+3] = c.R, c.G, c.B, c.A
				}
				cache.Put(items[i].ID, 1, ui.NewBitmap(img))
			}
			return func() {
				theme.ApplyTheme(dark, s.Color{})
				box := visuals.NewLightboxState()
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(40), s.Align(s.Start), s.Background(func() s.Color { return theme.Current().Panel })).Children(func() {
					ui.Column().Style(s.Width(880), s.Gap(24)).Children(func() {
						visuals.RenderImageGroup("one", items[:1], cache, theme.Current(), func(int) {})
						visuals.RenderImageGroup("tray", items, cache, theme.Current(), func(int) {})
					})
				})
				visuals.RenderLightbox(box, cache, nil, nil)
				if open {
					box.OpenImages(items, 1)
				}
			}
		}
	}
	return []areaScene{
		{name: "120-visual-example", view: easel(visual.DefaultWidgetExampleJSON)},
		{name: "121-visual-all", view: easel(everyNode)},
		{name: "122-visual-images", view: prints(false)},
		{name: "123-visual-lightbox", view: prints(true)},
		{name: "194-pane-tab-drag", setup: func(g *gallery) {
			g.st.OpenOrFocusThread(galleryStreamThread)
			g.settle()
			drag(g, ui.Point{X: 1156, Y: 63}, ui.Point{X: 1136, Y: 63}, ui.Point{X: 965, Y: 63})
		}},
		{name: "195-side-drag", setup: func(g *gallery) {
			to(state.Route{Kind: state.RouteThreads})(g)
			drag(g, ui.Point{X: 100, Y: 672}, ui.Point{X: 100, Y: 690}, ui.Point{X: 100, Y: 716})
		}},
		{name: "124-visual-chat-failed", setup: func(g *gallery) {
			g.st.ThreadErrors[galleryStreamThread] = "provider binary not available: claude not found in PATH"
			for i := range g.st.Threads {
				if g.st.Threads[i].ID == galleryStreamThread {
					g.st.Threads[i].Status = protocol.ThreadStatusError
				}
			}
			g.st.OpenOrFocusThread(galleryStreamThread)
		}},
	}
}

// serveRamp answers areaWeb, a picture on a server of the test's own.
func serveRamp(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:39117")
	if err != nil {
		return // another process of this run has it
	}
	t.Cleanup(func() { l.Close() })
	img := image.NewNRGBA(image.Rect(0, 0, 600, 200))
	for y := range 200 {
		for x := range 600 {
			img.Set(x, y, color.NRGBA{uint8(255 - x*255/600), uint8(y * 255 / 200), 40, 255})
		}
	}
	go http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_ = png.Encode(w, img)
	}))
}

func TestAreas(t *testing.T) {
	out := os.Getenv("NOVA_DUMP")
	if out == "" {
		t.Skip()
	}
	time.Local = time.UTC
	serveRamp(t)
	all := append(append(append(pageAreas(), driveAreas()...), paneAreas()...), visualAreas()...)
	all = append(all, settingsAreas(settingsAnswers(t))...)
	for _, sc := range all {
		for _, mode := range []string{"dark", "light"} {
			t.Run(sc.name+"-"+mode, func(t *testing.T) {
				dark := mode == "dark"
				g := newGallery(t, galleryScene{}, dark)
				defer g.panes.Close()
				if sc.answers != nil {
					g.st = state.NewAppState(answering{answers: sc.answers})
					g.st.Sound.SetMuted(true)
					g.st.DarkMode, g.st.ThemeMode = dark, mode
					seedGalleryState(g.st)
				}
				if sc.view != nil || sc.answers != nil || sc.narrow || sc.tall {
					routes := buildRouteRenderer(g.panes, g.pg)
					app := func() {
						ui.Current().SetMenuPresentation(ui.PopoverMenus)
						shell.RootView(g.st, routes)
					}
					view := app
					if sc.narrow {
						view = func() {
							ui.Current().SetMenuPresentation(ui.PopoverMenus)
							ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
								ui.Box().Style(s.Width(376), s.NoShrink(true))
								ui.Column().Style(s.Width(1064), s.Height(s.Fill), s.NoShrink(true)).Children(func() { shell.RootView(g.st, routes) })
							})
						}
					}
					if sc.view != nil {
						view = sc.view(g, dark)
					}
					h := float32(900)
					if sc.tall {
						h = 1800
					}
					g.tt = ui.NewTester(view, 1440, h)
					g.tt.SetScale(2)
					g.tt.SetDark(dark)
					g.settle()
				}
				if sc.setup != nil {
					sc.setup(g)
				}
				g.settle()
				g.write(filepath.Join(out, sc.name+"-"+mode+".png"))
			})
		}
	}
}
