package main

import (
	"context"
	"fmt"
	"image"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gioui.org/gesture"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"
	"ramo/internal/git"
)

var (
	repoCurrentIcon = symbol(icons.ActionCheckCircle)
	repoDragIcon    = symbol(icons.EditorDragHandle)
	repoMoveUpIcon  = symbol(icons.NavigationArrowUpward)
	repoMoveDnIcon  = symbol(icons.NavigationArrowDownward)
)

var repositorySortOptions = [...]struct {
	mode  repositorySort
	label string
	width unit.Dp
}{
	{repoSortManual, "Manual", 66},
	{repoSortRecent, "Recent", 82},
	{repoSortAdded, "Added", 80},
	{repoSortName, "A–Z", 68},
}

type repositoryRow struct {
	open, locate, remove, up, down widget.Clickable
}

type repositoryMenu struct {
	open, cloning                      bool
	opening                            string
	order                              []string
	rows                               []repositoryRow
	sortButtons                        [len(repositorySortOptions)]widget.Clickable
	jumpCurrent                        widget.Clickable
	unavailable                        map[string]bool
	outside, panel, add, clone, cancel widget.Clickable
	list                               widget.List
	url                                widget.Editor
	err                                string

	drag                     gesture.Drag
	dragging                 bool
	dragFrom, dragTo         int
	dragY, dragAnchorY       float32
	dragCardHeight           int
	slotTops, slotHeights    []int
	visibleFirst, visibleEnd int
	listSize                 image.Point
	lastAutoScroll           time.Time
	movedPath                string
	movedUntil               time.Time
}

func draggedSlotSource(slot, dragFrom, dragTo int) int {
	if slot == dragTo {
		return -1
	}
	if dragFrom < dragTo && slot >= dragFrom && slot < dragTo {
		return slot + 1
	}
	if dragFrom > dragTo && slot > dragTo && slot <= dragFrom {
		return slot - 1
	}
	return slot
}

func (m *repositoryMenu) show(paths []string) {
	m.open = true
	m.list.Axis = layout.Vertical
	m.list.Position = layout.Position{}
	m.movedPath = ""
	m.movedUntil = time.Time{}
	m.sync(paths)
}

func (m *repositoryMenu) sync(paths []string) {
	m.order = slices.Clone(paths)
	m.rows = make([]repositoryRow, len(m.order))
	m.slotTops = make([]int, len(m.order))
	m.slotHeights = make([]int, len(m.order))
	m.dragging = false
}

func (m *repositoryMenu) close() {
	m.open = false
	m.cloning = false
	m.dragging = false
	m.movedPath = ""
	m.movedUntil = time.Time{}
	m.err = ""
	m.url.SetText("")
}

func (m *repositoryMenu) markMoved(path string, now time.Time, target int) {
	m.movedPath = path
	if !now.IsZero() {
		m.movedUntil = now.Add(650 * time.Millisecond)
	}
	if target < m.list.Position.First {
		m.list.Position = layout.Position{First: target}
	} else if m.list.Position.Count > 0 && target >= m.list.Position.First+m.list.Position.Count {
		m.list.Position = layout.Position{First: max(0, target-m.list.Position.Count+1)}
	}
}

func (m *repositoryMenu) indexOf(root string) int {
	if root == "" {
		return -1
	}
	for i, path := range m.order {
		if sameRepository(path, root) {
			return i
		}
	}
	return -1
}

func (m *repositoryMenu) slotAtY(y float32) int {
	if m.visibleEnd <= m.visibleFirst || len(m.slotTops) < m.visibleEnd {
		return -1
	}
	for slot := m.visibleFirst; slot < m.visibleEnd; slot++ {
		top := float32(m.slotTops[slot])
		bottom := top + float32(m.slotHeights[slot])
		if y >= top && y < bottom {
			return slot
		}
	}
	return -1
}

