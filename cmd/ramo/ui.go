package main

import (
	"fmt"
	"image"
	"image/color"
	"ramo/internal/git"
	"strings"
	"unicode"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type ctx = layout.Context
type dim = layout.Dimensions

func rgb(v uint32) color.NRGBA { return color.NRGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255} }
func (c *client) label(s string, size unit.Sp, fg uint32) layout.Widget {
	return func(g ctx) dim {
		l := material.Label(c.theme, size, s)
		l.Color = rgb(fg)
		l.MaxLines = 1
		return l.Layout(g)
	}
}
func background(g ctx, col uint32) {
	paint.FillShape(g.Ops, rgb(col), clip.UniformRRect(image.Rectangle{Max: g.Constraints.Max}, g.Dp(2)).Op(g.Ops))
}

func (c *client) sidebar(g ctx) dim {
	s := c.state
	action, title := "Stage", "Changed files"
	if c.view == git.Staged {
		action, title = "Unstage", "Staged files"
	}
	commitLabel := fmt.Sprintf("Commit staged (%d)", s.StagedCount)
	if s.StagedCount == 0 {
		commitLabel = "No staged changes"
	}
	return c.commitFormSplit.layout(g, c.colors, layout.Vertical, .60, 185, 160,
		c.box(func(g ctx) dim {
			return vertical.Layout(g,
				layout.Rigid(func(g ctx) dim {
					return layout.Inset{Left: 4, Right: 4, Bottom: 4}.Layout(g, func(g ctx) dim {
						return horizontal.Layout(g, layout.Flexed(1, c.title(title, 15, c.colors.ink)), layout.Rigid(c.label(fmt.Sprintf("%d selected", c.checkedCount()), 12, c.colors.muted)))
					})
				}),
				layout.Rigid(c.filterBar), layout.Rigid(c.statusFilters),
				layout.Flexed(1, func(g ctx) dim {
					if len(s.Files) == 0 {
						return layout.Center.Layout(g, c.label("No files in this view", 14, c.colors.muted))
					}
					files := c.listedFiles()
					if len(files) == 0 {
						return layout.Center.Layout(g, c.label("No matching files", 14, c.colors.muted))
					}
					return material.List(c.theme, &c.lists[0]).Layout(g, len(files), func(g ctx, row int) dim { return c.file(g, c.fileIndex(row)) })
				}), layout.Rigid(func(g ctx) dim {
					buttons := []layout.FlexChild{c.button(toggle, fmt.Sprintf("%s selected (%d)", action, c.checkedCount()))}
					if c.view == git.Changes {
						enabled := !c.busy && s.ChangedCount > 0
						buttons = append(buttons, layout.Rigid(func(g ctx) dim {
							return layout.Inset{Top: 6}.Layout(g, func(g ctx) dim {
								return horizontal.Layout(g,
									layout.Flexed(1, c.sidebarButton(&c.integration.stashAll, "Stash all changes", enabled)),
									layout.Rigid(layout.Spacer{Width: 6}.Layout),
									layout.Flexed(1, c.sidebarButton(&c.integration.discardAll, "Discard all…", enabled)))
							})
						}))
					}
					return vertical.Layout(g, buttons...)
				}))
		}),
		c.box(func(g ctx) dim {
			return vertical.Layout(g, layout.Rigid(c.profileButton),
				layout.Rigid(c.label("Includes every staged file", 12, c.colors.muted)),
				layout.Flexed(1, func(g ctx) dim {
					g.Constraints.Min = g.Constraints.Max
					for {
						raw, ok := g.Event(key.Filter{Focus: &c.message, Name: key.NameDeleteBackward, Required: key.ModCtrl})
						if !ok {
							break
						}
						if event, ok := raw.(key.Event); ok && event.State == key.Press {
							c.deletePreviousCommitWord()
						}
					}
					ed := material.Editor(c.theme, &c.message, "Describe your changes")
					ed.TextSize = 14
					ed.HintColor = rgb(c.colors.muted)
					edge := uint32(c.colors.border)
					if g.Focused(&c.message) {
						edge = c.colors.ink
					}
					return padding(0, 6, surface(c.colors.canvas, edge, 3, padding(8, 8, ed.Layout)))(g)
				}), c.button(commit, commitLabel))
		}))
}

