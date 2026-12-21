import AppKit

@MainActor func makeAccessibility() throws -> any Accessibility { NativeAccessibility() }

@MainActor
final class NativeAccessibility: Accessibility {
    private var observers: [any NSObjectProtocol] = []

    func increaseContrast() -> Bool { NSWorkspace.shared.accessibilityDisplayShouldIncreaseContrast }

    func watch(onChange: @escaping @Sendable () -> Void) {
        observers.append(NSWorkspace.shared.notificationCenter.addObserver(
            forName: NSWorkspace.accessibilityDisplayOptionsDidChangeNotification, object: nil, queue: .main
        ) { _ in onChange() })
    }
}
