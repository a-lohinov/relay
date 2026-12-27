package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/preferences"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// template is a layout of panes and the commands that run in them, to open a
// project with at once. The folders of its panes are within the project's, ""
// for the project's own.
type template struct {
	Name  string      `json:"name"`
	Panes savedLayout `json:"panes"`
}

const templatesKey = "templates"

func loadTemplates() []template {
	var saved []template
	preferences.Get(templatesKey, &saved)
	return saved
}

func saveTemplates(saved []template) { _ = preferences.Set(templatesKey, saved) }

// saveTemplate keeps t, in place of the one that has its name.
func saveTemplate(t template) {
	saved := loadTemplates()
	if i := slices.IndexFunc(saved, func(o template) bool { return o.Name == t.Name }); i >= 0 {
		saved[i] = t
	} else {
		saved = append(saved, t)
	}
	saveTemplates(saved)
}

// commands are those of l, from its start to its end.
func (l *savedLayout) commands() []string {
	if l.First != nil && l.Second != nil {
		return append(l.First.commands(), l.Second.commands()...)
	}
	if l.Command == "" {
		return nil
	}
	return []string{l.Command}
}

// in is l with its folders in base.
func (l savedLayout) in(base string) savedLayout {
	if l.First != nil && l.Second != nil {
		first, second := l.First.in(base), l.Second.in(base)
		l.First, l.Second = &first, &second
		return l
	}
	dir := filepath.Join(base, l.Dir)
	if !isFolder(dir) { // this project has none
		dir = base
	}
	l.Dir = dir
	return l
}

// usualTemplate is the one that Relay has for the project at dir: an agent, the
// server beside it and the tests below, as far as its files tell the commands.
func usualTemplate(dir string) template {
	agent := ""
	if tools := knownTools(); len(tools) > 0 {
		agent = tools[0].commands[0]
	}
	server, tests := projectCommands(dir)
	return template{Name: "Agent, Server, and Tests", Panes: savedLayout{
		Vertical: true, Percent: 65,
		First:  &savedLayout{Percent: 50, First: &savedLayout{Command: agent}, Second: &savedLayout{Command: server}},
		Second: &savedLayout{Command: tests},
	}}
}

// projectCommands are the commands that start the project at dir and test it,
// "" for those that its files don't tell.
func projectCommands(dir string) (server, tests string) {
	has := func(name string) bool {
		_, err := os.Stat(filepath.Join(dir, name))
		return err == nil
	}
	switch {
	case has("package.json"):
		var pkg struct {
			Scripts map[string]string `json:"scripts"`
		}
		data, _ := os.ReadFile(filepath.Join(dir, "package.json"))
		_ = json.Unmarshal(data, &pkg)
		run := "npm run "
		switch {
		case has("pnpm-lock.yaml"):
			run = "pnpm run "
		case has("yarn.lock"):
			run = "yarn run "
		case has("bun.lock"), has("bun.lockb"):
			run = "bun run "
		}
		for _, name := range []string{"dev", "start"} {
			if pkg.Scripts[name] != "" {
				server = run + name
				break
			}
		}
		if pkg.Scripts["test"] != "" {
			tests = run + "test"
		}
	case has("go.mod"):
		if has("main.go") {
			server = "go run ."
		}
		tests = "go test ./..."
	case has("Cargo.toml"):
		if has("src/main.rs") {
			server = "cargo run"
		}
		tests = "cargo test"
	}
	return server, tests
}

// openTemplate opens a tab as t has it, in g or, when nil, in the group of
// the tab shown.
func (w *window) openTemplate(tpl template, g *group) {
	base := w.templateFolder(g)
	if g == nil {
		g = w.shownGroup()
	}
	if g != nil && g.isProject() {
		usedProject(g.path)
	}
	t := w.blankTab(g)
	panes := tpl.Panes.in(base)
	l := w.restoreLayout(t, &panes)
	if l == nil {
		return
	}
	t.custom.Set(tpl.Name)
	w.addTab(t, l)
}

// templateFolder is the folder that a template opens in: that of the project g,
// or of the tab shown.
func (w *window) templateFolder(g *group) string {
	t := w.find(w.selected.Peek())
	if g == nil && t != nil {
		g = t.group
	}
	switch {
	case g != nil && g.isProject() && isFolder(g.path):
		return g.path
	case t != nil && isFolder(t.dir()):
		return t.dir()
	}
	return w.newTabFolder()
}

// templates are those the user can open in g (see openTemplate).
func (w *window) templates(g *group) []template {
	return append(loadTemplates(), usualTemplate(w.templateFolder(g)))
}

