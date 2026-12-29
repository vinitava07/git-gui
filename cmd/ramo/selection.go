package main

import (
	"context"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
	"ramo/internal/git"
)

func (c *client) visibleFileRows() (int, int) {
	count := min(len(c.items), len(c.listedFiles()))
	position := c.lists[0].Position
	if position.Count == 0 {
		return 0, count
	}
	return max(0, position.First-1), min(count, position.First+position.Count+1)
}

type fileRow struct {
	box, row widget.Clickable
	context  byte
}
type marks struct {
	checked map[string]bool
	anchor  string
}

func (m *marks) apply(files []git.File, i int, mods key.Modifiers, box bool) {
	if !box && mods&(key.ModCtrl|key.ModShift) == 0 {
		return
	}
	if m.checked == nil {
		m.checked = make(map[string]bool)
	}
	path := files[i].Path
	ctrl := mods&key.ModCtrl != 0
	if mods&key.ModShift != 0 {
		start := 0
		for j, f := range files {
			if f.Path == m.anchor {
				start = j
				break
			}
		}
		if !ctrl {
			clear(m.checked)
		}
		for _, f := range files[min(start, i) : max(start, i)+1] {
			m.checked[f.Path] = true
		}
		return
	}
	m.anchor = path
	if m.checked[path] {
		delete(m.checked, path)
	} else {
		m.checked[path] = true
	}
}

func (m marks) paths(files []git.File) []string {
	var paths []string
	for _, f := range files {
		if m.checked[f.Path] {
			paths = append(paths, f.Path)
		}
	}
	return paths
}

func (m *marks) retain(files []git.File) {
	next := marks{checked: make(map[string]bool)}
	for _, f := range files {
		if m.checked[f.Path] {
			next.checked[f.Path] = true
		}
		if f.Path == m.anchor {
			next.anchor = m.anchor
		}
	}
	*m = next
}

type preview struct {
	id   int
	text string
}

func (c *client) stopPreview() {
	c.generation++
	if c.refresh.cancel != nil {
		c.refresh.cancel()
	}
	if c.cancel != nil {
		c.cancel()
	}
}

// A pending diff must never block the next selection or overwrite a newer diff.
func (c *client) preview(path string) {
	if c.state.Selected == path {
		return
	}
	c.stopPreview()
	c.state.Selected = path
	c.lists[1].Position = layout.Position{}
	c.setLines("Loading…")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	c.cancel = cancel
	go func(id int, s git.Snapshot, v git.View) {
		defer cancel()
		d := preview{id, git.Preview(ctx, s, v)}
		select {
		case c.previews <- d:
			c.win.Invalidate()
		case <-ctx.Done():
		}
	}(c.generation, c.state, c.view)
}

func (m *marks) selectAll(files []git.File) {
	m.checked = make(map[string]bool, len(files))
	for _, file := range files {
		m.checked[file.Path] = true
	}
}

func (m *marks) selectStageable(s git.Snapshot, view git.View) {
	m.checked = make(map[string]bool, len(s.Files))
	for _, file := range s.Files {
		if view == git.Changes && s.LocalEditsOnly(file.Path) {
			continue
		}
		m.checked[file.Path] = true
	}
	m.anchor = ""
}

func (m *marks) sync(s git.Snapshot, view git.View) {
	if view != git.Changes && view != git.Staged {
		m.retain(s.Files)
		return
	}
	if len(s.Files) == 0 {
		*m = marks{}
		return
	}
	if m.checked == nil {
		m.selectStageable(s, view)
		return
	}
	m.retain(s.Files)
	if view == git.Changes {
		for path := range m.checked {
			if s.LocalEditsOnly(path) {
				delete(m.checked, path)
			}
		}
	}
}

func (c *client) selectionTools(g ctx) dim {
	n, total := c.checkedCount(), len(c.stageableFiles())
	if total == 0 {
		return dim{}
	}
	icon, fg := c.theme.Icon.CheckBoxUnchecked, uint32(c.colors.muted)
	if n > 0 {
		icon, fg = partialIcon, c.colors.ink
	}
	if n == total {
		icon = c.theme.Icon.CheckBoxChecked
	}
	return layout.Inset{Bottom: 4}.Layout(g, func(g ctx) dim {
		return c.buttons[selectAll].Layout(g, func(g ctx) dim {
			return horizontal.Layout(g, layout.Rigid(func(g ctx) dim {
				return layout.Inset{Left: 4, Right: 10, Top: 7, Bottom: 7}.Layout(g, glyph(icon, 18, fg))
			}), layout.Rigid(c.title("Select all", 13, c.colors.ink)))
		})
	})
}