func (m *repositoryMenu) targetSlotForDrag() int {
	if m.visibleEnd <= m.visibleFirst || len(m.slotTops) < m.visibleEnd {
		return m.dragFrom
	}
	centerY := m.dragY - m.dragAnchorY + float32(m.dragCardHeight)/2
	firstTop := float32(m.slotTops[m.visibleFirst])
	if centerY <= firstTop {
		return m.visibleFirst
	}
	last := m.visibleEnd - 1
	lastBottom := float32(m.slotTops[last] + m.slotHeights[last])
	if centerY >= lastBottom {
		return last
	}
	if slot := m.slotAtY(centerY); slot >= 0 {
		return slot
	}
	return m.dragTo
}

func (m *repositoryMenu) report(path string, err error) {
	m.err = err.Error()
	if path != "" {
		if m.unavailable == nil {
			m.unavailable = make(map[string]bool)
		}
		m.unavailable[path] = true
	}
}

func (c *client) showRepositoryMenu() {
	c.library.show(c.displayedRepositories())
	if idx := c.library.indexOf(c.currentRepoKey()); idx >= 5 {
		c.library.list.Position = layout.Position{First: idx - 1}
	}
}

func (c *client) currentRepositoryBranch() string {
	if c.state.Root == "" {
		return ""
	}
	name, _, _ := strings.Cut(c.state.Branch, "...")
	if name == "" || name == "No repository" {
		return ""
	}
	if r := []rune(name); len(r) > 20 {
		name = string(r[:17]) + "…"
	}
	return name
}

// A saved path is validated before replacing the active repository. An empty
// path opens the folder picker, either to add a repository or to locate it.
func (c *client) openRepository(path, previous string) {
	if path == "" {
		if c.picking {
			return
		}
		c.picking = true
	} else {
		if c.library.opening != "" {
			return
		}
		c.library.opening = path
	}
	c.library.err = ""
	owner := c.owner
	go func() {
		var err error
		if path == "" {
			path, err = choose(owner)
		}
		if err == nil && path != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			path, err = git.Root(ctx, path)
		}
		c.picked <- selection{path: path, previous: previous, err: err}
		c.win.Invalidate()
	}()
}

func (c *client) cloneRepository(remote string) {
	if c.picking || c.cloneTask != nil {
		return
	}
	folder, _ := git.CloneFolder(remote)
	activity := "Cloning repository…"
	if folder != "" {
		activity = "Cloning " + folder + "…"
	}
	c.picking = true
	c.library.err = ""
	c.library.cloning = false
	c.library.url.SetText("")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	c.cloneTask = &repoTask{activity: activity, badge: "Cloning…", cancel: cancel}
	owner := c.owner
	go func() {
		defer cancel()
		parent, err := choose(owner)
		var path string
		if err == nil && parent != "" {
			path, err = git.Clone(ctx, remote, parent)
		}
		c.picked <- selection{path: path, cloned: true, err: err}
		c.win.Invalidate()
	}()
}

