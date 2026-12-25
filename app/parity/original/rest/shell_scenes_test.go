//go:build !android && !ios

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"glitched-nova/internal/protocol"
	"glitched-nova/internal/ui/state"
)

func shellScenes() []galleryScene {
	home := func(f func(g *gallery)) func(*gallery) {
		return func(g *gallery) {
			g.st.Navigate(state.Route{Kind: state.RouteThreads})
			g.settle()
			f(g)
			g.st.Touch(state.DomainSidebar, state.DomainThreads, state.DomainData, state.DomainModal, state.DomainToasts, state.DomainConnection)
		}
	}
	activity := func(g *gallery) {
		g.st.Sidebar.Mode = state.SidebarModeActivity
		wake := g.tt.Now().Add(3 * time.Hour)
		n := 0
		for i := range g.st.Threads {
			if g.st.Threads[i].Kind == protocol.ThreadKindCaptain {
				continue
			}
			switch n++; n {
			case 5:
				g.st.Threads[i].Disposition = protocol.DispositionSnoozed
				g.st.Threads[i].SnoozedUntil = &wake
			case 6:
				g.st.Threads[i].Disposition = protocol.DispositionSettled
				g.st.Threads[i].Settled = true
			}
		}
	}
	click := func(g *gallery, l string) {
		g.settle()
		if err := g.tt.Click(l); err != nil {
			g.t.Fatal(err)
		}
	}
	right := func(g *gallery, l string) {
		g.settle()
		if err := g.tt.RightClick(l); err != nil {
			g.t.Fatal(err)
		}
	}
	updates := []protocol.CLIUpdateStatus{
		{HostID: "local", Provider: "claude", Installed: "2.0.1", Latest: "2.1.0", Available: true},
		{HostID: "local", Provider: "codex", Installed: "0.40.0", Latest: "0.42.0", Available: true},
		{HostID: "local", Provider: "grok", Installed: "1.0.0", Latest: "1.1.0", Available: true, Manual: "npm install -g grok-cli"},
	}
	tabs := func(n int, pinned ...int) func(*gallery) {
		return func(g *gallery) {
			g.st.Navigate(state.Route{Kind: state.RouteThreads})
			for _, k := range []state.RouteKind{state.RouteIssues, state.RoutePulls, state.RouteAutomations, state.RouteDrive} {
				if len(g.st.Tabs) < n {
					g.st.NewTab(state.Route{Kind: k})
				}
			}
			for i := 0; len(g.st.Tabs) < n; i++ {
				g.st.NewTab(state.Route{Kind: state.RouteThread, ID: g.st.Threads[i].ID})
			}
			ids := []string{}
			for _, i := range pinned {
				ids = append(ids, g.st.Tabs[i].ID)
			}
			for _, id := range ids {
				g.st.TogglePinTab(id)
			}
			for _, t := range g.st.Tabs {
				if t.Route.Kind == state.RouteThreads {
					g.st.SelectTab(t.ID)
				}
			}
			g.st.Touch(state.DomainNav)
			g.settle()
		}
	}
	tabAt := func(g *gallery, l string) ui.Point {
		for _, a := range g.tt.AccessAll() {
			if a.Name == l && a.Bounds.Y < 40 && a.Bounds.X > 260 {
				return a.Bounds.Center()
			}
		}
		g.t.Fatal("no tab " + l)
		return ui.Point{}
	}
	return []galleryScene{
		{name: "side-activity", setup: home(activity)},
		{name: "side-activity-open", setup: home(func(g *gallery) {
			activity(g)
			g.st.Sidebar.CollapsedGroups = map[string]bool{"activity-snoozed": false, "activity-settled": false}
		})},
		{name: "side-activity-empty", empty: true, setup: home(func(g *gallery) { g.st.Sidebar.Mode = state.SidebarModeActivity })},
		{name: "side-captains", setup: home(func(g *gallery) {
			g.st.Sidebar.Mode = state.SidebarSplit
			g.st.Sidebar.ActiveSplitTab = state.SplitTabCaptains
		})},
		{name: "side-projects", setup: home(func(g *gallery) { g.st.Sidebar.ThreadGrouping = state.GroupProjects })},
		{name: "side-folders", setup: home(func(g *gallery) { g.st.Sidebar.ThreadGrouping = state.GroupFolders })},
		{name: "side-bottom-pages", setup: home(func(g *gallery) { g.st.Sidebar.NavPosition = state.NavBottom })},
		{name: "side-closed", setup: home(func(g *gallery) { g.st.ToggleSidebar() })},
		{name: "side-nomatch", setup: home(func(g *gallery) { g.st.Sidebar.ThreadFilter = "zebra" })},
		{name: "menu-view", setup: home(func(g *gallery) { click(g, "Sidebar display options") })},
		{name: "menu-thread", setup: func(g *gallery) { g.st.Navigate(state.Route{Kind: state.RouteThreads}); right(g, "Relay reconnect backoff") }},
		{name: "menu-captain", setup: func(g *gallery) { g.st.Navigate(state.Route{Kind: state.RouteThreads}); right(g, "Release Captain") }},
		{name: "menu-needs-you", setup: home(func(g *gallery) { click(g, "2 Needs you") })},
		{name: "rename-captain", setup: home(func(g *gallery) { g.st.BeginThreadRename(g.st.Captains[0].ID, state.RenameSurfaceSidebar) })},
		{name: "toasts", setup: home(func(g *gallery) {
			g.st.PushToast(state.ToastInfo, "All caught up — no threads need you", "")
			g.st.PushToast(state.ToastSuccess, "Thread moved", "Moved to Build box, with a longer line of text that has to wrap onto the next one")
			g.st.PushToast(state.ToastError, "Clone failed", "exit status 128")
			g.st.PushToastAction(state.ToastWarning, "Project removed", "glitched-nova", "Undo", func() {})
		})},
		{name: "question", setup: home(func(g *gallery) {
			g.st.Modal = &state.ModalState{Title: "Remove project \"glitched-nova\"?", Body: "The project will be removed from Glitched Nova. Files on disk and git worktrees are not touched. Its 4 thread(s) stay available under Scratch.", ConfirmLabel: "Remove", Danger: true}
		})},
		{name: "banner", setup: home(func(g *gallery) { g.st.Connection = state.ConnDisconnected; g.st.ConnectionError = "connection refused" })},
		{name: "updates", setup: home(func(g *gallery) {
			g.st.ApplyCLIUpdates(updates, false)
			g.settle()
			click(g, "CLI updates available")
		})},
		{name: "project-github", setup: home(func(g *gallery) { g.st.OpenAddProjectModal("", "github", nil) })},
		{name: "project-url", setup: home(func(g *gallery) { g.st.OpenAddProjectModal("", "url", nil) })},
		{name: "palette-nomatch", setup: home(func(g *gallery) { g.st.ToggleCommandPalette(state.CmdModeSearch); g.st.CommandPalette.Query = "kind:issue zebra"; g.st.Touch(state.DomainPalette) })},
		{name: "palette-actions", setup: home(func(g *gallery) { g.st.ToggleCommandPalette(state.CmdModeActions) })},
		{name: "pane-menu", setup: func(g *gallery) { g.st.OpenOrFocusThread(galleryStreamThread); click(g, "Open pane tab") }},
		{name: "pane-tab-menu", setup: func(g *gallery) { g.st.OpenOrFocusThread(galleryStreamThread); right(g, "Diffs") }},
		{name: "tabs-many", setup: tabs(12)},
		{name: "tabs-scrolled", setup: func(g *gallery) {
			tabs(12)(g)
			g.tt.Wheel(ui.Point{X: 600, Y: 20}, 300, 0, true, 0)
			g.settle()
			g.tt.MoveTo(ui.Point{X: 800, Y: 700})
		}},
		{name: "tabs-end", setup: func(g *gallery) {
			tabs(12)(g)
			g.tt.Wheel(ui.Point{X: 600, Y: 20}, 5000, 0, true, 0)
			g.settle()
			g.tt.MoveTo(ui.Point{X: 800, Y: 700})
		}},
		{name: "tabs-pinned", setup: tabs(6, 1, 2)},
		{name: "tabs-pinned-active", setup: tabs(6, 0, 4)},
		{name: "tabs-menu", setup: func(g *gallery) { tabs(5, 1)(g); g.tt.RightClickAt(tabAt(g, "Pull requests")) }},
		{name: "tabs-drag", setup: func(g *gallery) {
			tabs(5, 1)(g)
			a, b := tabAt(g, "Automations"), tabAt(g, "Pull requests")
			g.tt.MoveTo(a)
			g.tt.PressButton(a, 0, 1)
			g.tt.MoveTo(ui.Point{X: a.X - 20, Y: a.Y})
			g.tt.MoveTo(b)
		}},
		{name: "tabs-new", setup: func(g *gallery) {
			tabs(12)(g)
			g.st.NewTab(state.Route{Kind: state.RouteNew})
		}},
		{name: "tabs-wheel", setup: func(g *gallery) {
			tabs(12)(g)
			g.tt.Wheel(ui.Point{X: 600, Y: 20}, 0, 200, true, 0)
			g.settle()
			g.tt.MoveTo(ui.Point{X: 800, Y: 700})
		}},
	}
}

