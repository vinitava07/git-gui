package main

import (
	"encoding/json"
	"errors"
	"image"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget/material"
	"ramo/internal/git"
)

func TestRepositoryList(t *testing.T) {
	config := t.TempDir()
	t.Setenv("AppData", config)
	t.Setenv("XDG_CONFIG_HOME", config)
	first := filepath.Join(config, "first")
	moved := filepath.Join(config, "moved")
	other := filepath.Join(config, "other")

	c := client{picked: make(chan selection, 1)}
	c.state.Root = other
	c.rememberRepository(first)
	c.rememberRepository(other)
	c.addRepository(first)
	c.library.show(c.repositories)
	c.picked <- selection{previous: first, err: errors.New("folder missing")}
	c.update(layout.Context{})
	if !c.library.unavailable[first] || c.state.Root != other || len(c.repositories) != 2 {
		t.Fatal("failed open changed the active repository or list")
	}

	c.replaceRepository(first, moved)
	var reopened client
	reopened.readSettings()
	if len(reopened.repositories) != 2 || reopened.lastRepo != moved || reopened.repositories[1] != moved {
		t.Fatal(reopened.repositories, reopened.lastRepo)
	}
	reopened.removeRepository(moved)
	c.repositories = nil
	c.readSettings()
	if len(c.repositories) != 1 || c.repositories[0] != other || c.lastRepo != "" {
		t.Fatal(c.repositories, c.lastRepo)
	}
}

func TestRepositoryOrderingAndPersistence(t *testing.T) {
	config := t.TempDir()
	t.Setenv("AppData", config)
	t.Setenv("XDG_CONFIG_HOME", config)

	zeta := filepath.Join(config, "zeta")
	alpha := filepath.Join(config, "Alpha")
	beta := filepath.Join(config, "beta")

	c := client{theme: material.NewTheme()}
	c.rememberRepository(zeta)
	c.rememberRepository(alpha)
	c.rememberRepository(beta)
	// Reopen zeta so Recent differs from Added order.
	c.rememberRepository(zeta)

	// Default is Manual in initial addition order.
	if got := c.displayedRepositories(); !slices.Equal(got, []string{zeta, alpha, beta}) {
		t.Fatalf("initial manual order = %v", got)
	}

	// Sort by Name (A-Z), then toggle to Z-A.
	c.setRepositorySort(repoSortName)
	if got := c.displayedRepositories(); !slices.Equal(got, []string{alpha, beta, zeta}) {
		t.Fatalf("A-Z order = %v", got)
	}
	c.setRepositorySort(repoSortName)
	if got := c.displayedRepositories(); !slices.Equal(got, []string{zeta, beta, alpha}) {
		t.Fatalf("Z-A order = %v", got)
	}

	// Sort by Added (oldest first), then toggle to newest first.
	c.setRepositorySort(repoSortAdded)
	if got := c.displayedRepositories(); !slices.Equal(got, []string{zeta, alpha, beta}) {
		t.Fatalf("Added oldest-first = %v", got)
	}
	c.setRepositorySort(repoSortAdded)
	if got := c.displayedRepositories(); !slices.Equal(got, []string{beta, alpha, zeta}) {
		t.Fatalf("Added newest-first = %v", got)
	}

	// Sort by Recent (most recently opened first).
	c.setRepositorySort(repoSortRecent)
	if got := c.displayedRepositories(); !slices.Equal(got, []string{zeta, beta, alpha}) {
		t.Fatalf("Recent order = %v", got)
	}

	// Manual reorder while in a preset sort captures current view, moves item, and switches to Manual.
	c.moveRepository(2, 0) // move alpha from index 2 to 0 in [zeta, beta, alpha]
	if c.repositorySortMode() != repoSortManual {
		t.Fatalf("expected manual sort after move, got %q", c.repositorySortMode())
	}
	if got := c.displayedRepositories(); !slices.Equal(got, []string{alpha, zeta, beta}) {
		t.Fatalf("after moveRepository(2, 0) = %v", got)
	}

	// Switching to A-Z and back to Manual preserves the custom order.
	c.setRepositorySort(repoSortName)
	c.setRepositorySort(repoSortManual)
	if got := c.displayedRepositories(); !slices.Equal(got, []string{alpha, zeta, beta}) {
		t.Fatalf("manual order lost after preset toggle = %v", got)
	}

	// Verify persistence across restarts (including preset mode and metadata).
	c.setRepositorySort(repoSortAdded)
	c.setRepositorySort(repoSortAdded) // newest first
	var reopened client
	reopened.readSettings()
	if reopened.repositorySortMode() != repoSortAdded || !reopened.repoDesc {
		t.Fatalf("sort preference not restored: mode=%q desc=%v", reopened.repositorySortMode(), reopened.repoDesc)
	}
	if got := reopened.displayedRepositories(); !slices.Equal(got, []string{beta, alpha, zeta}) {
		t.Fatalf("restored Added newest-first = %v", got)
	}
	reopened.setRepositorySort(repoSortManual)
	if got := reopened.displayedRepositories(); !slices.Equal(got, []string{alpha, zeta, beta}) {
		t.Fatalf("restored manual order = %v", got)
	}
}

