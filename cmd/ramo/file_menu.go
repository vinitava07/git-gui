package main

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"ramo/internal/git"
)

type fileMenu struct {
	snapshot                               git.DiscardSnapshot
	checking                               chan git.DiscardSnapshot
	open, confirm                          bool
	file                                   git.File
	position                               image.Point
	pointer                                byte
	stash, discard, cancel, outside, panel widget.Clickable
}

func (c *client) updateFileMenu(g ctx) bool {
	m := &c.fileMenu
	for {
		raw, ok := g.Event(pointer.Filter{Target: &m.pointer, Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := raw.(pointer.Event); ok && e.Buttons.Contain(pointer.ButtonSecondary) {
			m.position = e.Position.Round()
		}
	}
	if m.open {
		select {
		case m.snapshot = <-m.checking:
			m.checking = nil
			if m.snapshot.Err != nil {
				c.notice = "Cannot verify file contents. Discard canceled."
				c.errorDetail = m.snapshot.Err.Error()
				m.open = false
				return true
			}
		default:
		}
		if _, ok := g.Event(key.Filter{Name: key.NameEscape}); ok {
			m.open = false
			return true
		}
		switch {
		case m.outside.Clicked(g) || m.cancel.Clicked(g):
			m.open = false
		case m.stash.Clicked(g) && !m.confirm:
			c.load(m.file.Path, stashFile)
		case m.discard.Clicked(g) && m.file.Code[1] != ' ':
			if m.confirm {
				if m.checking != nil {
					return true
				}
				c.load(m.file.Path, discardFile)
			} else {
				m.confirm = true
				ch := make(chan git.DiscardSnapshot, 1)
				m.checking = ch
				root, name := c.state.Root, m.file.Path
				go func() {
					ch <- git.CaptureDiscard(root, name)
					c.win.Invalidate()
				}()
			}
		}
		return true
	}
	first, end := c.visibleFileRows()
	for row := first; row < end; row++ {
		i := c.fileIndex(row)
		for {
			raw, ok := g.Event(pointer.Filter{Target: &c.items[i].context, Kinds: pointer.Press})
			if !ok {
				break
			}
			if e, ok := raw.(pointer.Event); ok && e.Buttons.Contain(pointer.ButtonSecondary) {
				m.file = c.state.Files[i]
				m.open, m.confirm, m.checking = true, false, nil
				return true
			}
		}
	}
	return false
}

func (c *client) drawFileMenu(g ctx) {
	m := &c.fileMenu
	m.outside.Layout(g, func(g ctx) dim { return dim{Size: g.Constraints.Max} })
	width, height := g.Dp(224), g.Dp(124)
	if m.confirm {
		width, height = g.Dp(340), g.Dp(200)
	}
	x := max(0, min(m.position.X, g.Constraints.Max.X-width-g.Dp(6)))
	y := max(0, min(m.position.Y, g.Constraints.Max.Y-height-g.Dp(6)))
	defer op.Offset(image.Pt(x, y)).Push(g.Ops).Pop()
	g.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, height)}
	m.panel.Layout(g, surface(c.colors.raised, c.colors.border, 6, padding(6, 6, func(g ctx) dim {
		if !m.confirm {
			return vertical.Layout(g,
				layout.Rigid(c.branchButton(&m.stash, "Stash changes", true)),
				layout.Rigid(c.branchButton(&m.discard, "Discard changes…", m.file.Code[1] != ' ')))
		}
		description := "Discard unstaged edits and restore this file from the Git index?"
		if m.file.Code == "??" {
			description = "Permanently delete this untracked file?"
		}
		return vertical.Layout(g,
			layout.Rigid(padding(5, 4, c.title(m.file.Path, 14, c.colors.ink))),
			layout.Rigid(padding(5, 4, material.Label(c.theme, 13, description).Layout)),
			layout.Rigid(func(g ctx) dim {
				return horizontal.Layout(g,
					layout.Rigid(c.branchButton(&m.discard, "Discard", m.checking == nil)),
					layout.Rigid(c.branchButton(&m.cancel, "Cancel", true)))
			}))
	})))
}

func openWorkingFile(root, name string) error {
	path := filepath.FromSlash(name)
	if !filepath.IsLocal(path) {
		return fmt.Errorf("Invalid file path.")
	}
	base, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	absolute, err := filepath.EvalSymlinks(filepath.Join(base, path))
	if err != nil {
		return err
	}
	relative, err := filepath.Rel(base, absolute)
	if err != nil || !filepath.IsLocal(relative) {
		return fmt.Errorf("Cannot open files outside this repository.")
	}
	switch strings.ToLower(filepath.Ext(strings.TrimRight(absolute, ". "))) {
	case ".exe", ".com", ".msi", ".msp", ".bat", ".cmd", ".ps1", ".scr", ".hta", ".vbs", ".wsf", ".lnk", ".url", ".desktop", ".appimage":
		return fmt.Errorf("Open this file in a trusted editor to inspect it.")
	}
	info, err := os.Stat(absolute)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("Select a regular file to open.")
	}
	return openDefault(absolute)
}
