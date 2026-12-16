package main

import (
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

type palette struct {
	buttonFill, buttonEdge, primary, primaryHover, primaryInk    uint32
	canvas, panel, raised, border, ink, muted, selected, checked uint32
	added, removed, modified, addBG, removeBG, hunk, shadow      uint32
}

var darkPalette = palette{
	buttonFill: 0x323235, buttonEdge: 0x57575d, primary: 0xaac8fa, primaryHover: 0xc5dbff, primaryInk: 0x101e34,
	canvas: 0x202021, panel: 0x19191a, raised: 0x2c2c2e, border: 0x3b3b3d,
	ink: 0xf4f4f5, muted: 0xbfbfc5, selected: 0x39393d, checked: 0x28282b,
	added: 0x94d6a4, removed: 0xf1a5a5, modified: 0xe6be84,
	addBG: 0x1c3326, removeBG: 0x3d2326, hunk: 0xb4c2d5, shadow: 0x111112,
}
var lightPalette = palette{
	buttonFill: 0xe9e9ec, buttonEdge: 0xb5b5bd, primary: 0x285392, primaryHover: 0x1c4075, primaryInk: 0xffffff,
	canvas: 0xf5f5f6, panel: 0xffffff, raised: 0xededee, border: 0xd5d5d8,
	ink: 0x17171a, muted: 0x505057, selected: 0xdddddf, checked: 0xf2f2f4,
	added: 0x176334, removed: 0x9e222c, modified: 0x87510c,
	addBG: 0xe2f4e7, removeBG: 0xfce7e7, hunk: 0x475e7b, shadow: 0xdadadc,
}
var sun = symbol(icons.ImageWBSunny)
var moon = symbol(icons.ImageBrightness3)

func (c *client) toggleTheme() {
	c.light = !c.light
	c.saveSettings()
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
