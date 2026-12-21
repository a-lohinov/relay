import AppKit

@MainActor func makeServices() throws -> any Services { NativeServices() }

@MainActor
final class NativeServices: Services {
    private var provider: Provider?

    func start(onOpen: @escaping @Sendable (String, [String]) -> Void) {
        let provider = Provider(onOpen: onOpen)
        self.provider = provider // NSApp keeps no hold of it
        NSApp.servicesProvider = provider
    }
}

/// Its methods are the NSMessage of the items.
private final class Provider: NSObject {
    let onOpen: @Sendable (String, [String]) -> Void

    init(onOpen: @escaping @Sendable (String, [String]) -> Void) { self.onOpen = onOpen }

    @objc func newTab(_ pasteboard: NSPasteboard, userData: String, error: AutoreleasingUnsafeMutablePointer<NSString>) {
        open("tab", pasteboard, error)
    }

    @objc func newProject(_ pasteboard: NSPasteboard, userData: String, error: AutoreleasingUnsafeMutablePointer<NSString>) {
        open("project", pasteboard, error)
    }

    private func open(_ kind: String, _ pasteboard: NSPasteboard, _ error: AutoreleasingUnsafeMutablePointer<NSString>) {
        let urls = pasteboard.readObjects(forClasses: [NSURL.self], options: [.urlReadingFileURLsOnly: true]) as? [URL] ?? []
        guard !urls.isEmpty else {
            error.pointee = "Choose a folder, then try again."
            return
        }
        onOpen(kind, urls.map(\.path))
    }
}