func (c *client) updateRepositories(g ctx) bool {
	m := &c.library
	if !m.open {
		return false
	}
	if len(m.rows) != len(m.order) {
		m.sync(c.displayedRepositories())
	}
	if m.movedPath != "" && !m.movedUntil.IsZero() && !g.Now.IsZero() && !g.Now.Before(m.movedUntil) {
		m.movedPath = ""
		m.movedUntil = time.Time{}
	}
	if m.outside.Clicked(g) && !m.dragging {
		m.close()
		return true
	}
	if _, ok := g.Event(key.Filter{Name: key.NameEscape}); ok {
		if m.dragging {
			m.dragging = false
			return true
		}
		m.close()
		return true
	}
	if m.cloning {
		if m.cancel.Clicked(g) {
			m.cloning = false
			m.err = ""
			return true
		}
		if m.clone.Clicked(g) {
			remote := strings.TrimSpace(m.url.Text())
			if _, err := git.CloneFolder(remote); err != nil {
				m.err = err.Error()
			} else {
				c.cloneRepository(remote)
			}
		}
		return true
	}
	if m.add.Clicked(g) {
		c.openRepository("", "")
		return true
	}
	if m.clone.Clicked(g) {
		m.cloning = true
		m.err = ""
		m.url.SingleLine = true
		return true
	}
	if m.jumpCurrent.Clicked(g) {
		if idx := m.indexOf(c.currentRepoKey()); idx >= 0 {
			first := 0
			if idx >= 5 {
				first = idx - 1
			}
			m.list.Position = layout.Position{First: first}
		}
		return true
	}
	for i, option := range repositorySortOptions {
		if m.sortButtons[i].Clicked(g) {
			c.setRepositorySort(option.mode)
			return true
		}
	}
	if g.Enabled() && len(m.order) > 1 {
		for {
			e, ok := m.drag.Update(g.Metric, g.Source, gesture.Vertical)
			if !ok {
				break
			}
			switch e.Kind {
			case pointer.Press:
				if slot := m.slotAtY(e.Position.Y); slot >= 0 {
					m.dragging = true
					m.dragFrom = slot
					m.dragTo = slot
					m.dragY = e.Position.Y
					m.dragAnchorY = e.Position.Y - float32(m.slotTops[slot])
					m.dragCardHeight = m.slotHeights[slot]
					m.lastAutoScroll = g.Now
				}
			case pointer.Drag:
				if m.dragging {
					m.dragY = e.Position.Y
					m.dragTo = m.targetSlotForDrag()
				}
			case pointer.Release:
				if m.dragging {
					from, to := m.dragFrom, m.dragTo
					m.dragging = false
					if from != to && from >= 0 && from < len(m.order) {
						movedPath := m.order[from]
						c.moveRepository(from, to)
						m.markMoved(movedPath, g.Now, to)
					}
					return true
				}
			case pointer.Cancel:
				m.dragging = false
			}
		}
	}
	if m.dragging {
		c.autoScrollRepositoryDrag(g)
		return true
	}
	for i := range m.rows {
		row, path := &m.rows[i], m.order[i]
		switch {
		case row.up.Clicked(g):
			if i > 0 {
				c.moveRepository(i, i-1)
				m.markMoved(path, g.Now, i-1)
			}
		case row.down.Clicked(g):
			if i < len(m.order)-1 {
				c.moveRepository(i, i+1)
				m.markMoved(path, g.Now, i+1)
			}
		case row.open.Clicked(g):
			if sameRepository(path, c.currentRepoKey()) && !m.unavailable[path] {
				m.close()
			} else {
				c.openRepository(path, path)
			}
		case row.locate.Clicked(g):
			c.openRepository("", path)
		case row.remove.Clicked(g):
			c.removeRepository(path)
			delete(m.unavailable, path)
			m.err = ""
			m.sync(c.displayedRepositories())
		default:
			continue
		}
		return true
	}
	return true
}

func (c *client) autoScrollRepositoryDrag(g ctx) {
	m := &c.library
	if !m.dragging || m.listSize.Y <= 0 {
		return
	}
	edge := float32(g.Dp(34))
	var step float32
	if m.dragY < edge && (m.list.Position.First > 0 || m.list.Position.Offset > 0) {
		step = -0.22
	} else if m.dragY > float32(m.listSize.Y)-edge && m.list.Position.BeforeEnd {
		step = 0.22
	}
	if step == 0 {
		return
	}
	if g.Now.IsZero() || g.Now.Sub(m.lastAutoScroll) >= 40*time.Millisecond {
		m.list.ScrollBy(step)
		m.lastAutoScroll = g.Now
		m.dragTo = m.targetSlotForDrag()
	}
	if !g.Now.IsZero() {
		g.Execute(op.InvalidateCmd{At: g.Now.Add(40 * time.Millisecond)})
	}
}

