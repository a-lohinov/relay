import AppKit
import SettingsKit
import SwiftUI

/// The settings of Relay.
struct RelaySettings: SettingsContainer {
    @Bindable var model: SettingsModel
    @State private var restoring = false

    var body: some View {
        SettingsHost(container: self) { context in
            SettingsSplit(context: context, requestedPage: $model.requestedPage)
        }
        .confirmationDialog("Restore all settings to their defaults?", isPresented: $restoring) {
            Button("Restore Defaults", role: .destructive) { model.values = model.info.defaults }
        } message: {
            Text("Your projects and open tabs aren’t affected.")
        }
    }

    var settingsBody: some SettingsContent {
        SettingsSection {
            general
            appearance
            notifications
        }
        SettingsSection {
            terminal
            shell
            tools
        }
        SettingsSection {
            shortcuts
            about
        }
    }

    // MARK: General

    private var general: some SettingsContent {
        SettingsPage("General", systemImage: "settings") {
            PageIntroduction(title: "General", symbol: "settings")
            SettingsSection("Startup") {
                Toggle("Open Relay at login", isOn: $model.values.openAtLogin)
                    .indexed("Open Relay at login", tags: ["startup", "launch", "login item"])
                Toggle(isOn: $model.values.restoreTabs) {
                    Text("Restore tabs from the last time")
                    Text("Windows, sessions, and panes come back in the same folders.")
                }
                .indexed("Restore tabs from the last time", tags: ["startup", "launch", "tabs", "reopen", "panes"])
                Toggle(isOn: $model.values.keepRunning) {
                    Text("Keep programs running after Relay quits")
                    Text("Relay shows them again when it opens. Closing a tab or window still ends them. Applies to new tabs.")
                }
                .disabled(!model.values.restoreTabs)
                .indexed("Keep programs running after Relay quits", tags: ["background", "server", "persist", "tmux", "quit", "update", "restart"])
                Toggle(isOn: $model.values.restoreAgents) {
                    Text("Resume agents’ conversations")
                    Text("After a restart of the Mac, Claude Code and Codex go on from where they were, without starting to work by themselves.")
                }
                .disabled(!model.values.restoreTabs)
                .indexed("Resume agents’ conversations", tags: ["startup", "launch", "claude", "codex", "session", "restore", "reopen"])
                Picker("New windows open with", selection: $model.values.tabAtLaunch) {
                    Text("A New Tab").tag(true)
                    Text("Start Screen").tag(false)
                }
                .indexed("New windows open with", tags: ["startup", "launch", "empty", "start screen"])
            }
            SettingsSection("New Tabs") {
                Picker(selection: $model.values.folder) {
                    Text("Home Folder").tag(Folder.folderHome)
                    Text("Current Tab’s Folder").tag(Folder.folderCurrent)
                    Text("Other Folder").tag(Folder.folderCustom)
                } label: {
                    Text("Start in")
                    Text("Tabs in a project always start in the project’s folder.")
                }
                .indexed("Start in", tags: ["working directory", "folder", "path", "cwd"])
                FolderRow(path: $model.values.customFolder)
                    .disabled(model.values.folder != .folderCustom)
                    .indexed("Other Folder", tags: ["working directory", "folder", "path"])
            }
            SettingsSection("Closing") {
                Toggle(isOn: $model.values.confirmClose) {
                    Text("Ask before closing running commands")
                    Text("Applies to tabs, windows, and quitting Relay. Works with zsh.")
                }
                .indexed("Ask before closing running commands", tags: ["confirm", "close", "quit", "process"])
                Toggle("Close the window with its last tab", isOn: $model.values.closeWithLastTab)
                    .indexed("Close the window with its last tab", tags: ["close", "window", "empty"])
            }
            SettingsSection("Updates") {
                Toggle(isOn: $model.values.autoUpdate) {
                    Text("Check for updates automatically")
                    Text("Relay asks GitHub for a new version once a day.")
                }
                .indexed("Check for updates automatically", tags: ["version", "release", "upgrade"])
                Toggle(isOn: $model.values.updateUnseen) {
                    Text("Install updates while Relay is out of sight")
                    Text("Relay restarts when none of its windows shows and nothing would be interrupted.")
                }
                .disabled(!model.values.autoUpdate)
                .indexed("Install updates while Relay is out of sight", tags: ["version", "release", "upgrade", "automatic", "background"])
            }
            SettingsSection {
                Button("Restore Defaults…", role: .destructive) { restoring = true }
                    .disabled(model.values == model.info.defaults)
                .indexed("Restore Defaults", tags: ["reset"])
            }
        }
    }