// templateActions are the palette's lines that open a template.
func (w *window) templateActions() []action {
	var out []action
	for _, tpl := range w.templates(nil) {
		out = append(out, action{
			id: "template-" + tpl.Name, title: tpl.Name, detail: strings.Join(tpl.Panes.commands(), ", "), section: sectionTemplates,
			also: "new from template project", icon: templateIcon, run: func() { w.openTemplate(tpl, nil) },
		})
	}
	return out
}

// deleteActions are the palette's lines that delete the templates the user
// saved.
func (w *window) deleteActions() []action {
	var out []action
	for _, tpl := range loadTemplates() {
		out = append(out, action{id: "delete-" + tpl.Name, title: "Delete “" + tpl.Name + "”…", section: sectionSaved, also: "remove template", icon: trashIcon, run: func() {
			w.confirm("Delete the template “"+tpl.Name+"”?", "Tabs opened from it stay as they are.", "Delete Template", func() {
				saveTemplates(slices.DeleteFunc(loadTemplates(), func(o template) bool { return o.Name == tpl.Name }))
			})
		}})
	}
	return out
}

// chooseTemplate shows the palette with the templates alone.
func (w *window) chooseTemplate() {
	w.section = sectionTemplates
	w.palette.Set(true)
}

// draft is a template that the user is about to save.
type draft struct {
	name *ui.Signal[string]
	// base is the folder that those of its panes are kept relative to.
	base   string
	layout *layout
	// commands are what its panes run.
	commands map[*pane]*ui.Signal[string]
}

// startTemplate asks for the name of a template of t, and for what its panes
// run: what they do now.
func (w *window) startTemplate(t *tab) {
	d := &draft{base: t.dir(), layout: t.layout.Peek(), commands: map[*pane]*ui.Signal[string]{}}
	name := t.custom.Peek()
	if t.group.isProject() {
		d.base = t.group.path
		if name == "" {
			name = t.group.name.Peek()
		}
	}
	if folder := folderName(d.base); name == "" && folder != "~" {
		name = folder
	}
	d.name = ui.NewSignal(name)
	for _, p := range t.panes() {
		command := p.pending
		// Of a command that ended, one that took its time, as the tests.
		if command == "" && (p.running.Peek() || p.result.Peek().took > 0) {
			command = quoted(p.command)
		}
		d.commands[p] = ui.NewSignal(command)
	}
	w.draft = d
	w.drafting.Set(true)
}

// template is d as it is saved.
func (d *draft) template() template {
	var saved func(l *layout) *savedLayout
	saved = func(l *layout) *savedLayout {
		if l.pane == nil {
			return &savedLayout{Vertical: l.vertical, Percent: l.percent.Peek(), First: saved(l.first), Second: saved(l.second)}
		}
		// Shells tell their folder without links on its way.
		dir, err := filepath.Rel(resolved(d.base), resolved(l.pane.dir.Peek()))
		if err != nil || !filepath.IsLocal(dir) || dir == "." {
			dir = ""
		}
		return &savedLayout{Dir: dir, Command: strings.TrimSpace(d.commands[l.pane].Peek())}
	}
	return template{Name: strings.TrimSpace(d.name.Peek()), Panes: *saved(d.layout)}
}

// resolved is path without symbolic links, or path when there is nothing at it.
func resolved(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	return path
}

// quoted is the line that runs args in a shell.
func quoted(args []string) string {
	out := slices.Clone(args)
	for i, arg := range out {
		if arg == "" || strings.ContainsFunc(arg, func(r rune) bool {
			return !strings.ContainsRune("-_./:=,+@%", r) && !(r >= '0' && r <= '9') && !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') && r < 0x80
		}) {
			out[i] = "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
		}
	}
	return strings.Join(out, " ")
}

// run has p run a command as soon as its shell is ready for it. Only zsh says
// so: others get it in a moment, which their terminal keeps until then.
func (w *window) run(p *pane, command string) {
	if command == "" {
		return
	}
	p.pending = command
	time.AfterFunc(1500*time.Millisecond, func() {
		w.c.Post(func() {
			if p.shell != "zsh" {
				p.runPending()
			}
		})
	})
}

func (p *pane) runPending() {
	if p.pending != "" {
		p.types([]byte(p.pending + "\r"))
		p.pending = ""
	}
}

const (
	draftWidth  = 560
	draftRadius = 17 // for 8 on what is 8 in from its border
	draftHeight = 260
)

// The styles of the dialog's fields and buttons.
var (
	draftField  = s.Of(s.Width(s.Fill), s.MinWidth(0), s.FontSize(13), s.FixedLineHeight(20), s.TextColor(colorPrimary), s.PlaceholderColor(colorTertiary))
	draftButton = s.Of(
		s.Height(32), s.Padding(0, 14, 0, 14), s.Radius(draftRadius-1-8), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
		s.FontSize(13), s.FontWeight(s.Medium), s.FixedLineHeight(20),
	)
)