func (c *client) drawRepositories(g ctx) {
	m := &c.library
	if m.movedPath != "" && !m.movedUntil.IsZero() && g.Now.Before(m.movedUntil) {
		g.Execute(op.InvalidateCmd{At: m.movedUntil})
	}
	m.outside.Layout(g, func(g ctx) dim { return dim{Size: g.Constraints.Max} })
	width := min(g.Dp(620), g.Constraints.Max.X-g.Dp(24))
	height := min(g.Dp(480), g.Constraints.Max.Y-g.Dp(76))
	if width <= 0 || height <= 0 {
		return
	}
	offset := op.Offset(image.Pt(g.Constraints.Max.X-width-g.Dp(12), g.Dp(56))).Push(g.Ops)
	defer offset.Pop()
	g.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, height)}
	m.panel.Layout(g, func(g ctx) dim {
		return layout.Background{}.Layout(g, func(g ctx) dim {
			r := image.Rectangle{Max: g.Constraints.Min}.Add(image.Pt(0, g.Dp(5))).Inset(-2)
			paint.FillShape(g.Ops, rgb(c.colors.shadow), clip.UniformRRect(r, g.Dp(12)).Op(g.Ops))
			return dim{Size: g.Constraints.Min}
		}, surface(c.colors.raised, c.colors.border, 10, padding(10, 10, c.repositoryContents)))
	})
}

func (c *client) repositoryContents(g ctx) dim {
	m := &c.library
	if m.cloning {
		return vertical.Layout(g, layout.Rigid(padding(4, 5, c.title("Clone repository", 15, c.colors.ink))),
			layout.Rigid(func(g ctx) dim {
				editor := material.Editor(c.theme, &m.url, "Repository URL")
				editor.HintColor = rgb(c.colors.muted)
				return surface(c.colors.canvas, c.colors.border, 4, padding(8, 8, editor.Layout))(g)
			}),
			layout.Rigid(padding(4, 5, c.label("Choose a parent folder. Ramo creates a folder for the clone.", 12, c.colors.muted))),
			layout.Rigid(c.repositoryError),
			layout.Rigid(func(g ctx) dim {
				return horizontal.Layout(g,
					layout.Rigid(c.branchButton(&m.clone, "Choose destination and clone…", strings.TrimSpace(m.url.Text()) != "")),
					layout.Rigid(c.branchButton(&m.cancel, "Back", true)))
			}))
	}
	return vertical.Layout(g,
		layout.Rigid(func(g ctx) dim {
			return horizontal.Layout(g,
				layout.Flexed(1, func(g ctx) dim {
					parts := []layout.FlexChild{layout.Rigid(c.title("Repositories", 15, c.colors.ink))}
					if len(m.order) > 0 {
						parts = append(parts, layout.Rigid(func(g ctx) dim {
							return layout.Inset{Left: 8}.Layout(g, surface(c.colors.canvas, c.colors.border, 10,
								padding(7, 2, c.title(fmt.Sprintf("%d", len(m.order)), 11, c.colors.muted))))
						}))
					}
					return horizontal.Layout(g, parts...)
				}),
				layout.Rigid(c.branchButton(&m.add, "Add local…", !c.picking)),
				layout.Rigid(c.branchButton(&m.clone, "Clone…", !c.picking && c.cloneTask == nil)))
		}),
		layout.Rigid(c.repositoryCloneBanner),
		layout.Rigid(c.repositorySortBar),
		layout.Rigid(c.repositoryError),
		layout.Rigid(c.repositoryList))
}

func (c *client) repositorySortHint() string {
	m := &c.library
	if m.dragging && m.dragFrom >= 0 && m.dragFrom < len(m.order) {
		return fmt.Sprintf("Moving %s to position %d of %d — release to drop, Esc to cancel",
			filepath.Base(m.order[m.dragFrom]), m.dragTo+1, len(m.order))
	}
	switch c.repositorySortMode() {
	case repoSortManual:
		if len(m.order) > 1 {
			return "Custom order · Drag handle or use arrows to reorder"
		}
		return "Custom order"
	case repoSortRecent:
		if c.repoDesc {
			return "Least recently opened first"
		}
		return "Most recently opened first"
	case repoSortAdded:
		if c.repoDesc {
			return "Order added or cloned (newest first)"
		}
		return "Order added or cloned (oldest first)"
	case repoSortName:
		if c.repoDesc {
			return "Alphabetical by name (Z–A)"
		}
		return "Alphabetical by name (A–Z)"
	default:
		return ""
	}
}