func (c *client) sidebarButton(button *widget.Clickable, title string, enabled bool) layout.Widget {
	return func(g ctx) dim {
		bg, fg, edge := c.colors.buttonFill, c.colors.ink, c.colors.buttonEdge
		if !enabled {
			g = g.Disabled()
			bg, fg, edge = c.colors.canvas, c.colors.muted, c.colors.border
		} else if button.Hovered() {
			bg = c.colors.selected
		}
		g.Constraints.Min.X = g.Constraints.Max.X
		return button.Layout(g, surface(bg, edge, 4, padding(8, 7, func(g ctx) dim {
			return layout.Center.Layout(g, c.title(title, 13, fg))
		})))
	}
}

func (c *client) deletePreviousCommitWord() {
	start, end := c.message.Selection()
	if start != end {
		c.message.Insert("")
		return
	}
	if start == 0 {
		return
	}
	runes := []rune(c.message.Text())
	if start > len(runes) {
		start = len(runes)
	}
	for start > 0 && unicode.IsSpace(runes[start-1]) {
		start--
	}
	for start > 0 && !unicode.IsSpace(runes[start-1]) {
		start--
	}
	c.message.SetCaret(start, end)
	c.message.Insert("")
}

func (c *client) diffHeader(g ctx) dim {
	if c.state.Selected == "" {
		return dim{}
	}
	mode := "Side by side"
	if c.split {
		mode = "Unified"
	}
	return layout.Inset{Bottom: 14}.Layout(g, func(g ctx) dim {
		return horizontal.Layout(g, layout.Rigid(glyph(fileIcon, 19, c.colors.muted)),
			layout.Flexed(1, c.title("  "+c.state.Selected, 15, c.colors.ink)),
			layout.Rigid(padding(5, 0, c.title(fmt.Sprintf("+%d", c.added), 13, c.colors.added))),
			layout.Rigid(padding(5, 0, c.title(fmt.Sprintf("−%d", c.removed), 13, c.colors.removed))),
			c.button(changeLayout, mode))
	})
}
func (c *client) file(g ctx, j int) dim {
	f := c.state.Files[j]
	item := &c.items[j]
	checked := c.marks.checked[f.Path]
	g.Constraints.Min.X = g.Constraints.Max.X
	g.Constraints.Min.Y = g.Dp(38)
	g.Constraints.Max.Y = g.Dp(38)
	if f.Path == c.state.Selected {
		background(g, c.colors.selected)
	} else if item.row.Hovered() || item.box.Hovered() {
		background(g, c.colors.raised)
	} else if checked {
		background(g, c.colors.checked)
	}
	row := layout.Flex{Alignment: layout.Middle}.Layout(g,
		layout.Rigid(func(g ctx) dim {
			if c.view == git.Changes && c.state.LocalEditsOnly(f.Path) {
				return padding(10, 0, glyph(branchIcon, 18, c.colors.muted))(g)
			}
			return item.box.Layout(g, func(g ctx) dim {
				return layout.UniformInset(10).Layout(g, func(g ctx) dim {
					icon, fg := c.theme.Icon.CheckBoxUnchecked, uint32(c.colors.muted)
					if checked {
						icon, fg = c.theme.Icon.CheckBoxChecked, c.colors.ink
					}
					g.Constraints.Min.X = g.Dp(18)
					g.Constraints.Max.X = g.Dp(18)
					return icon.Layout(g, rgb(fg))
				})
			})
		}),
		layout.Flexed(1, func(g ctx) dim {
			return item.row.Layout(g, func(g ctx) dim {
				g.Constraints.Min.Y = g.Dp(38)
				fg := uint32(c.colors.modified)
				if strings.ContainsAny(f.Code, "A?") {
					fg = c.colors.added
				} else if strings.Contains(f.Code, "D") {
					fg = c.colors.removed
				}
				return layout.Inset{Right: 8}.Layout(g, func(g ctx) dim {
					g.Constraints.Min.Y = 0
					return layout.W.Layout(g, func(g ctx) dim {
						label := fileStatusLabel(f.Code)
						if c.view == git.Changes && c.state.ModuleEdits(f.Path) {
							label = "Local edits"
							if c.state.ModulePointer(f.Path) {
								label = "Commit + edits"
							}
						}
						return horizontal.Layout(g, layout.Rigid(glyph(fileIcon, 16, c.colors.muted)),
							layout.Flexed(1, c.label("  "+f.Path, 14, c.colors.ink)),
							layout.Rigid(c.title(label, 12, fg)))
					})
				})
			})
		}))
	if g.Enabled() {
		defer clip.Rect{Max: row.Size}.Push(g.Ops).Pop()
		pass := pointer.PassOp{}.Push(g.Ops)
		event.Op(g.Ops, &item.context)
		pass.Pop()
	}
	return row
}

func fileStatusLabel(code string) string {
	if strings.TrimSpace(code) == "??" {
		return "N"
	}
	return strings.TrimSpace(code)
}

