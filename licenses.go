package main

import (
	"embed"

	"relay/modules/settings"
)

//go:embed licenses/*.txt
var licenseFiles embed.FS

// libraries are what Relay is built with, whose licenses the settings
// show. Logos.txt is a copy of logos/LICENSE.
var libraries = []struct{ name, license, file string }{
	{"Ghostty (libghostty)", "MIT", "Ghostty"},
	{"MyGo", "MIT", "MyGo"},
	{"SettingsKit", "MIT", "SettingsKit"},
	{"Go", "BSD 3-Clause", "Go"},
	{"go-text/typesetting", "BSD 3-Clause or Unlicense", "typesetting"},
	{"purego", "Apache 2.0", "purego"},
	{"Highway", "Apache 2.0 or BSD 3-Clause", "Highway"},
	{"simdutf", "Apache 2.0 or MIT", "simdutf"},
	{"UTF8-CPP", "Boost 1.0", "UTF8-CPP"},
	{"uucode", "MIT", "uucode"},
	{"Wuffs", "Apache 2.0 or MIT", "Wuffs"},
	{"Kubai Icons", "MIT", "Kubai"},
	{"Program logos", "Several", "Logos"},
}

func settingsLibraries() []settings.Library {
	var out []settings.Library
	for _, l := range libraries {
		text, _ := licenseFiles.ReadFile("licenses/" + l.file + ".txt")
		out = append(out, settings.Library{Name: l.name, License: l.license, Text: string(text)})
	}
	return out
}