    // MARK: Appearance

    private var appearance: some SettingsContent {
        SettingsPage("Appearance", systemImage: "palette") {
            PageIntroduction(title: "Appearance", symbol: "palette")
            SettingsSection("Appearance") {
                AppearancePicker(selection: $model.values.appearance)
                    .indexed("Appearance", tags: ["theme", "light", "dark", "system", "color scheme"])
            }
            SettingsSection("Interface Style") {
                VStack(spacing: 4) {
                    InterfaceStylePicker(selection: $model.values.interfaceStyle)
                    Text("Glass lets the desktop show, blurred, through Relay’s windows.")
                        .font(.callout)
                        .foregroundStyle(.secondary)
                        .padding(.bottom, 4)
                }
                    .indexed("Interface Style", tags: ["liquid glass", "classic", "flat", "sidebar", "theme", "translucent", "vibrancy", "transparency", "blur", "opacity"])
            }
            SettingsSection("Window") {
                Toggle(isOn: $model.values.showFolder) {
                    Text("Show folder in tab names")
                    Text("For example, “zsh ~” instead of “zsh”.")
                }
                .indexed("Show folder in tab names", tags: ["sidebar", "tab", "title", "path"])
            }
            SettingsSection("Terminal Colors") {
                themePicker("Light theme", "Used while Relay is light.", $model.values.lightTheme, model.info.lightThemes)
                    .indexed("Light theme", tags: ["colors", "palette", "ghostty"])
                themePicker("Dark theme", "Used while Relay is dark.", $model.values.darkTheme, model.info.darkThemes)
                    .indexed("Dark theme", tags: ["colors", "palette", "ghostty"])
            }
        }
    }

    private func themePicker(_ title: String, _ detail: String, _ selection: Binding<String>, _ names: [String]) -> some View {
        Picker(selection: selection) {
            Text("Relay").tag("")
            Divider()
            ForEach(names, id: \.self) { Text($0).tag($0) }
        } label: {
            Text(title)
            Text(detail)
        }
    }

    // MARK: Terminal

    private var terminal: some SettingsContent {
        SettingsPage("Terminal", systemImage: "terminal") {
            PageIntroduction(title: "Terminal", symbol: "terminal")
            SettingsSection("Text") {
                Picker("Font", selection: $model.values.fontFamily) {
                    Text("System Monospaced").tag("")
                    Divider()
                    ForEach(Self.fonts, id: \.self) { Text($0).tag($0) }
                }
                .indexed("Font", tags: ["typeface", "family", "monospace"])
                stepper("Font size", "\(Int(model.values.fontSize)) pt", $model.values.fontSize, 8...32, 1)
                .indexed("Font size", tags: ["text", "zoom"])
                stepper("Line height", model.values.lineHeight.formatted(.number.precision(.fractionLength(1))) + "×",
                        $model.values.lineHeight, 1...2, 0.1)
                .indexed("Line height", tags: ["spacing", "leading"])
                Toggle("Thicker strokes", isOn: $model.values.thickenFont)
                    .indexed("Thicker strokes", tags: ["bold", "smoothing", "weight"])
            }
            SettingsSection("Cursor") {
                Picker("Shape", selection: $model.values.cursor) {
                    Text("Block").tag(Cursor.cursorBlock)
                    Text("Bar").tag(Cursor.cursorBar)
                    Text("Underline").tag(Cursor.cursorUnderline)
                }
                .pickerStyle(.segmented)
                .indexed("Cursor shape", tags: ["caret", "block", "bar", "underline"])
                Toggle("Blinking", isOn: $model.values.cursorBlink)
                    .indexed("Blinking cursor", tags: ["caret", "blink"])
            }
            SettingsSection("Mouse and Trackpad") {
                LabeledContent("Scroll speed") {
                    Slider(value: $model.values.scrollSpeed, in: 0.25...4) {
                        EmptyView()
                    } minimumValueLabel: {
                        Text("Slow").foregroundStyle(.secondary)
                    } maximumValueLabel: {
                        Text("Fast").foregroundStyle(.secondary)
                    }
                    .frame(width: 240)
                }
                .indexed("Scroll speed", tags: ["wheel", "trackpad"])
                Picker("Right-click", selection: $model.values.rightClick) {
                    Text("Shows Menu").tag(RightClick.rightClickMenu)
                    Text("Pastes").tag(RightClick.rightClickPaste)
                    Text("Copies Selection or Pastes").tag(RightClick.rightClickCopyOrPaste)
                }
                .indexed("Right-click", tags: ["mouse", "context menu", "paste"])
                Toggle("Copy text when selected", isOn: $model.values.copyOnSelect)
                    .indexed("Copy text when selected", tags: ["clipboard", "selection"])
            }
        }
    }

