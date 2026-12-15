package main

import (
	"fmt"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"
	"image"
	"image/color"
	"ramo/internal/git"
	"strings"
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
func (c *client) button(i int, s string) layout.FlexChild {
	return layout.Rigid(func(g ctx) dim {
		b := material.Button(c.theme, &c.buttons[i], s)
		b.TextSize = 14
		b.CornerRadius = 6
		b.Background = rgb(0x273449)
		if i == commit && !c.canCommit() {
			g = g.Disabled()
		}
		if i == 0 || i == commit || i == toggle {
			b.Background = rgb(0x137660)
		}
		if i == int(c.view)+2 {
			b.Background = rgb(0x325ebe)
		}
		return layout.Inset{Left: 7}.Layout(g, b.Layout)
	})
}
func background(g ctx, col uint32) {
	paint.FillShape(g.Ops, rgb(col), clip.UniformRRect(image.Rectangle{Max: g.Constraints.Max}, 7).Op(g.Ops))
}
func box(w layout.Widget) layout.Widget {
	return func(g ctx) dim {
		return layout.UniformInset(4).Layout(g, func(g ctx) dim { background(g, 0x18212e); return layout.UniformInset(12).Layout(g, w) })
	}
}
func (c *client) file(g ctx, j int) dim {
	f := c.state.Files[j]
	return c.items[j].Layout(g, func(g ctx) dim {
		g.Constraints.Min.X = g.Constraints.Max.X
		g.Constraints.Min.Y = g.Dp(38)
		g.Constraints.Max.Y = g.Dp(38)
		if f.Path == c.state.Selected {
			background(g, 0x234876)
		} else if c.items[j].Hovered() {
			background(g, 0x273449)
		}
		fg := uint32(0xffc078)
		if strings.ContainsAny(f.Code, "A?") {
			fg = 0x63e6af
		} else if strings.Contains(f.Code, "D") {
			fg = 0xff929d
		}
		return layout.Inset{Left: 10}.Layout(g, func(g ctx) dim {
			return layout.Flex{Alignment: layout.Middle}.Layout(g,
				layout.Rigid(c.label(strings.TrimSpace(f.Code)+"    ", 13, fg)),
				layout.Flexed(1, c.label(f.Path, 14, 0xe4ebf8)))
		})
	})
}
func (c *client) sidebar(g ctx) dim {
	s := c.state
	return layout.Flex{Axis: layout.Vertical}.Layout(g,
		layout.Flexed(1, box(func(g ctx) dim {
			if len(s.Files) == 0 {
				return c.label("No files in this view", 14, 0xa9b6cb)(g)
			}
			return material.List(c.theme, &c.lists[0]).Layout(g, len(s.Files), c.file)
		})),
		layout.Rigid(func(g ctx) dim {
			return layout.UniformInset(10).Layout(g, func(g ctx) dim {
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.Start}.Layout(g,
					layout.Rigid(c.label("COMMIT MESSAGE", 12, 0x99acc8)),
					layout.Rigid(func(g ctx) dim {
						return layout.Inset{Top: 10, Bottom: 10}.Layout(g, func(g ctx) dim {
							g.Constraints.Min.X = g.Constraints.Max.X
							g.Constraints.Min.Y = g.Dp(44)
							background(g, 0x243247)
							ed := material.Editor(c.theme, &c.message, "Describe the changes")
							ed.TextSize = 14
							ed.HintColor = rgb(0xa9b6cb)
							return layout.UniformInset(10).Layout(g, ed.Layout)
						})
					}),
					c.button(commit, fmt.Sprintf("Commit staged (%d)", s.StagedCount)))
			})
		}))
}
func (c *client) diff(g ctx) dim {
	return material.List(c.theme, &c.lists[1]).Layout(g, len(c.lines), func(g ctx, j int) dim {
		s := c.lines[j]
		fg := uint32(0xdce4f0)
		bg := uint32(0x18212e)
		switch {
		case strings.HasPrefix(s, "+"):
			fg = 0x89ebbb
			bg = 0x13382f
		case strings.HasPrefix(s, "-"):
			fg = 0xffadb2
			bg = 0x412631
		case strings.HasPrefix(s, "@@"), strings.HasPrefix(s, "diff --git"):
			fg = 0x8fb6ff
			bg = 0x1c304a
		}
		return layout.Background{}.Layout(g, func(g ctx) dim { background(g, bg); return dim{Size: g.Constraints.Max} }, func(g ctx) dim {
			g.Constraints.Min.X = g.Constraints.Max.X
			l := material.Label(c.theme, 14, strings.ReplaceAll(s, "\t", "    "))
			l.Font.Typeface = "Consolas, DejaVu Sans Mono, monospace"
			l.Color = rgb(fg)
			return layout.Inset{Left: 8, Top: 3, Bottom: 3}.Layout(g, l.Layout)
		})
	})
}
func (c *client) draw(g ctx) {
	paint.Fill(g.Ops, rgb(0x0e1520))
	if c.busy {
		g = g.Disabled()
	}
	c.theme.Fg = rgb(0xe2ebfc)
	s := c.state
	row := layout.Flex{Alignment: layout.Middle}
	notice := c.notice
	if c.busy {
		notice = "Working…"
	}
	layout.UniformInset(16).Layout(g, func(g ctx) dim {
		return layout.Flex{Axis: layout.Vertical}.Layout(g,
			layout.Rigid(func(g ctx) dim {
				return row.Layout(g,
					layout.Rigid(c.label("RAMO    ", 21, 0x63e6af)),
					layout.Flexed(1, c.label(c.dir, 14, 0xb1c2da)),
					c.button(0, "Open repository…"), c.button(1, "Refresh"))
			}),
			layout.Rigid(func(g ctx) dim {
				return layout.Inset{Top: 14, Bottom: 10}.Layout(g, func(g ctx) dim {
					return row.Layout(g, layout.Flexed(1, c.label(s.Branch, 16, 0xe2ebfc)), layout.Rigid(c.label(notice, 13, 0x63e6af)), c.button(2, fmt.Sprintf("Changes  %d", s.ChangedCount)), c.button(3, fmt.Sprintf("Staged  %d", s.StagedCount)), c.button(4, "History"))
				})
			}),
			layout.Flexed(1, func(g ctx) dim {
				if c.view == git.History {
					return box(c.diff)(g)
				}
				return row.Layout(g, layout.Flexed(.32, c.sidebar), layout.Flexed(.68, box(func(g ctx) dim {
					return layout.Flex{Axis: layout.Vertical}.Layout(g,
						layout.Rigid(func(g ctx) dim {
							if s.Selected == "" {
								return dim{}
							}
							action := "Stage file"
							if c.view == git.Staged {
								action = "Unstage file"
							}
							return layout.Inset{Bottom: 12}.Layout(g, func(g ctx) dim {
								return row.Layout(g, layout.Flexed(1, c.label(s.Selected, 16, 0xe2ebfc)), c.button(toggle, action))
							})
						}), layout.Flexed(1, c.diff))
				})))
			}))
	})
}