func TestLegacySettingsSeedRepositoryMeta(t *testing.T) {
	config := t.TempDir()
	t.Setenv("AppData", config)
	t.Setenv("XDG_CONFIG_HOME", config)

	first := filepath.Join(config, "first")
	second := filepath.Join(config, "second")
	third := filepath.Join(config, "third")
	legacy := map[string]any{
		"repository":   second,
		"repositories": []string{first, second, third},
	}
	raw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	path := settingsPath()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}

	var c client
	c.readSettings()
	c.setRepositorySort(repoSortAdded)
	if got := c.displayedRepositories(); !slices.Equal(got, []string{first, second, third}) {
		t.Fatalf("legacy Added order = %v", got)
	}
	c.setRepositorySort(repoSortRecent)
	if got := c.displayedRepositories(); got[0] != second {
		t.Fatalf("expected legacy last repository %q first in Recent, got %v", second, got)
	}
}

func TestRepositoryMenuLayout(t *testing.T) {
	config := t.TempDir()
	t.Setenv("AppData", config)
	t.Setenv("XDG_CONFIG_HOME", config)

	first := filepath.Join(config, "zebra")
	second := filepath.Join(config, "alpha")
	c := client{
		theme: material.NewTheme(),
		state: git.Snapshot{Root: second, Branch: "main...origin/main"},
	}
	c.rememberRepository(first)
	c.rememberRepository(second)

	c.buttons[0].Click()
	c.update(layout.Context{})
	if !c.library.open {
		t.Fatal("repository menu did not open")
	}
	var ops op.Ops
	g := layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(900, 560))}
	c.draw(g)
	if c.library.list.Position.Count != 2 {
		t.Fatalf("expected 2 visible repositories, got %d", c.library.list.Position.Count)
	}

	// Clicking the A-Z sort pill reorders displayed list.
	c.library.sortButtons[3].Click()
	c.update(layout.Context{})
	if !slices.Equal(c.library.order, []string{second, first}) {
		t.Fatalf("expected A-Z order [%s %s], got %v", second, first, c.library.order)
	}
	ops.Reset()
	cardCtx := layout.Context{Ops: &ops, Constraints: layout.Constraints{Max: image.Pt(600, 120)}}
	if cardDim := c.repositoryCard(cardCtx, 0, "main", true, false); cardDim.Size.X > 600 {
		t.Fatalf("repository card overflowed available width: got %d, max 600", cardDim.Size.X)
	}

	// Clicking Move Down on the first row swaps rows and switches to Manual.
	c.library.rows[0].down.Click()
	c.update(layout.Context{})
	if c.repositorySortMode() != repoSortManual || !slices.Equal(c.library.order, []string{first, second}) {
		t.Fatalf("move down failed: mode=%q order=%v", c.repositorySortMode(), c.library.order)
	}

	// Clicking the current repository closes the menu without triggering a reload.
	c.library.rows[1].open.Click()
	c.update(layout.Context{})
	if c.library.open || c.busy {
		t.Fatalf("clicking current repository should close menu cleanly: open=%v busy=%v", c.library.open, c.busy)
	}

	// Reopen and verify drag indicator + clone sub-view render without error.
	c.buttons[0].Click()
	c.update(layout.Context{})
	c.library.dragging = true
	c.library.dragFrom = 0
	c.library.dragTo = 1
	ops.Reset()
	c.draw(g)
	c.library.dragging = false

	c.library.clone.Click()
	c.update(layout.Context{})
	if !c.library.cloning {
		t.Fatal("clone form did not open")
	}
	ops.Reset()
	c.draw(g)
	c.library.cancel.Click()
	c.update(layout.Context{})
	if c.library.cloning || !c.library.open {
		t.Fatal("Back did not return to saved repositories")
	}
}

func TestRepositoryMenuAutoScrollAndJumpCurrent(t *testing.T) {
	config := t.TempDir()
	t.Setenv("AppData", config)
	t.Setenv("XDG_CONFIG_HOME", config)

	var repos []string
	c := client{theme: material.NewTheme()}
	for _, name := range []string{"r0", "r1", "r2", "r3", "r4", "r5", "r6", "r7"} {
		p := filepath.Join(config, name)
		repos = append(repos, p)
		c.addRepository(p)
	}
	c.state.Root = repos[6]
	c.buttons[0].Click()
	c.update(layout.Context{})
	if c.library.list.Position.First != 5 {
		t.Fatalf("expected auto-scroll to index 5 for active repo at 6, got %d", c.library.list.Position.First)
	}

	// Scroll back to top, then click the Current jump pill.
	c.library.list.Position = layout.Position{First: 0}
	c.library.jumpCurrent.Click()
	c.update(layout.Context{})
	if c.library.list.Position.First != 5 {
		t.Fatalf("expected jump to current at index 5, got %d", c.library.list.Position.First)
	}
}