func (c *client) repositorySortBar(g ctx) dim {
	m := &c.library
	if len(m.order) == 0 {
		return dim{}
	}
	activeMode := c.repositorySortMode()
	var pills []layout.FlexChild
	pills = append(pills, layout.Rigid(padding(4, 0, c.label("Order", 12, c.colors.muted))))
	for i, option := range repositorySortOptions {
		i, option := i, option
		active := activeMode == option.mode
		label := option.label
		if option.mode == repoSortName && active && c.repoDesc {
			label = "Z–A"
		}
		pills = append(pills, layout.Rigid(func(g ctx) dim {
			bg, fg, edge := c.colors.canvas, c.colors.muted, c.colors.border
			if active {
				bg, fg, edge = c.colors.selected, c.colors.ink, c.colors.primary
			} else if m.sortButtons[i].Hovered() {
				bg, fg = c.colors.buttonFill, c.colors.ink
			}
			return layout.Inset{Left: 5}.Layout(g, func(g ctx) dim {
				size := image.Pt(min(g.Dp(option.width), g.Constraints.Max.X), g.Dp(26))
				g.Constraints = layout.Exact(size)
				return m.sortButtons[i].Layout(g, surface(bg, edge, 4, func(g ctx) dim {
					return layout.Center.Layout(g, func(g ctx) dim {
						parts := []layout.FlexChild{layout.Rigid(c.title(label, 12, fg))}
						if active && option.mode != repoSortManual {
							arrow := upIcon
							if (option.mode == repoSortRecent && !c.repoDesc) || (option.mode != repoSortRecent && c.repoDesc) {
								arrow = downIcon
							}
							parts = append(parts, layout.Rigid(func(g ctx) dim {
								return layout.Inset{Left: 3}.Layout(g, glyph(arrow, 14, c.colors.primary))
							}))
						}
						return horizontal.Layout(g, parts...)
					})
				}))
			})
		}))
	}
	pills = append(pills, layout.Flexed(1, func(g ctx) dim { return dim{Size: image.Pt(g.Constraints.Max.X, 0)} }))
	if len(m.order) > 1 && m.indexOf(c.currentRepoKey()) >= 0 {
		currentLabel := "Current · " + filepath.Base(c.currentRepoKey())
		if r := []rune(currentLabel); len(r) > 22 {
			currentLabel = string(r[:19]) + "…"
		}
		pills = append(pills, layout.Rigid(func(g ctx) dim {
			bg, edge := c.colors.canvas, c.colors.primary
			if m.jumpCurrent.Hovered() {
				bg = c.colors.selected
			}
			return m.jumpCurrent.Layout(g, surface(bg, edge, 10, padding(8, 3, func(g ctx) dim {
				semantic.LabelOp("Jump to current repository").Add(g.Ops)
				return horizontal.Layout(g,
					layout.Rigid(glyph(repoCurrentIcon, 13, c.colors.primary)),
					layout.Rigid(func(g ctx) dim {
						return layout.Inset{Left: 4}.Layout(g, c.title(currentLabel, 11, c.colors.ink))
					}))
			})))
		}))
	}
	hintColor := c.colors.muted
	if m.dragging {
		hintColor = c.colors.primary
	}
	return layout.Inset{Top: 6, Bottom: 6}.Layout(g, func(g ctx) dim {
		return vertical.Layout(g,
			layout.Rigid(func(g ctx) dim { return horizontal.Layout(g, pills...) }),
			layout.Rigid(padding(4, 3, c.label(c.repositorySortHint(), 11, hintColor))))
	})
}

func (c *client) repositoryCloneBanner(g ctx) dim {
	if c.cloneTask == nil {
		return dim{}
	}
	return layout.Inset{Top: 6}.Layout(g, surface(c.colors.canvas, c.colors.border, 4, padding(8, 5, func(g ctx) dim {
		return horizontal.Layout(g,
			layout.Rigid(func(g ctx) dim {
				loader := material.Loader(c.theme)
				return layout.Inset{Right: 8}.Layout(g, func(g ctx) dim {
					size := g.Dp(14)
					g.Constraints = layout.Exact(image.Pt(size, size))
					return loader.Layout(g)
				})
			}),
			layout.Flexed(1, c.label(c.cloneTask.activity, 12, c.colors.ink)))
	})))
}