    // MARK: Shell

    private var shell: some SettingsContent {
        SettingsPage("Shell", systemImage: "code") {
            PageIntroduction(title: "Shell", summary: "Changes apply to new tabs.",
                             symbol: "code")
            SettingsSection("Program") {
                Picker("Shell", selection: $model.values.shell) {
                    Text("Login Shell (\(model.info.loginShell))").tag("")
                    Divider()
                    ForEach(model.info.shells, id: \.self) { Text($0).tag($0) }
                }
                .indexed("Shell", tags: ["zsh", "bash", "fish", "command"])
                Picker("Scrollback per tab", selection: $model.values.scrollbackMB) {
                    ForEach([1, 10, 50, 100, 500], id: \.self) { Text("\($0) MB").tag($0) }
                }
                .indexed("Scrollback per tab", tags: ["history", "buffer", "memory", "lines"])
            }
            SettingsSection("Keyboard") {
                Toggle(isOn: $model.values.optionAsAlt) {
                    Text("Use Option as Alt")
                    Text("Programs get Option as the Alt key. Option no longer types special characters.")
                }
                .indexed("Use Option as Alt", tags: ["meta", "keyboard", "modifier"])
            }
            SettingsSection("Privacy") {
                Picker(selection: $model.values.clipboardRead) {
                    Text("Ask").tag(ClipboardRead.clipboardReadAsk)
                    Text("Allow").tag(ClipboardRead.clipboardReadAllow)
                    Text("Don’t Allow").tag(ClipboardRead.clipboardReadDeny)
                } label: {
                    Text("Programs reading the clipboard")
                    Text("The clipboard can hold passwords and other private text.")
                }
                .indexed("Programs reading the clipboard", tags: ["privacy", "security", "osc 52", "paste"])
            }
        }
    }

    private func stepper(_ title: String, _ shown: String, _ value: Binding<Double>, _ range: ClosedRange<Double>, _ step: Double) -> some View {
        LabeledContent(title) {
            HStack(spacing: 8) {
                Text(shown).monospacedDigit()
                Stepper(title, value: value, in: range, step: step).labelsHidden()
            }
        }
    }

    /// The families of fixed-width fonts.
    private static let fonts: [String] = NSFontManager.shared.availableFontFamilies.filter { family in
        guard !family.hasPrefix("."),
              let font = NSFontManager.shared.font(withFamily: family, traits: [], weight: 5, size: 13)
        else { return false }
        return font.isFixedPitch
    }

    // MARK: Notifications

