package main

import (
	"fmt"
	"image"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

func actionStatus(status, conclusion string) string {
	if conclusion != "" {
		status = conclusion
	}
	return strings.ReplaceAll(status, "_", " ")
}

func (c *client) actionBadge(status, conclusion string) layout.Widget {
	label := actionStatus(status, conclusion)
	fg, bg := c.colors.added, c.colors.addBG
	switch strings.ToLower(label) {
	case "success":
		if c.light {
			fg, bg = 0xffffff, 0x00632e
		}
	case "failure", "failed", "timed out", "startup failure", "action required":
		fg, bg = c.colors.removed, c.colors.removeBG
		if c.light {
			fg, bg = 0xffffff, 0xa31221
		}
	default:
		return c.label(label, 13, c.colors.muted)
	}
	return surface(bg, 0, 4, padding(6, 2, c.title(label, 13, fg)))
}

func (c *client) actionsPanel(g ctx) dim {
	a := &c.actions
	ready := a.cancelRequest == nil
	if !ready {
		g = g.Disabled()
	}
	if a.root == "" {
		return layout.Center.Layout(g, c.label("Open a GitHub repository to view Actions.", 14, c.colors.muted))
	}
	if a.prompt != "" {
		return c.actionConfirmation(g)
	}
	if a.logs != nil {
		return c.box(func(g ctx) dim {
			return vertical.Layout(g, layout.Rigid(c.branchButton(&a.back, "Back to jobs", true)),
				layout.Flexed(1, func(g ctx) dim {
					return material.List(c.theme, &a.logList).Layout(g, len(a.logs), func(g ctx, i int) dim {
						return material.Label(c.theme, 13, a.logs[i]).Layout(g)
					})
				}))
		})(g)
	}
	return vertical.Layout(g, layout.Rigid(func(g ctx) dim {
		if r := a.contextRun; r.ID != 0 {
			parts := []layout.FlexChild{layout.Flexed(1, padding(8, 4, c.title(fmt.Sprintf("%s #%d · %s", r.Name, r.Number, r.Branch), 14, c.colors.ink)))}
			if r.Status == "completed" {
				parts = append(parts, layout.Rigid(c.branchButton(&a.contextRerun, "Re-run all…", true)), layout.Rigid(c.branchButton(&a.contextFailed, "Re-run failed jobs…", r.Conclusion != "success")))
			} else {
				parts = append(parts, layout.Rigid(c.branchButton(&a.contextCancel, "Cancel run…", true)))
			}
			return horizontal.Layout(g, append(parts, layout.Rigid(c.branchButton(&a.contextClose, "Close", true)))...)
		}
		return horizontal.Layout(g,
			layout.Rigid(c.branchButton(&a.runsTab, "Runs", ready && a.mode != "runs")),
			layout.Rigid(func(g ctx) dim {
				if a.mode == "workflows" {
					return c.branchButton(&a.workflowsTab, "Workflows", false)(g)
				}
				return c.actionPrimary(&a.workflowsTab, "Run workflow…", ready)(g)
			}),
			layout.Flexed(1, padding(10, 4, c.title(a.repo, 14, c.colors.ink))),
			layout.Rigid(c.branchButton(&a.prev, "Previous", ready && a.page > 1)),
			layout.Rigid(c.label(fmt.Sprintf(" Page %d ", a.page), 13, c.colors.muted)),
			layout.Rigid(c.branchButton(&a.nextPage, "Next", ready && a.page*50 < a.total)),
			layout.Rigid(c.branchButton(&a.refresh, "Refresh", ready)))
	}), layout.Rigid(func(g ctx) dim {
		if a.message == "" {
			return dim{}
		}
		fg := c.colors.muted
		if a.failed {
			fg = c.colors.removed
		}
		return padding(8, 5, c.label(a.message, 13, fg))(g)
	}), layout.Flexed(1, func(g ctx) dim {
		if a.contextRun.ID != 0 {
			g = g.Disabled()
		}
		return c.revisionsSplit.layout(g, c.colors, layout.Horizontal, .4, 240, 420, c.box(c.actionRows), c.box(c.actionDetails))
	}))
}

func (c *client) actionPrimary(button *widget.Clickable, label string, enabled bool) layout.Widget {
	if !enabled {
		return c.branchButton(button, label, false)
	}
	return func(g ctx) dim {
		bg := c.colors.primary
		if button.Hovered() || g.Focused(button) {
			bg = c.colors.primaryHover
		}
		return padding(3, 3, func(g ctx) dim {
			return button.Layout(g, surface(bg, 0, 5, padding(8, 5, c.title(label, 13, c.colors.primaryInk))))
		})(g)
	}
}

func (c *client) actionConfirmation(g ctx) dim {
	a := &c.actions
	title, confirm := "Confirm GitHub action", "Confirm"
	switch a.pending.Kind {
	case "dispatch":
		title, confirm = "Run workflow", "Run workflow"
	case "cancel":
		title, confirm = "Cancel workflow run", "Cancel run"
	case "rerun":
		title, confirm = "Re-run workflow", "Re-run all jobs"
	case "rerun-failed-jobs":
		title, confirm = "Retry failed jobs", "Re-run failed jobs"
	case "enable":
		title, confirm = "Enable workflow", "Enable workflow"
	case "disable":
		title, confirm = "Disable workflow", "Disable workflow"
	}
	return layout.Center.Layout(g, func(g ctx) dim {
		g.Constraints.Min = image.Pt(min(g.Dp(480), g.Constraints.Max.X), 0)
		g.Constraints.Max.X = g.Constraints.Min.X
		return surface(c.colors.raised, c.colors.buttonEdge, 8, padding(22, 18, func(g ctx) dim {
			return vertical.Layout(g,
				layout.Rigid(c.title(title, 22, c.colors.ink)),
				layout.Rigid(padding(0, 12, func(g ctx) dim {
					msg := material.Label(c.theme, 15, a.prompt)
					msg.Color = rgb(c.colors.ink)
					return msg.Layout(g)
				})),
				layout.Rigid(func(g ctx) dim {
					return layout.E.Layout(g, func(g ctx) dim {
						return horizontal.Layout(g, layout.Rigid(c.branchButton(&a.back, "Back", true)), layout.Rigid(c.actionPrimary(&a.confirm, confirm, true)))
					})
				}))
		}))(g)
	})
}

func (c *client) actionRows(g ctx) dim {
	a := &c.actions
	if len(a.rows) == 0 {
		if a.cancelRequest != nil || a.failed {
			return dim{}
		}
		return c.label("No "+a.mode+" found.", 14, c.colors.muted)(g)
	}
	return material.List(c.theme, &a.list).Layout(g, len(a.rows), func(g ctx, i int) dim {
		if a.mode == "workflows" {
			w := a.workflows[i]
			return c.revisionRow(g, &a.rows[i], w.Name, w.State+" · "+w.Path, w.ID == a.workflow.ID)
		}
		r := a.runs[i]
		end := r.Updated
		if r.Status != "completed" {
			end = time.Now()
		}
		detail := r.Branch
		if !r.Started.IsZero() && !end.Before(r.Started) {
			detail += " · " + end.Sub(r.Started).Round(time.Second).String()
		}
		row := c.actionRunRow(g, &a.rows[i], fmt.Sprintf("%s #%d · %s", r.Name, r.Number, r.Title), detail, r.Status, r.Conclusion, r.ID == a.run.ID)
		if g.Enabled() {
			defer clip.Rect{Max: row.Size}.Push(g.Ops).Pop()
			defer pointer.PassOp{}.Push(g.Ops).Pop()
			event.Op(g.Ops, &a.runs[i])
		}
		return row
	})
}

func (c *client) actionRunRow(g ctx, button *widget.Clickable, title, detail, runStatus, conclusion string, selected bool) dim {
	bg := c.colors.panel
	if selected || button.Hovered() {
		bg = c.colors.selected
	}
	g.Constraints.Min.X = g.Constraints.Max.X
	return button.Layout(g, surface(bg, 0, 4, padding(6, 6, func(g ctx) dim {
		return vertical.Layout(g,
			layout.Rigid(c.title(title, 14, c.colors.ink)),
			layout.Rigid(func(g ctx) dim {
				return horizontal.Layout(g,
					layout.Rigid(c.actionBadge(runStatus, conclusion)),
					layout.Flexed(1, c.label(" · "+detail, 12, c.colors.muted)))
			}),
		)
	})))
}

func (c *client) workflowField(ed *widget.Editor, hint string) layout.Widget {
	return func(g ctx) dim {
		editor := material.Editor(c.theme, ed, hint)
		editor.HintColor = rgb(c.colors.muted)
		editor.TextSize = 14
		g.Constraints.Min.X = g.Constraints.Max.X
		return padding(3, 5, surface(c.colors.canvas, c.colors.buttonEdge, 4, padding(8, 8, editor.Layout)))(g)
	}
}

func (c *client) actionDetails(g ctx) dim {
	a := &c.actions
	ready := a.cancelRequest == nil && a.prompt == ""
	if a.mode == "workflows" {
		w := a.workflow
		if w.ID == 0 {
			return c.label("Choose a workflow from the list to configure a run.", 14, c.colors.muted)(g)
		}
		toggle := "Enable workflow"
		if w.State == "active" {
			toggle = "Disable workflow"
		}
		return vertical.Layout(g, layout.Rigid(c.title(w.Name, 16, c.colors.ink)),
			layout.Rigid(padding(3, 6, c.label(w.Path, 12, c.colors.muted))),
			layout.Rigid(c.title("Branch or tag", 13, c.colors.ink)),
			layout.Rigid(c.workflowField(&a.ref, "main")),
			layout.Flexed(1, c.dispatchInputs),
			layout.Rigid(func(g ctx) dim {
				_, problem := a.dispatchValues()
				if problem == "" || !a.form.manual {
					return dim{}
				}
				return c.label(problem, 13, c.colors.removed)(g)
			}),
			layout.Rigid(func(g ctx) dim {
				_, problem := a.dispatchValues()
				return horizontal.Layout(g,
					layout.Rigid(c.actionPrimary(&a.dispatch, "Review and run…", ready && problem == "" && w.State == "active" && strings.TrimSpace(a.ref.Text()) != "")),
					layout.Rigid(c.branchButton(&a.toggle, toggle+"…", ready)))
			}))
	}
	r := a.run
	if r.ID == 0 {
		return c.label("Select a run to view jobs and artifacts.", 14, c.colors.muted)(g)
	}
	return vertical.Layout(g,
		layout.Rigid(c.title(fmt.Sprintf("%s #%d", r.Name, r.Number), 16, c.colors.ink)),
		layout.Rigid(padding(2, 5, func(g ctx) dim {
			return horizontal.Layout(g,
				layout.Flexed(1, c.label(r.Branch+" · "+r.Event, 13, c.colors.muted)),
				layout.Rigid(c.actionBadge(r.Status, r.Conclusion)))
		})),
		layout.Rigid(func(g ctx) dim {
			if r.Status != "completed" {
				return c.branchButton(&a.cancel, "Cancel run…", ready)(g)
			}
			return horizontal.Layout(g, layout.Rigid(c.branchButton(&a.rerun, "Re-run all…", ready)),
				layout.Rigid(c.branchButton(&a.failedJobs, "Re-run failed jobs…", ready && r.Conclusion != "success")))
		}),
		layout.Flexed(1, func(g ctx) dim {
			return material.List(c.theme, &a.detailList).Layout(g, len(a.jobs)+len(a.artifacts)+2, func(g ctx, i int) dim {
				if i == 0 {
					return padding(4, 7, c.title(fmt.Sprintf("Jobs (%d)", len(a.jobs)), 14, c.colors.ink))(g)
				}
				i--
				if i < len(a.jobs) {
					job := a.details.Jobs[i]
					return horizontal.Layout(g,
						layout.Flexed(1, func(g ctx) dim {
							return horizontal.Layout(g,
								layout.Flexed(1, c.label(job.Name, 13, c.colors.ink)),
								layout.Rigid(c.actionBadge(job.Status, job.Conclusion)))
						}),
						layout.Rigid(c.branchButton(&a.jobs[i], "View logs", ready && job.Status == "completed")))
				}
				i -= len(a.jobs)
				if i == 0 {
					return padding(4, 7, c.title(fmt.Sprintf("Artifacts (%d)", len(a.artifacts)), 14, c.colors.ink))(g)
				}
				i--
				file := a.details.Artifacts[i]
				label := "Download ZIP"
				if file.Expired {
					label = "Expired"
				}
				return horizontal.Layout(g, layout.Flexed(1, c.label(fmt.Sprintf("%s · %.1f MB", file.Name, float64(file.Size)/1e6), 13, c.colors.ink)), layout.Rigid(c.branchButton(&a.artifacts[i], label, ready && !file.Expired)))
			})
		}))
}