func (c *client) diff(g ctx) dim {
	if c.view != git.Conflicts && c.split && (c.state.Selected != "" || revisionTab(c.view) && c.revisions.data.file != "") {
		return c.sideBySide(g)
	}
	return material.List(c.theme, &c.lists[1]).Layout(g, len(c.lines), func(g ctx, j int) dim {
		if len(c.numbers) == 0 || c.numbers[j] == (numbers{}) {
			return c.diffLine(g, c.lines[j])
		}
		n := c.numbers[j]
		return layout.Flex{Alignment: layout.Start}.Layout(g, c.gutter(n.before), c.gutter(n.after), layout.Flexed(1, func(g ctx) dim { return c.diffLine(g, c.lines[j]) }))
	})
}
func (c *client) diffLine(g ctx, s string) dim {
	fg := uint32(c.colors.ink)
	bg := uint32(c.colors.panel)
	switch {
	case strings.HasPrefix(s, "+"):
		fg = c.colors.added
		bg = c.colors.addBG
	case strings.HasPrefix(s, "-"):
		fg = c.colors.removed
		bg = c.colors.removeBG
	case strings.HasPrefix(s, "@@"), strings.HasPrefix(s, "diff --git"):
		fg = c.colors.hunk
		bg = c.colors.raised
	}
	return layout.Background{}.Layout(g, func(g ctx) dim {
		// The list's maximum height is unbounded. Fit the background to the measured label.
		g.Constraints.Max = g.Constraints.Min
		paint.FillShape(g.Ops, rgb(bg), clip.Rect{Max: g.Constraints.Min}.Op())
		return dim{Size: g.Constraints.Min}
	}, func(g ctx) dim {
		g.Constraints.Min.X = g.Constraints.Max.X
		l := material.Label(c.theme, 14, strings.ReplaceAll(s, "\t", "    "))
		l.Font.Typeface = "Consolas, DejaVu Sans Mono, monospace"
		l.Color = rgb(fg)
		return layout.Inset{Left: 10, Top: 5, Bottom: 5}.Layout(g, l.Layout)
	})
}
func (c *client) draw(g ctx) {
	c.colors = darkPalette
	if c.light {
		c.colors = lightPalette
	}
	paint.Fill(g.Ops, rgb(c.colors.canvas))
	c.theme.Bg = rgb(c.colors.panel)
	c.theme.ContrastFg = rgb(c.colors.panel)
	c.theme.Fg = rgb(c.colors.ink)
	c.theme.ContrastBg = rgb(c.colors.ink)
	if c.profiles.open {
		c.profilePanel(g)
		return
	}
	padding(0, 8, func(g ctx) dim {
		return vertical.Layout(g, layout.Rigid(func(g ctx) dim { d := c.top(g); c.browser.y = g.Dp(8) + d.Size.Y; return d }), layout.Rigid(func(g ctx) dim { d := c.tabs(g); c.browser.y += d.Size.Y; return d }),
			layout.Rigid(c.activityBar), layout.Rigid(c.integrationBar),
			layout.Flexed(1, func(g ctx) dim {
				if c.view == git.ActionsView {
					return c.actionsPanel(g)
				}
				if c.view == git.Conflicts {
					return c.conflictPanel(g)
				}
				if c.view == git.SubmoduleView {
					return c.submodulePanel(g)
				}
				if revisionTab(c.view) {
					return c.revisionPanel(g)
				}
				return c.changesSplit.layout(g, c.colors, layout.Horizontal, .32, 215, 295, c.sidebar, c.box(func(g ctx) dim {
					return vertical.Layout(g, layout.Rigid(c.diffHeader), layout.Flexed(1, c.diff))
				}))
			}))
	})(g)
	if commitTab(c.view) && !c.busy && !c.library.open && !c.browser.open && !c.publish.open && c.integration.prompt == "" {
		c.drawCommitMenu(g)
	}
	if !c.busy && c.publish.open {
		c.drawPublish(g)
	}
	if c.library.open {
		c.drawRepositories(g)
	}
	if c.browser.open {
		c.branchMenu(g)
	}
	if !c.busy && !c.library.open && !c.browser.open && len(c.items) > 0 {
		c.drawFilePath(g)
		if c.fileMenu.open {
			c.drawFileMenu(g)
		}
		area := clip.Rect{Max: g.Constraints.Max}.Push(g.Ops)
		pass := pointer.PassOp{}.Push(g.Ops)
		event.Op(g.Ops, &c.fileMenu.pointer)
		pass.Pop()
		area.Pop()
	}
}
