package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"ramo/internal/git"
)

type dispatchKey struct{ repo, path, ref string }
type dispatchEntry struct {
	form    git.DispatchForm
	expires time.Time
	err     error
}
type dispatchField struct {
	git.DispatchInput
	editor widget.Editor
	choice widget.Enum
	check  widget.Bool
}
type dispatchState struct {
	key                      dispatchKey
	cache                    map[dispatchKey]dispatchEntry
	due                      time.Time
	pending                  chan dispatchEntry
	cancel                   context.CancelFunc
	fields                   []dispatchField
	manual, loaded, fallback bool
	list                     widget.List
}

func (a *actionsPanel) resetForm() {
	d := &a.form
	if d.cancel != nil {
		d.cancel()
	}
	*d = dispatchState{cache: d.cache}
	a.inputs.SetText("")
}

func (c *client) syncForm(g ctx) {
	a := &c.actions
	d := &a.form
	key := dispatchKey{a.repo, a.workflow.Path, strings.TrimSpace(a.ref.Text())}
	if d.key != key {
		editing := d.key.path == key.path
		a.resetForm()
		d.key = key
		if editing {
			d.due = g.Now.Add(500 * time.Millisecond)
		}
	}
	if key.ref == "" || key.path == "" {
		return
	}
	if g.Now.Before(d.due) {
		g.Execute(op.InvalidateCmd{At: d.due})
		return
	}
	entry, ok := d.cache[key]
	if d.loaded && ((d.fallback && a.inputs.Len() > 0) || g.Now.Before(entry.expires)) {
		return
	}
	if !ok || !g.Now.Before(entry.expires) {
		if d.pending == nil {
			d.loaded = false
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			d.cancel = cancel
			ch := make(chan dispatchEntry, 1)
			d.pending = ch
			root, branch := a.root, a.branch
			go func() {
				defer cancel()
				res, err := git.GitHubActions(ctx, root, branch, git.ActionsRequest{Kind: "inputs", Repo: key.repo, Path: key.path, Ref: key.ref})
				ch <- dispatchEntry{res.Form, time.Now().Add(workflowCacheTTL), err}
				c.win.Invalidate()
			}()
		}
		select {
		case entry = <-d.pending:
			d.pending = nil
			if entry.err == nil {
				if d.cache == nil {
					d.cache = make(map[dispatchKey]dispatchEntry)
				}
				trimCache(d.cache, g.Now, func(e dispatchEntry) time.Time { return e.expires })
				d.cache[key] = entry
			} else {
				d.due = g.Now.Add(time.Minute)
				g.Execute(op.InvalidateCmd{At: d.due})
			}
		default:
			return
		}
	}
	d.loaded = true
	d.fallback = entry.err != nil
	d.manual = entry.form.Manual
	d.list.Axis = layout.Vertical
	d.fields = make([]dispatchField, len(entry.form.Fields))
	for i, spec := range entry.form.Fields {
		f := &d.fields[i]
		f.DispatchInput = spec
		f.editor.SingleLine = true
		f.editor.SetText(spec.Default)
		f.check.Value = strings.EqualFold(spec.Default, "true")
		f.choice.Value = spec.Default
		if spec.Type == "choice" && spec.Default == "" && len(spec.Options) > 0 {
			f.choice.Value = spec.Options[0]
		}
	}
}

func (a *actionsPanel) dispatchValues() (string, string) {
	d := &a.form
	if a.workflow.Path == "" || d.fallback {
		return a.inputs.Text(), ""
	}
	if !d.loaded || !d.manual || d.key.ref != strings.TrimSpace(a.ref.Text()) || d.key.path != a.workflow.Path {
		return "", "Inputs unavailable"
	}
	values := map[string]string{}
	for i := range d.fields {
		f := &d.fields[i]
		v := f.editor.Text()
		switch {
		case f.Type == "boolean":
			v = strconv.FormatBool(f.check.Value)
		case len(f.Options) > 0:
			v = f.choice.Value
		}
		if strings.TrimSpace(v) == "" {
			if f.Required {
				return "", f.Name + " is required."
			}
			if f.Default == "" {
				continue
			}
		}
		if f.Type == "number" && (v == "" || !json.Valid([]byte(v)) || !strings.ContainsRune("-0123456789", rune(v[0]))) {
			return "", "Enter a number for " + f.Name + "."
		}
		values[f.Name] = v
	}
	raw, _ := json.Marshal(values)
	return string(raw), ""
}

func (c *client) dispatchInputs(g ctx) dim {
	a := &c.actions
	d := &a.form
	if strings.TrimSpace(a.ref.Text()) == "" {
		return c.label("Enter a branch or tag.", 13, c.colors.muted)(g)
	}
	if !d.loaded {
		return c.label("Loading workflow inputs…", 13, c.colors.muted)(g)
	}
	if d.fallback {
		return vertical.Layout(g, layout.Rigid(c.label("Inputs unavailable. Check the ref or refresh to retry.", 13, c.colors.removed)), layout.Rigid(c.workflowField(&a.inputs, "Optional JSON inputs")))
	}
	if !d.manual {
		return c.label("This workflow does not support manual runs.", 13, c.colors.muted)(g)
	}
	if len(d.fields) == 0 {
		return c.label("No inputs needed.", 13, c.colors.muted)(g)
	}
	return material.List(c.theme, &d.list).Layout(g, len(d.fields), func(g ctx, i int) dim {
		f := &d.fields[i]
		title := f.Name
		if f.Required {
			title += " (required)"
		}
		parts := []layout.FlexChild{layout.Rigid(c.title(title, 14, c.colors.ink))}
		if f.Description != "" {
			label := material.Label(c.theme, 13, f.Description)
			label.Color = rgb(c.colors.muted)
			parts = append(parts, layout.Rigid(label.Layout))
		}
		switch {
		case f.Type == "boolean":
			parts = append(parts, layout.Rigid(material.CheckBox(c.theme, &f.check, "Enabled").Layout))
		case len(f.Options) > 0:
			for _, opt := range f.Options {
				parts = append(parts, layout.Rigid(material.RadioButton(c.theme, &f.choice, opt, opt).Layout))
			}
		default:
			hint := fmt.Sprintf("Enter %s", f.Name)
			if f.Type == "number" || f.Type == "environment" {
				hint = "Enter " + f.Type
			}
			parts = append(parts, layout.Rigid(c.workflowField(&f.editor, hint)))
		}
		return padding(3, 7, func(g ctx) dim { return vertical.Layout(g, parts...) })(g)
	})
}
