package main

import (
	"net/mail"
	"slices"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"ramo/internal/git"
)

type profileManager struct {
	open                          bool
	profiles                      []git.Identity
	selected                      map[string]git.Identity
	show, close, save, useDefault widget.Clickable
	name, email                   widget.Editor
	rows                          []profileRow
	list                          widget.List
	errorText                     string
}
type profileRow struct{ use, remove widget.Clickable }

func (p *profileManager) current(root string) git.Identity {
	for path, id := range p.selected {
		if sameRepository(path, root) {
			return id
		}
	}
	return git.Identity{}
}

func (p *profileManager) selectProfile(root string, id git.Identity) {
	if p.selected == nil {
		p.selected = make(map[string]git.Identity)
	}
	for path := range p.selected {
		if sameRepository(path, root) {
			delete(p.selected, path)
		}
	}
	if id.Name != "" {
		p.selected[root] = id
	}
}

func (c *client) profileButton(g ctx) dim {
	p := &c.profiles
	id := p.current(c.state.Root)
	label := "Author · Git default"
	if id.Name != "" {
		label = id.Name + " <" + id.Email + ">"
	}
	bg, fg, edge := c.colors.buttonFill, c.colors.ink, c.colors.buttonEdge
	if c.busy || c.state.Root == "" {
		g = g.Disabled()
		bg, fg, edge = c.colors.canvas, c.colors.muted, c.colors.border
	} else if p.show.Hovered() || g.Focused(&p.show) {
		bg = c.colors.selected
	}
	return layout.Inset{Bottom: 6}.Layout(g, func(g ctx) dim {
		g.Constraints.Min.X = g.Constraints.Max.X
		return p.show.Layout(g, surface(bg, edge, 4, padding(8, 5, func(g ctx) dim {
			return horizontal.Layout(g,
				layout.Flexed(1, c.title(label, 13, fg)),
				layout.Rigid(func(g ctx) dim { return layout.Inset{Left: 6}.Layout(g, glyph(downIcon, 17, fg)) }))
		})))
	})
}

func (c *client) updateProfiles(g ctx) bool {
	p := &c.profiles
	if !p.open {
		if !p.show.Clicked(g) || c.busy {
			return false
		}
		p.open = true
		p.errorText = ""
		p.list.Axis = layout.Vertical
		p.email.SingleLine = true
		p.name.SingleLine = true
		p.rows = make([]profileRow, len(p.profiles))
		return true
	}
	if _, esc := g.Event(key.Filter{Name: key.NameEscape}); esc || p.close.Clicked(g) {
		p.open = false
		return true
	}
	choose := func(id git.Identity) {
		p.selectProfile(c.state.Root, id)
		p.open = false
		c.saveSettings()
	}
	if p.useDefault.Clicked(g) {
		choose(git.Identity{})
		return true
	}
	for i := range p.rows {
		id := p.profiles[i]
		if p.rows[i].use.Clicked(g) {
			choose(id)
			return true
		}
		if p.rows[i].remove.Clicked(g) {
			p.profiles = slices.Delete(p.profiles, i, i+1)
			p.rows = make([]profileRow, len(p.profiles))
			for path, v := range p.selected {
				if v == id {
					delete(p.selected, path)
				}
			}
			c.saveSettings()
			return true
		}
	}
	if p.save.Clicked(g) {
		id := git.Identity{Name: strings.TrimSpace(p.name.Text()), Email: strings.TrimSpace(p.email.Text())}
		addr, err := mail.ParseAddress(id.Email)
		if id.Name == "" || strings.ContainsAny(id.Name, "<>\r\n\x00") || err != nil || addr.Address != id.Email {
			p.errorText = "Enter a name and a valid email address."
			return true
		}
		if !slices.Contains(p.profiles, id) {
			p.profiles = append(p.profiles, id)
		}
		p.name.SetText("")
		p.email.SetText("")
		choose(id)
	}
	return true
}

func (c *client) profilePanel(g ctx) dim {
	p := &c.profiles
	active := p.current(c.state.Root)
	field := func(ed *widget.Editor, hint string) layout.FlexChild {
		return layout.Flexed(1, func(g ctx) dim {
			editor := material.Editor(c.theme, ed, hint)
			editor.TextSize = 14
			editor.HintColor = rgb(c.colors.muted)
			g.Constraints.Min.X = g.Constraints.Max.X
			return padding(3, 3, surface(c.colors.canvas, c.colors.buttonEdge, 4, padding(9, 8, editor.Layout)))(g)
		})
	}
	return padding(32, 26, c.box(func(g ctx) dim {
		return vertical.Layout(g,
			layout.Rigid(func(g ctx) dim {
				return horizontal.Layout(g, layout.Flexed(1, c.title("Commit profiles", 19, c.colors.ink)), layout.Rigid(c.branchButton(&p.close, "Close", true)))
			}),
			layout.Rigid(padding(4, 6, c.label("Choose the commit identity for "+c.state.Root, 14, c.colors.muted))),
			layout.Rigid(padding(4, 4, c.label("Profiles are saved locally. Push and pull use your existing Git credentials.", 13, c.colors.muted))),
			layout.Rigid(c.branchButton(&p.useDefault, "Use Git default", active.Name != "")),
			layout.Flexed(1, func(g ctx) dim {
				return material.List(c.theme, &p.list).Layout(g, len(p.rows), func(g ctx, i int) dim {
					id := p.profiles[i]
					title := "Use profile"
					if active == id {
						title = "Selected"
					}
					return horizontal.Layout(g, layout.Flexed(1, padding(6, 6, c.title(id.Name+" <"+id.Email+">", 14, c.colors.ink))),
						layout.Rigid(c.branchButton(&p.rows[i].use, title, active != id)),
						layout.Rigid(c.branchButton(&p.rows[i].remove, "Remove", true)))
				})
			}),
			layout.Rigid(padding(4, 4, c.title("Add a profile", 15, c.colors.ink))),
			layout.Rigid(func(g ctx) dim {
				return horizontal.Layout(g, field(&p.name, "Name or username"), field(&p.email, "Email address"), layout.Rigid(c.branchButton(&p.save, "Save and use", true)))
			}),
			layout.Rigid(c.label(p.errorText, 13, c.colors.removed)))
	}))(g)
}