func (c *client) repositoryError(g ctx) dim {
	if c.library.err == "" {
		return dim{}
	}
	label := material.Label(c.theme, 13, c.library.err)
	label.Color = rgb(c.colors.removed)
	label.MaxLines = 4
	return padding(4, 5, label.Layout)(g)
}

func (c *client) repositoryIconButton(button *widget.Clickable, icon *widget.Icon, label string, enabled bool) layout.Widget {
	return func(g ctx) dim {
		bg, fg, edge := c.colors.buttonFill, c.colors.ink, c.colors.buttonEdge
		if !enabled {
			g = g.Disabled()
			bg, fg, edge = c.colors.canvas, c.colors.muted, c.colors.border
		} else if button.Hovered() {
			bg = c.colors.selected
		}
		return padding(2, 3, func(g ctx) dim {
			return button.Layout(g, surface(bg, edge, 4, padding(5, 5, func(g ctx) dim {
				semantic.LabelOp(label).Add(g.Ops)
				return glyph(icon, 14, fg)(g)
			})))
		})(g)
	}
}

func (c *client) repositoryDropSlot(g ctx, height, rank int) dim {
	slotHeight := max(g.Dp(52), height-g.Dp(5))
	return layout.Inset{Bottom: 5}.Layout(g, func(g ctx) dim {
		g.Constraints = layout.Exact(image.Pt(g.Constraints.Max.X, slotHeight))
		return surface(c.colors.canvas, c.colors.primary, 6, func(g ctx) dim {
			return layout.Center.Layout(g, c.title(fmt.Sprintf("Drop here · #%d", rank), 12, c.colors.primary))
		})(g)
	})
}

