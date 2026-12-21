import AppKit

@MainActor func makeShortcuts() throws -> any Shortcuts { NativeShortcuts() }

@MainActor
final class NativeShortcuts: Shortcuts {
    private var monitor: Any?
    private var optionAsAlt = false

    func start() {
        guard monitor == nil else { return }
        // Before the menus and the views see them, so that both agree.
        monitor = NSEvent.addLocalMonitorForEvents(matching: [.keyDown, .keyUp]) { [weak self] event in
            MainActor.assumeIsolated { latinShortcut(event, optionAsAlt: self?.optionAsAlt ?? false) }
        }
    }

    func setOptionAsAlt(on: Bool) { optionAsAlt = on }
}
