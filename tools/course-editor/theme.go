package main

import (
	"image/color"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/skins"
)

// Keep Borealis widget geometry and motion, with the Flexoki tokens from
// frontend/src/lib/style.css and no coloured lighting over the surfaces.
func flexokiFamily() skins.Family {
	family, _ := skins.Lookup(skins.Borealis)
	rgb := fluidui.RGB
	family.Light = flexokiTheme(fluidui.Theme{
		Radius:     family.Light.Radius,
		Background: rgb(0xfffcf0), Foreground: rgb(0x100f0f),
		Card: rgb(0xf2f0e5), Muted: rgb(0xe6e4d9), MutedForeground: rgb(0x575653),
		Border: rgb(0xcecdc3), Input: rgb(0x6f6e69),
		Primary: rgb(0x205ea6), Accent: rgb(0xe1eceb), Destructive: rgb(0xaf3029),
		Chart: [5]color.NRGBA{rgb(0x205ea6), rgb(0x536907), rgb(0xcb6120), rgb(0x24837b), rgb(0xaf3029)},
	})
	family.Dark = flexokiTheme(fluidui.Theme{
		Dark: true, Radius: family.Dark.Radius,
		Background: rgb(0x100f0f), Foreground: rgb(0xcecdc3),
		Card: rgb(0x1c1b1a), Muted: rgb(0x282726), MutedForeground: rgb(0x9f9d96),
		Border: rgb(0x343331), Input: rgb(0x878580),
		Primary: rgb(0x66a0c8), Accent: rgb(0x12253b), Destructive: rgb(0xe8705f),
		Chart: [5]color.NRGBA{rgb(0x66a0c8), rgb(0xa0af54), rgb(0xec8b49), rgb(0x2f968d), rgb(0xe8705f)},
	})
	return family
}

func flexokiTheme(t fluidui.Theme) fluidui.Theme {
	t.CardForeground = t.Foreground
	t.Popover, t.PopoverForeground = t.Card, t.Foreground
	t.PrimaryForeground = t.Background
	t.Secondary, t.SecondaryForeground = t.Muted, t.Foreground
	t.AccentForeground = t.Primary
	t.DestructiveForeground = t.Background
	t.Ring = t.Primary
	t.Sidebar, t.SidebarForeground = t.Card, t.Foreground
	t.SidebarPrimary, t.SidebarPrimaryForeground = t.Primary, t.PrimaryForeground
	t.SidebarAccent, t.SidebarAccentForeground = t.Accent, t.AccentForeground
	t.SidebarBorder, t.SidebarRing = t.Border, t.Ring
	return t
}