func TestDraggedSlotSource(t *testing.T) {
	// Dragging downward: item 1 -> slot 3 yields [0, 2, 3, -1].
	gotDown := []int{
		draggedSlotSource(0, 1, 3),
		draggedSlotSource(1, 1, 3),
		draggedSlotSource(2, 1, 3),
		draggedSlotSource(3, 1, 3),
	}
	if !slices.Equal(gotDown, []int{0, 2, 3, -1}) {
		t.Fatalf("downward slot mapping = %v", gotDown)
	}
	// Dragging upward: item 3 -> slot 1 yields [0, -1, 1, 2].
	gotUp := []int{
		draggedSlotSource(0, 3, 1),
		draggedSlotSource(1, 3, 1),
		draggedSlotSource(2, 3, 1),
		draggedSlotSource(3, 3, 1),
	}
	if !slices.Equal(gotUp, []int{0, -1, 1, 2}) {
		t.Fatalf("upward slot mapping = %v", gotUp)
	}
}

func TestRepositoryInteractiveDragReorder(t *testing.T) {
	config := t.TempDir()
	t.Setenv("AppData", config)
	t.Setenv("XDG_CONFIG_HOME", config)

	a := filepath.Join(config, "alpha")
	b := filepath.Join(config, "beta")
	gRepo := filepath.Join(config, "gamma")
	c := client{
		theme: material.NewTheme(),
		state: git.Snapshot{Root: a, Branch: "main"},
	}
	c.rememberRepository(a)
	c.rememberRepository(b)
	c.rememberRepository(gRepo)
	c.showRepositoryMenu()

	var router input.Router
	var ops op.Ops
	frame := func() {
		ops.Reset()
		g := layout.Context{
			Ops:         &ops,
			Source:      router.Source(),
			Constraints: layout.Exact(image.Pt(600, 320)),
		}
		c.updateRepositories(g)
		c.repositoryList(g)
		router.Frame(&ops)
	}

	// Render initial layout so slot bounds are recorded.
	frame()
	if len(c.library.slotHeights) != 3 || c.library.slotHeights[0] <= 0 {
		t.Fatalf("expected measured row heights, got %v", c.library.slotHeights)
	}

	// Drag row 0 (alpha) down onto row 2 (gamma).
	startY := float32(c.library.slotTops[0] + c.library.slotHeights[0]/2)
	targetY := float32(c.library.slotTops[2] + c.library.slotHeights[2]/2)
	router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(18, startY)})
	frame()
	if !c.library.dragging || c.library.dragFrom != 0 {
		t.Fatalf("drag did not start on row 0: dragging=%v from=%d", c.library.dragging, c.library.dragFrom)
	}
	router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(18, targetY)})
	frame()
	if c.library.dragTo != 2 {
		t.Fatalf("expected live drag target 2, got %d", c.library.dragTo)
	}
	router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(18, targetY)})
	frame()
	if c.library.dragging {
		t.Fatal("drag did not end on release")
	}
	if !slices.Equal(c.library.order, []string{b, gRepo, a}) {
		t.Fatalf("expected order [beta gamma alpha], got %v", c.library.order)
	}

	// Drag row 2 (alpha) up to row 0, then cancel with Escape.
	startY = float32(c.library.slotTops[2] + c.library.slotHeights[2]/2)
	targetY = float32(c.library.slotTops[0] + c.library.slotHeights[0]/2)
	router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(18, startY)})
	frame()
	router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(18, targetY)})
	frame()
	if !c.library.dragging || c.library.dragTo != 0 {
		t.Fatalf("expected live upward drag to 0: dragging=%v to=%d", c.library.dragging, c.library.dragTo)
	}
	router.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	frame()
	if c.library.dragging || !c.library.open {
		t.Fatalf("Escape during drag should cancel drag and keep menu open: dragging=%v open=%v", c.library.dragging, c.library.open)
	}
	if !slices.Equal(c.library.order, []string{b, gRepo, a}) {
		t.Fatalf("canceled drag changed order: %v", c.library.order)
	}
}

func TestRepositorySortBarStableSize(t *testing.T) {
	config := t.TempDir()
	t.Setenv("AppData", config)
	t.Setenv("XDG_CONFIG_HOME", config)

	c := client{theme: material.NewTheme()}
	c.rememberRepository(filepath.Join(config, "alpha"))
	c.rememberRepository(filepath.Join(config, "beta"))
	c.showRepositoryMenu()

	measure := func() image.Point {
		var ops op.Ops
		g := layout.Context{Ops: &ops, Constraints: layout.Constraints{Max: image.Pt(600, 120)}}
		return c.repositorySortBar(g).Size
	}
	base := measure()
	for i := range repositorySortOptions {
		c.library.sortButtons[i].Click()
		c.updateRepositories(layout.Context{})
		if got := measure(); got != base {
			t.Fatalf("sort bar changed size after clicking option %d: got %v, want %v", i, got, base)
		}
		// Click again to toggle direction.
		c.library.sortButtons[i].Click()
		c.updateRepositories(layout.Context{})
		if got := measure(); got != base {
			t.Fatalf("sort bar changed size after toggling option %d: got %v, want %v", i, got, base)
		}
	}
}
