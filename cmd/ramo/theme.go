package main

import (
	"os"
	"path/filepath"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

type palette struct {
	canvas, panel, raised, border, ink, muted, selected, checked uint32
	added, removed, modified, addBG, removeBG, hunk, shadow      uint32
}

var darkPalette = palette{
	canvas: 0x202021, panel: 0x19191a, raised: 0x2c2c2e, border: 0x3b3b3d,
	ink: 0xe6e6e7, muted: 0xababaf, selected: 0x39393d, checked: 0x28282b,
	added: 0x94d6a4, removed: 0xf1a5a5, modified: 0xe6be84,
	addBG: 0x1c3326, removeBG: 0x3d2326, hunk: 0xb4c2d5, shadow: 0x111112,
}
var lightPalette = palette{
	canvas: 0xf5f5f6, panel: 0xffffff, raised: 0xededee, border: 0xd5d5d8,
	ink: 0x242427, muted: 0x606067, selected: 0xdddddf, checked: 0xf2f2f4,
	added: 0x176334, removed: 0x9e222c, modified: 0x87510c,
	addBG: 0xe2f4e7, removeBG: 0xfce7e7, hunk: 0x475e7b, shadow: 0xdadadc,
}
var sun = symbol(icons.ImageWBSunny)
var moon = symbol(icons.ImageBrightness3)

func themePath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "Ramo", "theme")
}
func (c *client) readTheme() {
	data, _ := os.ReadFile(themePath())
	c.light = string(data) == "light"
}
func (c *client) toggleTheme() {
	c.light = !c.light
	mode := "dark"
	if c.light {
		mode = "light"
	}
	path := themePath()
	if path == "" || os.MkdirAll(filepath.Dir(path), 0700) != nil || os.WriteFile(path, []byte(mode), 0600) != nil {
		c.notice = "Could not save theme preference"
	}
}
func (c *client) themeButton(g ctx) dim {
	icon, label := sun, "Switch to light mode"
	if c.light {
		icon, label = moon, "Switch to dark mode"
	}
	fg := c.colors.muted
	if c.buttons[changeTheme].Hovered() {
		fg = c.colors.ink
	}
	return layout.Inset{Left: 8}.Layout(g, func(g ctx) dim {
		return c.buttons[changeTheme].Layout(g, func(g ctx) dim {
			semantic.LabelOp(label).Add(g.Ops)
			return padding(8, 8, glyph(icon, 17, fg))(g)
		})
	})
}
