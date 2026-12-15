package main

import (
	"context"
	"image"
	"path/filepath"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"ramo/internal/git"
)

type repositoryRow struct{ open, locate, remove widget.Clickable }

type repositoryMenu struct {
	open, cloning                      bool
	rows                               []repositoryRow
	unavailable                        map[string]bool
	outside, panel, add, clone, cancel widget.Clickable
	list                               widget.List
	url                                widget.Editor
	err                                string
}

func (m *repositoryMenu) show(paths []string) {
	m.open = true
	m.rows = make([]repositoryRow, len(paths))
	m.list.Axis = layout.Vertical
}
func (m *repositoryMenu) close() { m.open = false; m.cloning = false; m.err = ""; m.url.SetText("") }

func (m *repositoryMenu) report(path string, err error) {
	m.err = err.Error()
	if path != "" {
		if m.unavailable == nil {
			m.unavailable = make(map[string]bool)
		}
		m.unavailable[path] = true
	}
}

// A saved path is validated before replacing the active repository. An empty
// path opens the folder picker, either to add a repository or to locate it.
func (c *client) openRepository(path, previous string) {
	if c.busy {
		return
	}
	c.busy = true
	c.activity = "Opening repository…"
	c.notice = ""
	c.remoteOutcome = outcomeNeutral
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
	if c.busy {
		return
	}
	c.busy = true
	c.activity = "Cloning repository…"
	c.notice = ""
	c.remoteOutcome = outcomeNeutral
	c.library.err = ""
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	c.stopPreview()
	c.operationCancel = cancel
	owner := c.owner
	go func() {
		defer cancel()
		parent, err := choose(owner)
		var path string
		if err == nil && parent != "" {
			path, err = git.Clone(ctx, remote, parent)
		}
		c.picked <- selection{path: path, err: err}
		c.win.Invalidate()
	}()
}

func (c *client) updateRepositories(g ctx) bool {
	m := &c.library
	if !m.open {
		return false
	}
	if m.outside.Clicked(g) {
		m.close()
		return true
	}
	if _, ok := g.Event(key.Filter{Name: key.NameEscape}); ok {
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
	for i := range m.rows {
		row, path := &m.rows[i], c.repositories[i]
		switch {
		case row.open.Clicked(g):
			c.openRepository(path, path)
		case row.locate.Clicked(g):
			c.openRepository("", path)
		case row.remove.Clicked(g):
			c.removeRepository(path)
			delete(m.unavailable, path)
			m.err = ""
			m.show(c.repositories)
		default:
			continue
		}
		return true
	}
	return true
}

func (c *client) drawRepositories(g ctx) {
	m := &c.library
	m.outside.Layout(g, func(g ctx) dim { return dim{Size: g.Constraints.Max} })
	width := min(g.Dp(560), g.Constraints.Max.X-g.Dp(24))
	height := min(g.Dp(430), g.Constraints.Max.Y-g.Dp(80))
	if width <= 0 || height <= 0 {
		return
	}
	offset := op.Offset(image.Pt(g.Constraints.Max.X-width-g.Dp(12), g.Dp(56))).Push(g.Ops)
	defer offset.Pop()
	g.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, height)}
	m.panel.Layout(g, surface(c.colors.raised, c.colors.border, 8, padding(10, 10, c.repositoryContents)))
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
	return vertical.Layout(g, layout.Rigid(func(g ctx) dim {
		return horizontal.Layout(g, layout.Flexed(1, c.title("Repositories", 15, c.colors.ink)),
			layout.Rigid(c.branchButton(&m.add, "Add local…", true)),
			layout.Rigid(c.branchButton(&m.clone, "Clone…", true)))
	}), layout.Rigid(c.repositoryError), layout.Rigid(c.repositoryList))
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

func (c *client) repositoryList(g ctx) dim {
	m := &c.library
	if len(c.repositories) == 0 {
		return padding(4, 8, c.label("No repositories added yet.", 13, c.colors.muted))(g)
	}
	return material.List(c.theme, &m.list).Layout(g, len(c.repositories), func(g ctx, i int) dim {
		path, row := c.repositories[i], &m.rows[i]
		bg, detail := c.colors.raised, path
		if sameRepository(path, c.state.Root) {
			bg = c.colors.selected
		}
		if m.unavailable[path] {
			detail = "Unavailable · " + path
		}
		return surface(bg, 0, 4, padding(4, 3, func(g ctx) dim {
			return horizontal.Layout(g, layout.Flexed(1, func(g ctx) dim {
				return row.open.Layout(g, padding(4, 5, func(g ctx) dim {
					return vertical.Layout(g, layout.Rigid(c.title(filepath.Base(path), 14, c.colors.ink)),
						layout.Rigid(c.label(detail, 12, c.colors.muted)))
				}))
			}), layout.Rigid(c.branchButton(&row.locate, "Locate…", true)),
				layout.Rigid(c.branchButton(&row.remove, "Remove", true)))
		}))(g)
	})
}
