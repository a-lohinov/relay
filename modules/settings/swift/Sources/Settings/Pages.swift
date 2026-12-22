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
        SettingsPage("General", systemImage: "gearshape") {
            PageIntroduction(title: "General", summary: "Choose how Relay starts, and what happens when you open and close tabs.", symbol: "gearshape")
            SettingsSection("Startup") {
                Toggle("Open Relay at login", isOn: $model.values.openAtLogin)
                    .indexed("Open Relay at login", tags: ["startup", "launch", "login item"])
                Toggle(isOn: $model.values.restoreTabs) {
                    Text("Restore tabs from the last time")
                    Text("Shells start again in the same folders. Running programs and output aren’t restored.")
                }
                .indexed("Restore tabs from the last time", tags: ["startup", "launch", "session", "reopen", "panes"])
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
        SettingsPage("Appearance", systemImage: "paintpalette") {
            PageIntroduction(title: "Appearance", summary: "Choose how Relay’s windows and the terminal’s colors look.", symbol: "paintpalette")
            SettingsSection("Appearance") {
                AppearancePicker(selection: $model.values.appearance)
                    .indexed("Appearance", tags: ["theme", "light", "dark", "system", "color scheme"])
            }
            SettingsSection("Window") {
                Toggle(isOn: $model.values.translucent) {
                    Text("Translucent background")
                    Text("Shows the desktop, blurred, behind Relay’s windows.")
                }
                .indexed("Translucent background", tags: ["vibrancy", "transparency", "blur", "opacity"])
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
        SettingsPage("Terminal", systemImage: "terminal.fill") {
            PageIntroduction(title: "Terminal", summary: "Set the terminal’s text and cursor, and how it responds to the mouse.", symbol: "terminal.fill")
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
        SettingsPage("Shell", systemImage: "chevron.left.forwardslash.chevron.right") {
            PageIntroduction(title: "Shell", summary: "Choose what runs in a tab and what it can use. Changes apply to new tabs.",
                             symbol: "chevron.left.forwardslash.chevron.right")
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
        SettingsPage("Notifications", systemImage: "bell.badge") {
            PageIntroduction(title: "Notifications", summary: "Choose how programs get your attention.", symbol: "bell.badge")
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
        SettingsPage("AI Tools", systemImage: "gauge.with.dots.needle.50percent") {
            PageIntroduction(title: "AI Tools", summary: "See the AI tools installed on this Mac, and how much of their limits you have used, below the terminal.",
                             symbol: "gauge.with.dots.needle.50percent")
            SettingsSection("Below the Terminal") {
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
                                    Text(tool.detail).font(.subheadline).foregroundStyle(.secondary)
                                }
                            }
                        }
                        .disabled(model.values.hideTools)
                    }
                }
                .indexed("Installed Tools", tags: ["ai", "cli"] + model.info.tools.map(\.name))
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
            PageIntroduction(title: "Shortcuts", summary: "Work with tabs, windows, and text from the keyboard, in any keyboard layout.", symbol: "command")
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
        SettingsPage("About Relay", systemImage: "info.circle") {
            SettingsSection {
                VStack(alignment: .leading, spacing: 12) {
                    Image(nsImage: NSApp.applicationIconImage)
                        .resizable()
                        .frame(width: 48, height: 48)
                        .accessibilityHidden(true)
                    VStack(alignment: .leading, spacing: 4) {
                        Text("Relay").font(.title2.bold()).accessibilityAddTraits(.isHeader)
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

    private static let options: [(Appearance, String)] = [
        (.appearanceSystem, "System"), (.appearanceLight, "Light"), (.appearanceDark, "Dark"),
    ]

    var body: some View {
        HStack(spacing: 20) {
            ForEach(Self.options, id: \.0) { appearance, name in
                let chosen = selection == appearance
                Button { selection = appearance } label: {
                    VStack(spacing: 8) {
                        preview(appearance)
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
                            .fontWeight(chosen ? .semibold : .regular)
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

    @ViewBuilder private func preview(_ appearance: Appearance) -> some View {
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
                Image(systemName: "terminal").resizable().scaledToFit()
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