// draftView makes the dialog that saves a template: its name over a map of the
// panes, each a field with the command it runs.
func (w *window) draftView() {
	ui.DialogBase(w.drafting, func(backdrop, panel ui.Element) {
		d := w.draft
		name := func() string { return strings.TrimSpace(d.name.Get()) }
		save := func() {
			if strings.TrimSpace(d.name.Peek()) == "" {
				return
			}
			saveTemplate(d.template())
			w.drafting.Set(false)
			w.c.Announce("Template saved")
		}
		backdrop.Style(s.Justify(s.Start), s.Align(s.Center), s.Padding(72, 16, 16, 16))
		panel.Label("Save as Template").Style(raise,
			s.Width(draftWidth), s.MaxWidth(s.Percent(100)), s.Radius(draftRadius), s.BorderWidth(1), s.Overflow(s.Clip),
			s.BorderColor(raisedBorder), s.Background(raisedColor),
			s.Shadow(s.BoxShadow{Y: 16, Blur: 48, Color: s.LightDark(s.RGBA(0, 0, 0, 0.18), s.RGBA(0, 0, 0, 0.6))}),
			s.Direction(s.Vertical), s.Gap(0), s.Padding(0),
		)
		var field *ui.TextInputElement
		ui.Row().Style(s.Width(s.Fill), s.Height(48), s.Padding(0, 16, 0, 16), s.Gap(8), s.Align(s.Center), s.NoShrink(true), s.TextColor(colorTertiary)).Children(func() {
			stillIcon(templateIcon)
			field = ui.TextInputBase(d.name).Placeholder("Template name").OnSubmit(save)
			field.Label("Template name").Style(draftField, s.FontSize(15))
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(raisedBorder))
		ui.Box().Style(s.Width(s.Fill), s.Height(draftHeight), s.Padding(8, 8, 0, 8), s.MinHeight(0)).Children(func() {
			w.draftLayout(d, d.layout, save)
		})
		ui.Row().Style(s.Width(s.Fill), s.Padding(8), s.Gap(6), s.Justify(s.End), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			ui.ButtonBase().Style(draftButton, s.TextColor(colorSecondary), s.Hover(s.Background(glassHover), s.TextColor(colorPrimary))).
				OnClick(func() { w.drafting.Set(false) }).Children(func() { ui.Text("Cancel") })
			taken := func() bool {
				return slices.ContainsFunc(loadTemplates(), func(o template) bool { return o.Name == name() })
			}
			ui.ButtonBase().Disabled(func() bool { return name() == "" }).
				Style(draftButton, s.Background(colorPrimary), s.TextColor(raisedColor), s.Hover(s.Opacity(0.88)), s.Disabled(s.Opacity(0.4))).
				OnClick(save).Children(func() {
				ui.Text(func() string {
					if taken() {
						return "Replace Template"
					}
					return "Save Template"
				})
			})
		})
		field.Focus()
		field.SetTextSelection(0, len(d.name.Peek()))
	})
}

// draftLayout makes the map of l, whose panes share the room as they do.
func (w *window) draftLayout(d *draft, l *layout, save func()) {
	if l.pane != nil {
		cell := ui.Row().Style(
			fill, s.MinWidth(0), s.MinHeight(0), s.Padding(0, 12, 0, 12), s.Gap(8), s.Align(s.Center), s.Radius(draftRadius-1-8), s.Overflow(s.Clip),
			s.Background(glassHover), s.TextColor(colorTertiary),
		)
		var field *ui.TextInputElement
		cell.OnClick(func() { field.Focus() }).KeepFocus().Children(func() {
			drawProgram(l.pane.icon, awake)
			field = ui.TextInputBase(d.commands[l.pane]).Placeholder("Shell only").OnSubmit(save)
			field.Label("Command").Style(draftField)
		})
		return
	}
	box := ui.Row()
	if l.vertical {
		box = ui.Column()
	}
	box.Style(fill, s.MinWidth(0), s.MinHeight(0), s.Gap(paneGap)).Children(func() {
		// Enough of each to read its command.
		part := min(max(l.percent.Peek(), 30), 70)
		for _, side := range []struct {
			l    *layout
			part float32
		}{{l.first, part}, {l.second, 100 - part}} {
			size := s.Of(s.Width(0), s.Height(s.Fill))
			if l.vertical {
				size = s.Of(s.Height(0), s.Width(s.Fill))
			}
			ui.Box().Style(size, s.MinWidth(0), s.MinHeight(0), s.Grow(side.part)).Children(func() { w.draftLayout(d, side.l, save) })
		}
	})
}