func (c *client) repositoryCard(g ctx, idx int, activeBranch string, canReorder, floating bool) dim {
	m := &c.library
	path, row := m.order[idx], &m.rows[idx]
	isCurrent := sameRepository(path, c.currentRepoKey())
	activeTask := c.taskFor(path)
	recentlyMoved := !floating && m.movedPath != "" && sameRepository(path, m.movedPath)

	bg, outline := c.colors.panel, c.colors.border
	if isCurrent {
		bg, outline = c.colors.selected, c.colors.primary
	} else if !m.dragging && row.open.Hovered() {
		bg = c.colors.selected
	}
	if recentlyMoved && !isCurrent {
		bg, outline = c.colors.selected, c.colors.primary
	}
	if floating {
		bg, outline = c.colors.selected, c.colors.primary
	}
	detail, detailColor := path, c.colors.muted
	if m.unavailable[path] {
		detail, detailColor = "Unavailable · "+path, c.colors.removed
	}

	disableIfDragging := func(g ctx) ctx {
		if m.dragging {
			return g.Disabled()
		}
		return g
	}

	rowContent := func(g ctx) dim {
		var parts []layout.FlexChild
		if canReorder {
			parts = append(parts, layout.Rigid(func(g ctx) dim {
				gripBG, gripFG, gripEdge := c.colors.canvas, c.colors.muted, c.colors.border
				if floating {
					gripBG, gripFG, gripEdge = c.colors.primary, c.colors.primaryInk, c.colors.primary
				} else if isCurrent {
					gripBG, gripFG, gripEdge = c.colors.buttonFill, c.colors.ink, c.colors.buttonEdge
				}
				return layout.Inset{Right: 4}.Layout(g, func(g ctx) dim {
					g.Constraints = layout.Exact(image.Pt(g.Dp(26), g.Dp(34)))
					return surface(gripBG, gripEdge, 4, func(g ctx) dim {
						return layout.Center.Layout(g, glyph(repoDragIcon, 16, gripFG))
					})(g)
				})
			}))
		}
		parts = append(parts,
			layout.Flexed(1, func(g ctx) dim {
				return row.open.Layout(disableIfDragging(g), padding(4, 5, func(g ctx) dim {
					icon, iconColor := buttonIcons[0], c.colors.muted
					if isCurrent {
						icon, iconColor = repoCurrentIcon, c.colors.primary
					} else if !m.dragging && row.open.Hovered() {
						iconColor = c.colors.ink
					}
					return horizontal.Layout(g,
						layout.Rigid(func(g ctx) dim {
							return layout.Inset{Right: 8}.Layout(g, glyph(icon, 17, iconColor))
						}),
						layout.Flexed(1, func(g ctx) dim {
							titleParts := []layout.FlexChild{
								layout.Flexed(1, c.title(filepath.Base(path), 14, c.colors.ink)),
							}
							if floating {
								titleParts = append(titleParts, layout.Rigid(func(g ctx) dim {
									return layout.Inset{Left: 8}.Layout(g, surface(c.colors.primary, 0, 10,
										padding(7, 2, c.title(fmt.Sprintf("#%d", m.dragTo+1), 11, c.colors.primaryInk))))
								}))
							} else {
								if activeTask != nil && activeTask.badge != "" {
									titleParts = append(titleParts, layout.Rigid(func(g ctx) dim {
										return layout.Inset{Left: 8}.Layout(g, surface(c.colors.canvas, c.colors.modified, 10,
											padding(7, 2, c.title(activeTask.badge, 11, c.colors.modified))))
									}))
								}
								if isCurrent {
									if activeBranch != "" {
										titleParts = append(titleParts, layout.Rigid(func(g ctx) dim {
											return layout.Inset{Left: 8}.Layout(g, func(g ctx) dim {
												return horizontal.Layout(g,
													layout.Rigid(glyph(branchIcon, 13, c.colors.muted)),
													layout.Rigid(func(g ctx) dim {
														return layout.Inset{Left: 3}.Layout(g, c.label(activeBranch, 12, c.colors.muted))
													}))
											})
										}))
									}
									titleParts = append(titleParts, layout.Rigid(func(g ctx) dim {
										return layout.Inset{Left: 8}.Layout(g, surface(c.colors.primary, 0, 10,
											padding(7, 2, c.title("Current", 11, c.colors.primaryInk))))
									}))
								}
							}
							return vertical.Layout(g,
								layout.Rigid(func(g ctx) dim { return horizontal.Layout(g, titleParts...) }),
								layout.Rigid(func(g ctx) dim {
									return layout.Inset{Top: 2}.Layout(g, c.label(detail, 12, detailColor))
								}))
						}))
				}))
			}))
		if canReorder {
			parts = append(parts,
				layout.Rigid(func(g ctx) dim {
					return c.repositoryIconButton(&row.up, repoMoveUpIcon, "Move repository up", !m.dragging && idx > 0)(disableIfDragging(g))
				}),
				layout.Rigid(func(g ctx) dim {
					return c.repositoryIconButton(&row.down, repoMoveDnIcon, "Move repository down", !m.dragging && idx < len(m.order)-1)(disableIfDragging(g))
				}))
		}
		parts = append(parts,
			layout.Rigid(func(g ctx) dim { return c.branchButton(&row.locate, "Locate…", !m.dragging)(disableIfDragging(g)) }),
			layout.Rigid(func(g ctx) dim { return c.branchButton(&row.remove, "Remove", !m.dragging)(disableIfDragging(g)) }))
		return horizontal.Layout(g, parts...)
	}

	cardBody := padding(6, 4, rowContent)
	if isCurrent {
		inner := cardBody
		cardBody = func(g ctx) dim {
			return layout.Background{}.Layout(g, func(g ctx) dim {
				insetY := min(g.Dp(5), g.Constraints.Min.Y/4)
				bar := image.Rectangle{
					Min: image.Pt(g.Dp(2), insetY),
					Max: image.Pt(g.Dp(5), max(insetY, g.Constraints.Min.Y-insetY)),
				}
				paint.FillShape(g.Ops, rgb(c.colors.primary), clip.UniformRRect(bar, g.Dp(2)).Op(g.Ops))
				return dim{Size: g.Constraints.Min}
			}, func(g ctx) dim {
				return layout.Inset{Left: 4}.Layout(g, inner)
			})
		}
	}

	card := surface(bg, outline, 6, cardBody)
	if floating {
		inner := card
		card = func(g ctx) dim {
			return layout.Background{}.Layout(g, func(g ctx) dim {
				r := image.Rectangle{Max: g.Constraints.Min}.Add(image.Pt(0, g.Dp(4))).Inset(-2)
				paint.FillShape(g.Ops, rgb(c.colors.shadow), clip.UniformRRect(r, g.Dp(8)).Op(g.Ops))
				return dim{Size: g.Constraints.Min}
			}, inner)
		}
	}

	return layout.Inset{Bottom: 5}.Layout(g, card)
}

