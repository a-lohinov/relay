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
	colorTertiary = s.LightDark(s.Hex("#656565"), s.Hex("#8f8f8f"))
	colorHover    = s.LightDark(s.Hex("#f2f2f2"), s.Hex("#1a1a1a")) // Hover
	colorOutline  = s.LightDark(s.Hex("#d6d6d6"), s.Hex("#3a3a3a")) // of what is Active, and the track of rings
	colorActive   = s.LightDark(s.Hex("#ebebeb"), s.Hex("#1f1f1f")) // Active
	colorChosen   = s.LightDark(s.Hex("#ffffff"), s.Hex("#242424")) // the row of the tab shown
	// The terminal's reds, which read on its background.
	colorFailed = s.LightDark(s.Hex("#c42b2b"), s.Hex("#f05050"))
	// What waits for the user, and what is done.
	colorNeeds = s.LightDark(s.Hex("#a85400"), s.Hex("#f2a33c"))
	colorDone  = s.LightDark(s.Hex("#0f7a3d"), s.Hex("#74d79a"))
)

// The same colors over the translucent material: fills tint what shows
// through rather than hide it, as AppKit's sidebars do, and the card of
// the terminal lets the desktop show, blurred, behind its text.
var (
	// A little nearer than the design's, whose own is the color that the
	// sidebar has beside the card: enough to tell the two apart.
	glassBorder    = s.LightDark(s.RGBA(0, 0, 0, 0.11), s.RGBA(255, 255, 255, 0.13))
	glassSecondary = s.LightDark(s.RGBA(0, 0, 0, 0.72), s.RGBA(255, 255, 255, 0.7))
	glassTertiary  = s.LightDark(s.RGBA(0, 0, 0, 0.6), s.RGBA(255, 255, 255, 0.55))
	glassHover     = s.LightDark(s.RGBA(0, 0, 0, 0.05), s.RGBA(255, 255, 255, 0.06))
	glassOutline   = s.LightDark(s.RGBA(0, 0, 0, 0.1), s.RGBA(255, 255, 255, 0.12))
	glassActive    = s.LightDark(s.RGBA(0, 0, 0, 0.08), s.RGBA(255, 255, 255, 0.1))
	glassChosen    = s.LightDark(s.RGBA(255, 255, 255, 0.85), s.RGBA(255, 255, 255, 0.12))
)

// The terminal's colors in light and dark windows, on the design's
// background and text. Each reads at 4.5:1 or more on that background, but
// for dark windows' black, which programs draw as a background. Terminals
// leave the background to the card they show in, which is translucent or
// not.
var (
	lightTerminal = func() *terminal.Theme {
		t := terminal.LightTheme()
		t.Background, t.Foreground = s.Hex("#ffffff"), s.Hex("#171717")
		t.Palette = [16]s.Color{
			s.Hex("#000000"), s.Hex("#c42b2b"), s.Hex("#0a7a35"), s.Hex("#806000"),
			s.Hex("#0451a5"), s.Hex("#a8059f"), s.Hex("#03748c"), s.Hex("#555555"),
			s.Hex("#666666"), s.Hex("#d42f2f"), s.Hex("#0f8038"), s.Hex("#876800"),
			s.Hex("#1a66c9"), s.Hex("#bc05bc"), s.Hex("#067a94"), s.Hex("#737373"),
		}
		return t
	}()
	darkTerminal = func() *terminal.Theme {
		t := terminal.DarkTheme()
		t.Background, t.Foreground = s.Hex("#0a0a0a"), s.Hex("#ededed")
		t.Palette = [16]s.Color{
			s.Hex("#000000"), s.Hex("#f05050"), s.Hex("#0dbc79"), s.Hex("#e5e510"),
			s.Hex("#4a94e8"), s.Hex("#cf5fcf"), s.Hex("#11a8cd"), s.Hex("#e5e5e5"),
			s.Hex("#858585"), s.Hex("#ff6b6b"), s.Hex("#23d18b"), s.Hex("#f5f543"),
			s.Hex("#69abf5"), s.Hex("#e085e0"), s.Hex("#29b8db"), s.Hex("#ffffff"),
		}
		return t
	}()
)

// What is raised over the window, as the palette and the find bar: opaque, for
// its text to read over anything.
var (
	raisedColor  = s.LightDark(s.Hex("#ffffff"), s.Hex("#1f1f1f"))
	raisedBorder = s.LightDark(s.Hex("#e0e0e0"), s.Hex("#333333"))
	// frameColor is around what is raised, as the palette's list.
	frameColor = s.LightDark(s.Hex("#ededed"), s.Hex("#121212"))
	// Tooltips, and the caps of keys.
	tipColor   = s.LightDark(s.Hex("#ffffff"), s.Hex("#2a2a2c"))
	tipBorder  = s.LightDark(s.Hex("#dedee0"), s.Hex("#3d3d40"))
	colorFound = s.LightDark(s.RGBA(74, 98, 255, 0.16), s.RGBA(130, 150, 255, 0.28)) // what a search found
	capColor   = s.LightDark(s.Hex("#f6f6f7"), s.Hex("#1b1b1d"))
	capBorder  = s.LightDark(s.Hex("#dcdcdf"), s.Hex("#434347"))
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
