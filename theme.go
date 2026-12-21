package main

import (
	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"

	"relay/modules/settings"
)

// The colors of the design in Figma, its variables in their Light and
// Dark modes: each follows the window's appearance as it paints.
var (
	colorCanvas    = s.LightDark(s.Hex("#fafafa"), s.Hex("#000000")) // Background/Canvas
	colorBorder    = s.LightDark(s.Hex("#ebebeb"), s.Hex("#1f1f1f")) // Border/Default
	colorPrimary   = s.LightDark(s.Hex("#171717"), s.Hex("#ededed")) // Text and Icons/Primary
	colorSecondary = s.LightDark(s.Hex("#4d4d4d"), s.Hex("#a1a1a1")) // Text and Icons/Secondary
	// Text and Icons/Tertiary, #7d7d7d in the design: as near to it as
	// reads at 4.5:1, Apple's minimum, on Canvas and Active alike.
	colorTertiary = s.LightDark(s.Hex("#696969"), s.Hex("#8a8a8a"))
	colorHover    = s.LightDark(s.Hex("#f2f2f2"), s.Hex("#1a1a1a")) // Hover
	colorOutline  = s.LightDark(s.Hex("#dcdcdc"), s.Hex("#333333")) // of what is Active
	colorActive   = s.LightDark(s.Hex("#ebebeb"), s.Hex("#1f1f1f")) // Active
)

// The same colors over the translucent material: fills tint what shows
// through rather than hide it, as AppKit's sidebars do, and the card of
// the terminal lets the desktop show, blurred, behind its text.
var (
	glassBorder    = s.LightDark(s.RGBA(0, 0, 0, 0.08), s.RGBA(255, 255, 255, 0.08))
	glassSecondary = s.LightDark(s.RGBA(0, 0, 0, 0.72), s.RGBA(255, 255, 255, 0.7))
	glassTertiary  = s.LightDark(s.RGBA(0, 0, 0, 0.6), s.RGBA(255, 255, 255, 0.55))
	glassHover     = s.LightDark(s.RGBA(0, 0, 0, 0.05), s.RGBA(255, 255, 255, 0.06))
	glassOutline   = s.LightDark(s.RGBA(0, 0, 0, 0.1), s.RGBA(255, 255, 255, 0.12))
	glassActive    = s.LightDark(s.RGBA(0, 0, 0, 0.08), s.RGBA(255, 255, 255, 0.1))
)

// The terminal's colors in light and dark windows: the plugin's palettes
// on the design's background and text. Terminals leave that background to
// the card they show in, which is translucent or not.
var (
	lightTerminal = func() *terminal.Theme {
		t := terminal.LightTheme()
		t.Background, t.Foreground = s.Hex("#ffffff"), s.Hex("#171717")
		return t
	}()
	darkTerminal = func() *terminal.Theme {
		t := terminal.DarkTheme()
		t.Background, t.Foreground = s.Hex("#0a0a0a"), s.Hex("#ededed")
		return t
	}()
)

// What is raised over the window, as tooltips and the palette: opaque, for
// its text to read over anything.
var (
	raisedColor  = s.LightDark(s.Hex("#ffffff"), s.Hex("#1f1f1f"))
	raisedBorder = s.LightDark(s.Hex("#e0e0e0"), s.Hex("#333333"))
)

// themes returns the colors of the terminal in light and dark windows that
// v chooses: Relay's own for a theme that has no name, or that is gone.
func themes(v settings.Values) (light, dark *terminal.Theme) {
	named := func(name string, own *terminal.Theme) *terminal.Theme {
		if name == "" {
			return own
		}
		t, err := terminal.GhosttyTheme(name)
		if err != nil {
			return own
		}
		return t
	}
	return named(v.LightTheme, lightTerminal), named(v.DarkTheme, darkTerminal)
}

// cardColor is the background of the terminal's card: its theme's, which
// lets some of the desktop show over the material.
func cardColor(v settings.Values, translucent bool) s.Color {
	light, dark := themes(v)
	if translucent {
		return s.LightDark(light.Background.Alpha(0.6), dark.Background.Alpha(0.55))
	}
	return s.LightDark(light.Background, dark.Background)
}