    private var notifications: some SettingsContent {
        SettingsPage("Notifications", systemImage: "bell") {
            PageIntroduction(title: "Notifications", symbol: "bell")
            SettingsSection("Agents") {
                Toggle(isOn: $model.values.agentNotifications) {
                    Text("Notify when an agent finishes or needs you")
                    Text("Only when you aren’t looking at its tab.")
                }
                .indexed("Notify when an agent finishes or needs you", tags: ["alerts", "banner", "permission", "question", "error", "claude", "codex"])
                Toggle(isOn: $model.values.dockBadge) {
                    Text("Show waiting tabs on the Dock icon")
                    Text("Counts those that need an answer or have news. Muted tabs don’t count.")
                }
                .indexed("Show waiting tabs on the Dock icon", tags: ["badge", "count", "unread"])
                Toggle(isOn: $model.values.menuBarAgents) {
                    Text("Show agents in the menu bar")
                    Text("While any run: which wait for you, which work, and for how long.")
                }
                .indexed("Show agents in the menu bar", tags: ["status", "icon", "overview", "claude", "codex"])
            }
            SettingsSection("Programs") {
                Toggle(isOn: $model.values.notifications) {
                    Text("Show notifications from programs")
                    Text("Only when you aren’t looking at the program’s tab.")
                }
                .indexed("Show notifications from programs", tags: ["alerts", "banner"])
                Button("Open Notification Settings…") {
                    if let url = URL(string: "x-apple.systempreferences:com.apple.Notifications-Settings.extension") {
                        NSWorkspace.shared.open(url)
                    }
                }
                .indexed("Open Notification Settings", tags: ["system settings", "permission"])
            }
            SettingsSection("Commands") {
                Toggle(isOn: $model.values.commandNotifications) {
                    Text("Notify when a long command ends")
                    Text("After 10 seconds or more, when you aren’t looking at its tab. Works with zsh.")
                }
                .indexed("Notify when a long command ends", tags: ["alerts", "banner", "build", "tests", "finished", "failed", "exit code"])
            }
            SettingsSection("Terminal Bell") {
                Toggle(isOn: $model.values.bellSound) {
                    Text("Play the alert sound")
                    Text("Programs ring the bell to get your attention.")
                }
                    .indexed("Play the alert sound", tags: ["bell", "beep", "sound"])
                Toggle("Bounce the Dock icon in the background", isOn: $model.values.bellBounce)
                    .indexed("Bounce the Dock icon", tags: ["bell", "dock"])
            }
        }
    }

    // MARK: AI Tools

    private var tools: some SettingsContent {
        SettingsPage("AI Tools", systemImage: "gauge") {
            PageIntroduction(title: "AI Tools", symbol: "gauge")
            SettingsSection("Title Bar") {
                Toggle("Show AI tools", isOn: Binding { !model.values.hideTools } set: { model.values.hideTools = !$0 })
                    .indexed("Show AI tools", tags: ["usage", "limits", "quota", "indicator", "cli"])
            }
            SettingsSection("Installed Tools") {
                Group {
                    if model.info.tools.isEmpty {
                        Text("Relay found no AI tools on this Mac.").foregroundStyle(.secondary)
                    }
                    ForEach(model.info.tools, id: \.name) { tool in
                        Toggle(isOn: shows(tool.name)) {
                            HStack(spacing: 10) {
                                ToolLogo(svg: tool.logo)
                                VStack(alignment: .leading, spacing: 2) {
                                    Text(tool.name)
                                    if !tool.detail.isEmpty {
                                        Text(tool.detail).font(.subheadline).foregroundStyle(.secondary)
                                    }
                                }
                            }
                        }
                        .disabled(model.values.hideTools)
                    }
                }
                .indexed("Installed Tools", tags: ["ai", "cli"] + model.info.tools.map(\.name))
            }
            SettingsSection("Working in Relay") {
                Picker(selection: $model.values.agentControl) {
                    Text("Panes They Opened").tag(AgentControl.agentControlOwn)
                    Text("All Panes").tag(AgentControl.agentControlAll)
                    Text("No Panes").tag(AgentControl.agentControlNone)
                } label: {
                    Text("Agents can control")
                    Text("Agents can open a pane beside theirs, run a command there, read its output, and type into it.")
                }
                .indexed("Agents can control", tags: ["ai", "claude", "codex", "command", "automation", "security", "permission", "relay run"])
                Toggle(isOn: $model.values.agentSkill) {
                    Text("Teach Claude Code and Codex to use panes")
                    Text("Adds a skill to ~/.claude/skills and ~/.agents/skills. Turning this off removes it.")
                }
                .indexed("Teach Claude Code and Codex to use panes", tags: ["ai", "claude", "codex", "skill", "instructions", "automation"])
            }
            SettingsSection("Claude Code") {
                Toggle(isOn: $model.values.claudeLimits) {
                    Text("Show usage limits")
                    Text("Adds a status line to Claude Code’s settings file that passes its limits to Relay. Turning this off removes it.")
                }
                .indexed("Claude Code usage limits", tags: ["anthropic", "quota", "rate limit", "status line", "ai"])
            }
        }
    }