func (c *client) repositoryList(g ctx) dim {
	m := &c.library
	if len(m.order) == 0 {
		return padding(4, 8, c.label("No repositories added yet.", 13, c.colors.muted))(g)
	}
	if len(m.rows) != len(m.order) || len(m.slotTops) != len(m.order) {
		m.sync(c.displayedRepositories())
	}
	activeBranch := c.currentRepositoryBranch()
	canReorder := len(m.order) > 1

	listDim := material.List(c.theme, &m.list).Layout(g, len(m.order), func(g ctx, slot int) dim {
		var d dim
		if m.dragging {
			src := draggedSlotSource(slot, m.dragFrom, m.dragTo)
			if src < 0 {
				d = c.repositoryDropSlot(g, m.dragCardHeight, slot+1)
			} else {
				d = c.repositoryCard(g, src, activeBranch, canReorder, false)
			}
		} else {
			d = c.repositoryCard(g, slot, activeBranch, canReorder, false)
		}
		m.slotHeights[slot] = d.Size.Y
		return d
	})

	first := m.list.Position.First
	end := min(len(m.order), first+m.list.Position.Count)
	y := -m.list.Position.Offset
	for slot := first; slot < end; slot++ {
		m.slotTops[slot] = y
		y += m.slotHeights[slot]
	}
	m.visibleFirst = first
	m.visibleEnd = end
	m.listSize = listDim.Size

	if canReorder && g.Enabled() && listDim.Size.X > 0 && listDim.Size.Y > 0 {
		viewport := image.Rectangle{Max: listDim.Size}
		if m.dragging {
			if m.dragFrom >= 0 && m.dragFrom < len(m.order) {
				cardH := m.dragCardHeight
				if cardH <= 0 {
					cardH = g.Dp(58)
				}
				floatY := int(m.dragY - m.dragAnchorY)
				floatY = max(0, min(max(0, listDim.Size.Y-cardH), floatY))
				viewClip := clip.Rect(viewport).Push(g.Ops)
				offset := op.Offset(image.Pt(0, floatY)).Push(g.Ops)
				floatCtx := g
				floatCtx.Constraints = layout.Constraints{
					Min: image.Pt(listDim.Size.X, 0),
					Max: image.Pt(listDim.Size.X, listDim.Size.Y),
				}
				c.repositoryCard(floatCtx, m.dragFrom, activeBranch, canReorder, true)
				offset.Pop()
				viewClip.Pop()
			}
			area := clip.Rect(viewport).Push(g.Ops)
			pointer.CursorGrabbing.Add(g.Ops)
			m.drag.Add(g.Ops)
			area.Pop()
		} else {
			handleWidth := min(g.Dp(38), listDim.Size.X)
			gripBottom := min(listDim.Size.Y, max(0, y-g.Dp(5)))
			rect := image.Rect(0, 0, handleWidth, gripBottom)
			if !rect.Empty() {
				area := clip.Rect(rect).Push(g.Ops)
				pointer.CursorGrab.Add(g.Ops)
				m.drag.Add(g.Ops)
				area.Pop()
			}
		}
	}

	return listDim
}