func TestShellScenes(t *testing.T) {
	outDir := os.Getenv("NOVA_DUMP")
	if outDir == "" {
		t.Skip()
	}
	time.Local = time.UTC
	shard := 0
	fmt.Sscanf(os.Getenv("NOVA_DUMP_SHARD"), "%d", &shard)
	for i, sc := range shellScenes() {
		if i%4 != shard {
			continue
		}
		for _, mode := range []string{"dark", "light"} {
			name := fmt.Sprintf("%d-%s-%s", 160+i, sc.name, mode)
			t.Run(name, func(t *testing.T) {
				g := newGallery(t, sc, mode == "dark")
				defer g.panes.Close()
				sc.setup(g)
				g.settle()
				d := dumpScene{Texts: g.tt.DumpTexts(), Boxes: g.tt.DumpBoxes(), Access: []dumpAccess{}}
				for _, a := range g.tt.AccessAll() {
					if b := a.Bounds; a.Name != "" && b.W > 0 && b.H > 0 {
						d.Access = append(d.Access, dumpAccess{fmt.Sprint(a.Role), a.Name, b.X, b.Y, b.W, b.H})
					}
				}
				f, _ := os.Create(filepath.Join(outDir, name+".json"))
				_ = json.NewEncoder(f).Encode(d)
				f.Close()
				g.write(filepath.Join(outDir, name+".png"))
			})
		}
	}
}