    /// Whether the tool of name shows, which the values keep as those hidden.
    private func shows(_ name: String) -> Binding<Bool> {
        Binding {
            !model.values.hiddenTools.split(separator: "\n").contains(Substring(name))
        } set: { shown in
            var names = model.values.hiddenTools.split(separator: "\n").map(String.init).filter { $0 != name }
            if !shown { names.append(name) }
            model.values.hiddenTools = names.joined(separator: "\n")
        }
    }

    // MARK: Shortcuts

    private var shortcuts: some SettingsContent {
        SettingsPage("Shortcuts", systemImage: "command") {
            PageIntroduction(title: "Shortcuts", summary: "Shortcuts work in any keyboard layout.", symbol: "command")
            SettingsSection("From Any App") {
                LabeledContent {
                    HotkeyField(keys: $model.values.hotkey)
                } label: {
                    Text("Show or hide Relay")
                    Text("Brings Relay to the front of the desktop you’re on.")
                }
                .indexed("Show or hide Relay", tags: ["keyboard", "hotkey", "global", "front"])
                LabeledContent {
                    HotkeyField(keys: $model.values.quickHotkey)
                } label: {
                    Text("Show or hide the quick terminal")
                    Text("Opens a terminal over any app, full-screen ones too.")
                }
                .indexed("Show or hide the quick terminal", tags: ["keyboard", "hotkey", "global", "quick terminal", "quake", "drop down", "panel"])
            }
            SettingsSection("Tabs and Windows") { shortcutRows("Tabs and Windows") }
            SettingsSection("Panes") { shortcutRows("Panes") }
            SettingsSection("Terminal") { shortcutRows("Terminal") }
            SettingsSection("View") { shortcutRows("View") }
        }
    }

    private func shortcutRows(_ section: String) -> some View {
        ForEach(model.info.shortcuts.filter { $0.section == section }, id: \.self) { shortcut in
            LabeledContent(shortcut.label) {
                Text(shortcut.keys).monospacedDigit()
            }
        }
        .indexed("\(section) Shortcuts", tags: ["keyboard", "hotkey"] + model.info.shortcuts.filter { $0.section == section }.map(\.label))
    }

    // MARK: About

