package main

import (
	"image/color"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/skins"
)

//go:generate go run gen_palette.go

func flexokiFamily() skins.Family {
	family, _ := skins.Lookup(skins.Borealis)
	family.Light = flexokiTheme(webLight, fluidui.Theme{Radius: family.Light.Radius})
	family.Dark = flexokiTheme(webDark, fluidui.Theme{Radius: family.Dark.Radius, Dark: true})
	return family
}

func flexokiTheme(p webPalette, t fluidui.Theme) fluidui.Theme {
	t.Background, t.Foreground = p.bg, p.ink
	t.Card, t.Muted, t.MutedForeground = p.surface, p.surface2, p.ink2
	t.Border, t.Input = p.line, p.lineStrong
	t.Primary, t.PrimaryForeground, t.Accent = p.accent, p.accentInk, p.accentSoft
	t.Destructive = p.bad
	t.Chart = [5]color.NRGBA{p.accent, p.good, p.band1, p.band4, p.bad}
	t.CardForeground = t.Foreground
	t.Popover, t.PopoverForeground = t.Card, t.Foreground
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
