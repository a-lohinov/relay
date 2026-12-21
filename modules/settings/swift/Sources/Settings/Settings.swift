import AppKit
import SettingsKit
import SwiftUI

// Relay's settings window: an AppKit window hosting SwiftUI, with the pages
// and search of SettingsKit in a sidebar, as System Settings.

@MainActor func makeSettingsWindow() throws -> any SettingsWindow { NativeSettingsWindow() }

/// The values the window edits, telling Go of each change the user makes.
@MainActor @Observable
final class SettingsModel {
    var values: Values {
        didSet {
            guard !applying, values != oldValue, let onChange else { return }
            // Go may show other values in answer, which it can't while these
            // are being set.
            DispatchQueue.main.async { [values] in onChange(values) }
        }
    }
    var info: Info
    /// The page Go asks for, until the window shows it.
    var requestedPage: String?

    @ObservationIgnored var onChange: (@Sendable (Values) -> Void)?
    /// Set while Go's values are applied, which are no change of the user's.
    @ObservationIgnored private var applying = false

    init(values: Values, info: Info) {
        self.values = values
        self.info = info
    }

    func apply(_ values: Values, _ info: Info) {
        applying = true
        defer { applying = false }
        if self.values != values { self.values = values }
        if self.info != info { self.info = info }
    }
}

@MainActor
final class NativeSettingsWindow: SettingsWindow {
    private var model: SettingsModel?
    private var window: NSWindow?

    func show(values: Values, info: Info, page: String, onChange: @escaping @Sendable (Values) -> Void) {
        let model = self.model ?? SettingsModel(values: values, info: info)
        self.model = model
        model.onChange = onChange
        model.apply(values, info)
        if !page.isEmpty { model.requestedPage = page }
        let opening = window?.isVisible != true
        let window = self.window ?? makeWindow(model)
        self.window = window
        NSApp.activate(ignoringOtherApps: true)
        window.makeKeyAndOrderFront(nil)
        if opening {
            // The pages take the keys, not the search field: the arrows
            // choose one, and its row shows as chosen.
            DispatchQueue.main.async { focusSidebar(in: window) }
        }
    }

    private func makeWindow(_ model: SettingsModel) -> NSWindow {
        let host = NSHostingController(rootView: RelaySettings(model: model))
        // The view's toolbar and the page's title are the window's.
        host.sceneBridgingOptions = [.toolbars, .title]
        let window = PagesWindow(contentViewController: host)
        // As Apple has settings windows: no minimizing and no zooming.
        window.styleMask = [.titled, .closable, .resizable, .fullSizeContentView]
        window.collectionBehavior = [.fullScreenNone]
        window.standardWindowButton(.zoomButton)?.isEnabled = false
        window.toolbarStyle = .unified
        window.title = "Settings"
        window.isReleasedWhenClosed = false
        window.setContentSize(NSSize(width: 860, height: 640))
        window.contentMinSize = NSSize(width: 740, height: 480)
        window.center()
        window.setFrameAutosaveName("RelaySettingsPages")
        return window
    }
}

/// A window that Command-W closes: the app's menu has it close tabs.
final class PagesWindow: NSWindow {
    override func performKeyEquivalent(with event: NSEvent) -> Bool {
        if event.modifierFlags.intersection([.command, .shift, .option, .control]) == .command,
           event.charactersIgnoringModifiers == "w" {
            performClose(nil)
            return true
        }
        return super.performKeyEquivalent(with: event)
    }
}

/// Has the list of pages take the keys.
@MainActor
private func focusSidebar(in window: NSWindow) {
    func table(in view: NSView) -> NSTableView? {
        if let table = view as? NSTableView { return table }
        for child in view.subviews {
            if let found = table(in: child) { return found }
        }
        return nil
    }
    window.makeFirstResponder(window.contentView.flatMap(table))
}