    private var about: some SettingsContent {
        SettingsPage("About Relay", systemImage: "info") {
            SettingsSection {
                VStack(alignment: .leading, spacing: 12) {
                    Image(nsImage: NSApp.applicationIconImage)
                        .resizable()
                        .frame(width: 48, height: 48)
                        .accessibilityHidden(true)
                    VStack(alignment: .leading, spacing: 4) {
                        Text("Relay").font(.title2).accessibilityAddTraits(.isHeader)
                        Text("A terminal for Mac.").font(.subheadline).foregroundStyle(.secondary)
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .listRowInsets(EdgeInsets(top: 16, leading: 16, bottom: 16, trailing: 16))
                .indexed("About Relay", tags: ["version"])
            }
            SettingsSection("Details") {
                LabeledContent("Version", value: model.info.version.isEmpty ? "Development" : model.info.version)
                    .textSelection(.enabled)
                    .indexed("Version", tags: ["build", "release"])
                LabeledContent("Terminal engine", value: model.info.engine)
                    .indexed("Terminal engine", tags: ["ghostty", "libghostty"])
                LabeledContent("macOS", value: Self.system)
                    .textSelection(.enabled)
                    .indexed("macOS version", tags: ["system"])
            }
            SettingsSection("Licenses") {
                ForEach(model.info.libraries, id: \.self) { LibraryRow(library: $0) }
                    .indexed("Licenses", tags: ["open source", "acknowledgements", "credits"] + model.info.libraries.map(\.name))
            }
        }
    }

    private static let system: String = {
        let v = ProcessInfo.processInfo.operatingSystemVersion
        return v.patchVersion == 0 ? "\(v.majorVersion).\(v.minorVersion)" : "\(v.majorVersion).\(v.minorVersion).\(v.patchVersion)"
    }()
}

/// A library, and the text of its license once opened.
struct LibraryRow: View {
    let library: Library
    @State private var open = false

    var body: some View {
        DisclosureGroup(isExpanded: $open) {
            Text(library.text)
                .font(.caption.monospaced())
                .foregroundStyle(.secondary)
                .textSelection(.enabled)
                .frame(maxWidth: .infinity, alignment: .leading)
        } label: {
            LabeledContent(library.name, value: library.license)
                .contentShape(Rectangle())
                .onTapGesture { open.toggle() }
        }
    }
}

/// A folder and a button choosing another.
struct FolderRow: View {
    @Binding var path: String

    var body: some View {
        LabeledContent("Folder") {
            HStack(spacing: 8) {
                Text(path.isEmpty ? "None" : (path as NSString).abbreviatingWithTildeInPath)
                    .lineLimit(1)
                    .truncationMode(.middle)
                Button("Choose…", action: choose)
            }
        }
    }

    private func choose() {
        let panel = NSOpenPanel()
        panel.canChooseDirectories = true
        panel.canChooseFiles = false
        panel.canCreateDirectories = true
        panel.prompt = "Choose"
        panel.message = "Choose the folder new tabs start in."
        if !path.isEmpty { panel.directoryURL = URL(fileURLWithPath: path) }
        if panel.runModal() == .OK, let url = panel.url { path = url.path }
    }
}

/// The appearances as small windows to choose from.
struct AppearancePicker: View {
    @Binding var selection: Appearance

    var body: some View {
        PictureChoices(selection: $selection, options: [
            (.appearanceSystem, "System"), (.appearanceLight, "Light"), (.appearanceDark, "Dark"),
        ]) { appearance in
            switch appearance {
            case .appearanceLight: MiniWindow(dark: false)
            case .appearanceDark: MiniWindow(dark: true)
            case .appearanceSystem:
                MiniWindow(dark: false).overlay {
                    MiniWindow(dark: true).mask {
                        HStack(spacing: 0) {
                            Color.clear
                            Color.black
                        }
                    }
                }
            }
        }
    }
}

/// The interface styles, each as the row of a chosen tab.
struct InterfaceStylePicker: View {
    @Binding var selection: InterfaceStyle

    var body: some View {
        PictureChoices(selection: $selection, options: [
            (.interfaceStyleClassic, "Classic"), (.interfaceStyleGlass, "Glass"),
        ]) { MiniRow(glass: $0 == .interfaceStyleGlass) }
    }
}

/// Options to choose from by their pictures.
struct PictureChoices<Option: Hashable, Picture: View>: View {
    @Binding var selection: Option
    let options: [(Option, String)]
    @ViewBuilder let picture: (Option) -> Picture

    var body: some View {
        HStack(spacing: 20) {
            ForEach(options, id: \.0) { option, name in
                let chosen = selection == option
                Button { selection = option } label: {
                    VStack(spacing: 8) {
                        picture(option)
                            .frame(width: 104, height: 68)
                            .clipShape(.rect(cornerRadius: 8, style: .continuous))
                            .overlay {
                                RoundedRectangle(cornerRadius: 8, style: .continuous).strokeBorder(.separator)
                            }
                            .padding(3)
                            .overlay {
                                RoundedRectangle(cornerRadius: 11, style: .continuous)
                                    .strokeBorder(chosen ? Color.accentColor : .clear, lineWidth: 2.5)
                            }
                        Text(name)
                            .fontWeight(chosen ? .medium : .regular)
                            .foregroundStyle(chosen ? .primary : .secondary)
                    }
                    .contentShape(.rect)
                }
                .buttonStyle(.plain)
                .accessibilityAddTraits(chosen ? .isSelected : [])
            }
        }
        .frame(maxWidth: .infinity)
        .padding(.vertical, 6)
    }
}

/// The row of a chosen tab in small, flat or of glass, over the sidebar.
struct MiniRow: View {
    let glass: Bool
    @Environment(\.colorScheme) private var scheme

    private var dark: Bool { scheme == .dark }
    private var ink: Color { dark ? .white : .black }

    var body: some View {
        HStack(spacing: 6) {
            RoundedRectangle(cornerRadius: 3.5, style: .continuous)
                .fill(Color(white: dark ? 0.32 : 0.2).gradient)
                .overlay { RoundedRectangle(cornerRadius: 3.5, style: .continuous).strokeBorder(.white.opacity(0.18)) }
                .frame(width: 15, height: 12)
            Capsule().fill(ink.opacity(0.45)).frame(width: 30, height: 4)
            Spacer(minLength: 0)
        }
        .padding(.leading, 8)
        .frame(width: 82, height: 26)
        .background {
            Capsule()
                .fill(fill)
                .overlay { Capsule().strokeBorder(rim, lineWidth: 1) }
                .shadow(color: .black.opacity(glass ? 0.22 : dark ? 0 : 0.08), radius: glass ? 4 : 1.5, y: glass ? 2 : 1)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background { backdrop }
    }

    /// The sidebar behind the row: plain, or with the desktop in it.
    @ViewBuilder private var backdrop: some View {
        if glass {
            LinearGradient(
                colors: [Color(red: 0.45, green: 0.55, blue: 0.95), Color(red: 0.75, green: 0.5, blue: 0.85), Color(red: 0.95, green: 0.65, blue: 0.5)],
                startPoint: .topLeading, endPoint: .bottomTrailing
            )
            .overlay(dark ? Color.black.opacity(0.6) : Color.white.opacity(0.55))
        } else {
            Color(white: dark ? 0.11 : 0.94)
        }
    }

    private var fill: AnyShapeStyle {
        if !glass { return AnyShapeStyle(Color(white: dark ? 0.2 : 1)) }
        let stops: [Double] = dark ? [0.17, 0.07] : [0.55, 0.95]
        return AnyShapeStyle(LinearGradient(colors: stops.map { .white.opacity($0) }, startPoint: .top, endPoint: .bottom))
    }

    private var rim: AnyShapeStyle {
        if !glass { return AnyShapeStyle(ink.opacity(dark ? 0.14 : 0.1)) }
        let stops: [Color] = dark
            ? [.white.opacity(0.42), .white.opacity(0.06), .white.opacity(0.5)]
            : [.black.opacity(0.08), .black.opacity(0.24), .black.opacity(0.12)]
        return AnyShapeStyle(LinearGradient(colors: stops, startPoint: .top, endPoint: .bottom))
    }
}

/// Relay's window in small: the sidebar's tabs and the terminal's card.
struct MiniWindow: View {
    let dark: Bool

    private var canvas: Color { Color(white: dark ? 0.09 : 0.93) }
    private var card: Color { Color(white: dark ? 0.04 : 1) }
    private var ink: Color { dark ? .white : .black }

    var body: some View {
        HStack(spacing: 4) {
            VStack(alignment: .leading, spacing: 4) {
                HStack(spacing: 2.5) {
                    ForEach([Color.red, .yellow, .green], id: \.self) { Circle().fill($0).frame(width: 4, height: 4) }
                }
                .padding(.bottom, 3)
                Capsule().fill(ink.opacity(0.18)).frame(height: 7)
                Capsule().fill(ink.opacity(0.08)).frame(height: 7)
                Spacer(minLength: 0)
            }
            .frame(width: 26)
            .padding(.top, 3)
            .padding(.leading, 3)
            VStack(alignment: .leading, spacing: 4) {
                Capsule().fill(ink.opacity(0.5)).frame(width: 26, height: 3)
                Capsule().fill(ink.opacity(0.25)).frame(width: 38, height: 3)
                Capsule().fill(ink.opacity(0.25)).frame(width: 18, height: 3)
                Spacer(minLength: 0)
            }
            .padding(7)
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .leading)
            .background(card, in: .rect(cornerRadius: 5, style: .continuous))
        }
        .padding(4)
        .background(canvas)
    }
}

/// The logo of an AI tool, in its own colors or, without any, the text's.
private struct ToolLogo: View {
    let svg: String

    var body: some View {
        Group {
            if let image {
                Image(nsImage: image).resizable().scaledToFit()
            } else {
                LineIcon(name: "terminal", size: 18)
            }
        }
        .frame(width: 18, height: 18)
        .accessibilityHidden(true)
    }

    private var image: NSImage? {
        guard !svg.isEmpty, let image = NSImage(data: Data(svg.utf8)) else { return nil }
        image.isTemplate = svg.contains("currentColor")
        return image
    }
}
