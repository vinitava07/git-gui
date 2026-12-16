package main

import (
	"fmt"
	"image"
	"path/filepath"

	"gioui.org/font"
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

var horizontal = layout.Flex{Alignment: layout.Middle}
var vertical = layout.Flex{Axis: layout.Vertical}

func symbol(data []byte) *widget.Icon {
	i, err := widget.NewIcon(data)
	if err != nil {
		panic(err)
	}
	return i
}

var (
	downIcon    = symbol(icons.NavigationExpandMore)
	upIcon      = symbol(icons.NavigationExpandLess)
	partialIcon = symbol(icons.ToggleIndeterminateCheckBox)
	branchIcon  = symbol(icons.CommunicationCallSplit)
	fileIcon    = symbol(icons.ActionDescription)
	streamIcon  = symbol(icons.ActionViewStream)
	minusIcon   = symbol(icons.ContentRemove)
	buttonIcons = []*widget.Icon{
		symbol(icons.FileFolderOpen), symbol(icons.NavigationRefresh),
		symbol(icons.ActionCompareArrows), symbol(icons.ActionDoneAll), symbol(icons.ActionHistory),
		symbol(icons.ContentAdd), symbol(icons.ActionDone), symbol(icons.ActionViewWeek), branchIcon,
		nil, nil, symbol(icons.NavigationRefresh), symbol(icons.FileFileDownload), symbol(icons.FileFileUpload), symbol(icons.ActionHistory),
		symbol(icons.ActionHistory), branchIcon, symbol(icons.AVPlayArrow),
	}
)

func glyph(icon *widget.Icon, size unit.Dp, fg uint32) layout.Widget {
	return func(g ctx) dim {
		n := g.Dp(size)
		g.Constraints = layout.Exact(image.Pt(n, n))
		return icon.Layout(g, rgb(fg))
	}
}

func padding(x, y unit.Dp, w layout.Widget) layout.Widget {
	return func(g ctx) dim { return layout.Inset{Left: x, Right: x, Top: y, Bottom: y}.Layout(g, w) }
}

// Paint only the measured bounds, including inside a scrolling list.
func surface(bg, outline uint32, radius unit.Dp, w layout.Widget) layout.Widget {
	return func(g ctx) dim {
		return layout.Background{}.Layout(g, func(g ctx) dim {
			rect := image.Rectangle{Max: g.Constraints.Min}
			r := g.Dp(radius)
			if outline != 0 {
				paint.FillShape(g.Ops, rgb(outline), clip.UniformRRect(rect, r).Op(g.Ops))
				rect = rect.Inset(1)
				r = max(0, r-1)
			}
			paint.FillShape(g.Ops, rgb(bg), clip.UniformRRect(rect, r).Op(g.Ops))
			return dim{Size: g.Constraints.Min}
		}, w)
	}
}
func (c *client) box(w layout.Widget) layout.Widget {
	return surface(c.colors.panel, c.colors.border, 0, padding(12, 12, w))
}
func (c *client) title(s string, size unit.Sp, fg uint32) layout.Widget {
	return func(g ctx) dim {
		l := material.Label(c.theme, size, s)
		l.Color = rgb(fg)
		l.Font.Weight = font.SemiBold
		l.MaxLines = 1
		return l.Layout(g)
	}
}

func busyToolbarAction(i action) bool {
	return i == 0 || i == 1 || i == commit || i == toggle || isRemoteAction(i)
}

func (c *client) button(i action, s string) layout.FlexChild {
	return layout.Rigid(func(g ctx) dim {
		icon := buttonIcons[i]
		if i == pushRemote && c.remote.Upstream != "" && !c.canPush() {
			switch {
			case c.status.Ahead > 0:
				icon = branchIcon
			case c.status.Behind > 0:
				icon = buttonIcons[pullRemote]
			default:
				icon = buttonIcons[commit]
			}
		}
		bg, fg, edge := c.colors.buttonFill, c.colors.ink, c.colors.buttonEdge
		tab := i >= 2 && i <= 4 || i == stashes || i == committed || i == submodules || i == actionsTab
		full := i == toggle || i == commit
		gap := unit.Dp(8)
		if tab {
			bg, fg, edge = c.colors.canvas, c.colors.muted, 0
			gap = 2
		}
		if (i == actionsTab && c.view == git.ActionsView) || (i == 0 && c.library.open) || (c.view <= git.History && i == action(c.view)+2) || (c.view == git.CommitGraphView && i == 4) || (c.view == git.Stashes && i == stashes) || (c.view == git.Committed && i == committed) || (c.view == git.SubmoduleView && i == submodules) || (c.browser.open && i == branches) {
			bg, fg = c.colors.selected, c.colors.ink
		}
		if i == changeLayout && c.split {
			icon = streamIcon
		}
		if full {
			gap = 0
			g.Constraints.Min.X = g.Constraints.Max.X
			if i == commit {
				bg, fg, edge = c.colors.ink, c.colors.panel, 0
			} else {
				bg, fg, edge = c.colors.buttonFill, c.colors.ink, c.colors.buttonEdge
			}
			if i == toggle && c.view == git.Staged {
				icon = minusIcon
			}
		}
		if i == pushRemote && c.status.Ahead > 0 && c.remote.Upstream != "" {
			bg, fg, edge = c.colors.addBG, c.colors.added, c.colors.added
		}
		remote := isRemoteAction(i)
		disabled := (c.busy && busyToolbarAction(i)) ||
			(remote && (c.state.Root == "" || g.Now.Before(c.remoteReadyAt))) ||
			(i == pushRemote && !c.canPush()) ||
			((i == stashes || i == branches) && c.state.Root == "") ||
			(i == commit && !c.canCommit()) ||
			(i == toggle && c.checkedCount() == 0)
		if disabled {
			g = g.Disabled()
			bg, fg, edge = c.colors.canvas, c.colors.muted, c.colors.border
			if tab {
				edge = 0
			}
		} else if c.buttons[i].Hovered() {
			if full && i == commit {
				bg = c.colors.muted
			} else {
				bg = c.colors.selected
				fg = c.colors.ink
			}
		}
		return layout.Inset{Left: gap}.Layout(g, func(g ctx) dim {
			// Keep the toolbar stable across label and icon changes.
			var width unit.Dp
			switch i {
			case changeLayout:
				width = 132
			case pushRemote:
				width = 176
			}
			if width > 0 {
				w := min(g.Dp(width), g.Constraints.Max.X)
				g.Constraints.Min.X, g.Constraints.Max.X = w, w
			}
			return c.buttons[i].Layout(g, surface(bg, edge, 4, padding(11, 8, func(g ctx) dim {
				return layout.Center.Layout(g, func(g ctx) dim {
					parts := []layout.FlexChild{layout.Rigid(glyph(icon, 16, fg)), layout.Rigid(c.title("  "+s, 13, fg))}
					if tab {
						parts = []layout.FlexChild{layout.Rigid(c.title(s, 13, fg))}
					}
					if i == branches || i == 0 {
						arrow := downIcon
						if (i == branches && c.browser.open) || (i == 0 && c.library.open) {
							arrow = upIcon
						}
						parts = append(parts, layout.Rigid(func(g ctx) dim { return layout.Inset{Left: 7}.Layout(g, glyph(arrow, 17, fg)) }))
					}
					return horizontal.Layout(g, parts...)
				})
			})))
		})
	})
}
func (c *client) top(g ctx) dim {
	if g.Now.Before(c.remoteReadyAt) {
		g.Execute(op.InvalidateCmd{At: c.remoteReadyAt})
	}
	return layout.Inset{Left: 6, Right: 6, Top: 4, Bottom: 12}.Layout(g, func(g ctx) dim {
		return horizontal.Layout(g,
			layout.Rigid(padding(8, 0, glyph(fileIcon, 18, c.colors.muted))),
			layout.Flexed(1, func(g ctx) dim {
				return vertical.Layout(g,
					layout.Rigid(c.title(filepath.Base(c.dir), 15, c.colors.ink)),
					layout.Rigid(c.label(c.dir, 12, c.colors.muted)))
			}),
			c.button(0, "Repositories"), c.button(1, "Refresh"), c.button(fetchRemote, "Fetch"), c.button(pullRemote, "Pull"), c.button(pushRemote, c.pushLabel()), layout.Rigid(c.themeButton))
	})
}
func (c *client) tabs(g ctx) dim {
	s := c.state
	divider := layout.Rigid(padding(3, 0, func(g ctx) dim {
		size := g.Constraints.Constrain(image.Pt(max(1, g.Dp(1)), g.Dp(17)))
		paint.FillShape(g.Ops, rgb(c.colors.border), clip.Rect{Max: size}.Op())
		return dim{Size: size}
	}))
	return layout.Inset{Bottom: 7, Right: 8}.Layout(g, func(g ctx) dim {
		return horizontal.Layout(g,
			c.button(2, fmt.Sprintf("Changes   %d", s.ChangedCount)), divider,
			c.button(3, fmt.Sprintf("Staged   %d", s.StagedCount)), divider,
			c.button(submodules, "Submodules"), divider,
			c.button(4, "History"), divider,
			c.button(committed, fmt.Sprintf("Committed   %d", c.committedCount())), divider,
			c.button(stashes, "Stashes"), divider, c.button(actionsTab, "Actions"),
			layout.Flexed(1, func(g ctx) dim { return dim{Size: image.Pt(g.Constraints.Max.X, 0)} }),
			c.button(branches, c.branchTitle()))
	})
}
