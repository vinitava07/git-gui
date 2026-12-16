package main

import (
	"fmt"
	"image"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

func isRemoteAction(action action) bool {
	return action == fetchRemote || action == syncAfterSwitch || action == syncAfterStashSwitch || action == pullRemote || action == pushRemote || action == publishRemote
}

type publishMenu struct {
	open           bool
	remote         string
	remotes        []string
	choices        []widget.Clickable
	outside, panel widget.Clickable
	list           widget.List
}

func (m *publishMenu) show(remotes []string) {
	m.open = true
	m.remotes = remotes
	m.choices = make([]widget.Clickable, len(remotes))
	m.list = widget.List{}
	m.list.Axis = layout.Vertical
}

func (c *client) canPush() bool {
	if c.status.Operation != "" || c.status.Conflicts > 0 || c.state.Root == "" || c.status.Initial || c.remote.Branch == "" || len(c.remote.Remotes) == 0 {
		return false
	}
	return c.remote.Upstream == "" || (c.status.Ahead > 0 && c.status.Behind == 0)
}

func (c *client) pushLabel() string {
	if c.remote.Branch == "" || c.status.Initial || len(c.remote.Remotes) == 0 {
		return "Push"
	}
	if c.remote.Upstream == "" {
		return "Publish…"
	}
	if c.status.Ahead > 0 && c.status.Behind > 0 {
		return fmt.Sprintf("Diverged ↑%d ↓%d", c.status.Ahead, c.status.Behind)
	}
	if c.status.Ahead > 0 {
		return fmt.Sprintf("Push (%d)", c.status.Ahead)
	}
	if c.status.Behind > 0 {
		return fmt.Sprintf("Behind by %d", c.status.Behind)
	}
	return "Up to date"
}

func (c *client) updatePublish(g ctx) bool {
	m := &c.publish
	if !m.open {
		return false
	}
	if m.outside.Clicked(g) {
		m.open = false
		return true
	}
	if _, ok := g.Event(key.Filter{Name: key.NameEscape}); ok {
		m.open = false
		return true
	}
	for i := range m.choices {
		if m.choices[i].Clicked(g) {
			m.remote = m.remotes[i]
			m.open = false
			c.load(c.state.Selected, publishRemote)
			return true
		}
	}
	return true
}

func (c *client) drawPublish(g ctx) {
	m := &c.publish
	m.outside.Layout(g, func(g ctx) dim { return dim{Size: g.Constraints.Max} })
	width := g.Dp(300)
	offset := op.Offset(image.Pt(max(0, g.Constraints.Max.X-width-g.Dp(12)), g.Dp(56))).Push(g.Ops)
	defer offset.Pop()
	g.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, g.Dp(300))}
	m.panel.Layout(g, surface(c.colors.raised, c.colors.border, 8, padding(8, 8, func(g ctx) dim {
		return vertical.Layout(g, layout.Rigid(padding(4, 4, c.title("Publish "+c.remote.Branch+" to", 14, c.colors.ink))),
			layout.Rigid(func(g ctx) dim {
				return material.List(c.theme, &m.list).Layout(g, len(m.remotes), func(g ctx, i int) dim {
					return c.branchButton(&m.choices[i], m.remotes[i], true)(g)
				})
			}))
	})))
}
