package main

import (
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"ramo/internal/git"
)

var filterNames = [...]string{"All", "New", "Modified", "Deleted"}

type fileSearch struct {
	status  int
	view    git.View
	filters [4]widget.Clickable
	input   widget.Editor
	clear   widget.Clickable
	query   string
	source  []git.File
	matches []git.File
	indices []int
}

func (s *fileSearch) active() bool { return s.query != "" || s.status != 0 }

func (s *fileSearch) matchesStatus(f git.File, view git.View) bool {
	if s.status == 0 {
		return true
	}
	code := f.Code[1]
	if view == git.Staged {
		code = f.Code[0]
	}
	switch s.status {
	case 1:
		return code == '?' || code == 'A'
	case 2:
		return code == 'M' || code == 'T'
	case 3:
		return code == 'D'
	}
	return false
}

func (c *client) filterBar(g ctx) dim {
	return horizontal.Layout(g, layout.Rigid(c.selectionTools), layout.Flexed(1, func(g ctx) dim {
		return layout.Inset{Left: 12}.Layout(g, c.searchBox)
	}))
}

func (c *client) statusFilters(g ctx) dim {
	s := &c.search
	var buttons []layout.FlexChild
	for i, label := range filterNames {
		buttons = append(buttons, layout.Flexed(float32(len(label)+2), func(g ctx) dim {
			bg, fg := c.colors.canvas, c.colors.muted
			if s.status == i || s.filters[i].Hovered() {
				bg, fg = c.colors.selected, c.colors.ink
			}
			return s.filters[i].Layout(g, surface(bg, 0, 3, padding(1, 4, func(g ctx) dim { return layout.Center.Layout(g, c.title(label, 12, fg)) })))
		}))
	}
	return layout.Inset{Bottom: 5}.Layout(g, func(g ctx) dim { return horizontal.Layout(g, buttons...) })
}

func (c *client) listedFiles() []git.File {
	s := &c.search
	files := c.state.Files
	if !s.active() || c.view != git.Changes && c.view != git.Staged {
		return files
	}
	if len(files) == 0 {
		return nil
	}
	if s.view != c.view || len(s.source) != len(files) || &s.source[0] != &files[0] {
		s.view = c.view
		s.source = files
		s.matches = nil
		s.indices = nil
		for i, f := range files {
			if s.matchesStatus(f, c.view) && strings.Contains(strings.ToLower(f.Path), s.query) {
				s.matches = append(s.matches, f)
				s.indices = append(s.indices, i)
			}
		}
	}
	return s.matches
}

func (c *client) fileIndex(row int) int {
	if c.search.active() && (c.view == git.Changes || c.view == git.Staged) {
		return c.search.indices[row]
	}
	return row
}

func (c *client) stageableFiles() []git.File {
	files := c.listedFiles()
	if c.view != git.Changes {
		return files
	}
	for i, f := range files {
		if c.state.LocalEditsOnly(f.Path) {
			out := append([]git.File(nil), files[:i]...)
			for _, next := range files[i+1:] {
				if !c.state.LocalEditsOnly(next.Path) {
					out = append(out, next)
				}
			}
			return out
		}
	}
	return files
}

func (c *client) checkedCount() int {
	if !c.search.active() && c.view != git.Changes {
		return len(c.marks.checked)
	}
	n := 0
	for _, f := range c.stageableFiles() {
		if c.marks.checked[f.Path] {
			n++
		}
	}
	return n
}

func (c *client) toggleListed() {
	files := c.stageableFiles()
	all := len(files) == c.checkedCount()
	if c.marks.checked == nil {
		c.marks.checked = make(map[string]bool)
	}
	for _, f := range files {
		if all {
			delete(c.marks.checked, f.Path)
		} else {
			c.marks.checked[f.Path] = true
		}
	}
	c.marks.anchor = ""
}

func (c *client) updateSearch(g ctx) {
	s := &c.search
	for {
		if _, ok := s.input.Update(g); !ok {
			break
		}
	}
	_, esc := g.Event(key.Filter{Focus: &s.input, Name: key.NameEscape})
	if esc || s.clear.Clicked(g) {
		s.input.SetText("")
	}
	query := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s.input.Text()), "\\", "/"))
	status := s.status
	for i := range s.filters {
		if s.filters[i].Clicked(g) {
			status = i
		}
	}
	if query == s.query && status == s.status {
		return
	}
	s.status = status
	s.query = query
	s.source = nil
	s.matches = nil
	s.indices = nil
	c.lists[0].Position = layout.Position{}
}

func (c *client) searchBox(g ctx) dim {
	s := &c.search
	s.input.SingleLine = true
	edge := c.colors.border
	if g.Focused(&s.input) {
		edge = c.colors.primary
	}
	return layout.Inset{Bottom: 4}.Layout(g, surface(c.colors.canvas, edge, 4, padding(6, 4, func(g ctx) dim {
		return horizontal.Layout(g, layout.Flexed(1, func(g ctx) dim {
			ed := material.Editor(c.theme, &s.input, "Search files")
			ed.TextSize = 13
			ed.HintColor = rgb(c.colors.muted)
			return ed.Layout(g)
		}), layout.Rigid(func(g ctx) dim {
			if s.input.Len() == 0 {
				return dim{}
			}
			return s.clear.Layout(g, glyph(dismissIcon, 16, c.colors.muted))
		}))
	})))
}
