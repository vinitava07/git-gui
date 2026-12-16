package main

import (
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget/material"
	"ramo/internal/git"
)

type diffCell struct {
	number int
	text   string
}
type diffPair struct {
	left, right diffCell
	header      string
}

type numbers struct{ before, after int }

func hunkStart(s string) (int, int, bool) {
	fields := strings.Fields(s)
	if len(fields) < 4 || fields[3] != "@@" || !strings.HasPrefix(fields[1], "-") || !strings.HasPrefix(fields[2], "+") {
		return 0, 0, false
	}
	a, _, _ := strings.Cut(fields[1][1:], ",")
	b, _, _ := strings.Cut(fields[2][1:], ",")
	old, e1 := strconv.Atoi(a)
	after, e2 := strconv.Atoi(b)
	return old, after, e1 == nil && e2 == nil
}
func (c *client) setLines(text string) {
	c.lines = strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	c.pairs = nil
	if cap(c.numbers) > 2*len(c.lines) {
		c.numbers = nil
	}
	c.numbers = c.numbers[:0]
	c.added, c.removed = 0, 0
	if len(c.lines) == 0 || !strings.HasPrefix(c.lines[0], "diff --git ") {
		return
	}
	// The filename is already shown in the toolbar. Keep mode and binary messages.
	if cap(c.numbers) < len(c.lines) {
		c.numbers = make([]numbers, 0, len(c.lines))
	}
	body := c.lines[:0]
	hunk := false
	var old, after int
	for _, line := range c.lines {
		if strings.HasPrefix(line, "@@ ") {
			old, after, hunk = hunkStart(line)
		}
		if !hunk && (strings.HasPrefix(line, "diff --git ") || strings.HasPrefix(line, "index ") || strings.HasPrefix(line, "--- ") || strings.HasPrefix(line, "+++ ")) {
			continue
		}
		var n numbers
		if hunk && line != "" {
			switch line[0] {
			case '+':
				c.added++
				n.after = after
				after++
			case '-':
				c.removed++
				n.before = old
				old++
			case ' ':
				n = numbers{old, after}
				old++
				after++
			}
		}
		c.numbers = append(c.numbers, n)
		body = append(body, line)
	}
	c.lines = body
}

// Align each run of removals and additions by position, leaving gaps on
// the shorter side. Context lines and hunk boundaries resynchronize both sides.
func pairLines(lines []string) []diffPair {
	// Each replacement shares one row. Estimate the capacity before allocating
	// the large row slice so a long diff doesn't repeatedly copy its contents.
	rowCount := len(lines)
	pending := 0
	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "-"):
			pending++
		case strings.HasPrefix(line, "+") && pending > 0:
			pending--
			rowCount--
		default:
			pending = 0
		}
	}
	rows := make([]diffPair, 0, rowCount)
	var old, newLine int
	inHunk := false
	nextAdd := -1
	var last byte
	lastRow := -1
	for _, s := range lines {
		if strings.HasPrefix(s, "@@ -") {
			old, newLine, inHunk = hunkStart(s)
			nextAdd = -1
			last = 0
			lastRow = -1
			rows = append(rows, diffPair{header: s})
			continue
		}
		if strings.HasPrefix(s, "diff --git ") {
			inHunk = false
		}
		if !inHunk || s == "" {
			if strings.HasPrefix(s, "index ") || strings.HasPrefix(s, "--- ") || strings.HasPrefix(s, "+++ ") || strings.HasPrefix(s, "diff --git ") {
				continue
			}
			rows = append(rows, diffPair{header: s})
			continue
		}
		switch s[0] {
		case ' ':
			nextAdd = -1
			rows = append(rows, diffPair{left: diffCell{old, s}, right: diffCell{newLine, s}})
			old++
			newLine++
		case '-':
			if last != '-' {
				nextAdd = len(rows)
			}
			rows = append(rows, diffPair{left: diffCell{old, s}})
			old++
		case '+':
			cell := diffCell{newLine, s}
			if nextAdd >= 0 && nextAdd < len(rows) {
				lastRow = nextAdd
				rows[nextAdd].right = cell
				nextAdd++
			} else {
				nextAdd = -1
				lastRow = len(rows)
				rows = append(rows, diffPair{right: cell})
			}
			newLine++
		case '\\':
			if lastRow >= 0 {
				i := lastRow
				if last != '+' {
					rows[i].left.text += "  [no newline]"
				}
				if last != '-' {
					rows[i].right.text += "  [no newline]"
				}
			}
			continue
		default:
			rows = append(rows, diffPair{header: s})
			nextAdd = -1
		}
		if s[0] != '+' {
			lastRow = len(rows) - 1
		}
		last = s[0]
	}
	if len(rows) == 0 {
		return []diffPair{{header: "No text changes to display."}}
	}
	return rows
}

func (c *client) sideBySide(g ctx) dim {
	if c.pairs == nil {
		c.pairs = pairLines(c.lines)
	}
	before, after := "Index", "Working tree"
	if c.view == git.Stashes {
		before, after = "Base", "Stashed"
	}
	if commitTab(c.view) {
		before, after = "Parent", "Commit"
	}
	if c.view == git.Staged {
		before, after = "HEAD", "Index"
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(g,
		layout.Rigid(func(g ctx) dim {
			return layout.Inset{Left: 6, Bottom: 8}.Layout(g, func(g ctx) dim {
				return layout.Flex{}.Layout(g, layout.Flexed(.5, c.label(before, 13, c.colors.removed)), layout.Flexed(.5, c.label(after, 13, c.colors.added)))
			})
		}),
		layout.Flexed(1, func(g ctx) dim {
			return material.List(c.theme, &c.lists[1]).Layout(g, len(c.pairs), func(g ctx, j int) dim {
				row := c.pairs[j]
				if row.header != "" {
					return c.diffLine(g, row.header)
				}
				return layout.Flex{Alignment: layout.Start}.Layout(g, c.column(row.left), c.column(row.right))
			})
		}))
}

func (c *client) column(cell diffCell) layout.FlexChild {
	return layout.Flexed(.5, func(g ctx) dim {
		if cell.number == 0 {
			return dim{Size: g.Constraints.Min}
		}
		return layout.Inset{Right: 3}.Layout(g, func(g ctx) dim {
			return layout.Flex{Alignment: layout.Start}.Layout(g,
				c.gutter(cell.number), layout.Flexed(1, func(g ctx) dim { return c.diffLine(g, cell.text) }))
		})
	})
}

func (c *client) gutter(n int) layout.FlexChild {
	return layout.Rigid(func(g ctx) dim {
		text := " "
		if n > 0 {
			text = strconv.Itoa(n)
		}
		g.Constraints.Min.X = g.Dp(38)
		return layout.Inset{Top: 6, Right: 9}.Layout(g, func(g ctx) dim {
			return layout.E.Layout(g, c.label(text, 12, c.colors.muted))
		})
	})
}
