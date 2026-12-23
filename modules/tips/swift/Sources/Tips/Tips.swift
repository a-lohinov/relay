import AppKit

@MainActor func makeTooltips() throws -> any Tooltips { SystemTooltips() }

@MainActor final class SystemTooltips: Tooltips {
    private var target: TipTarget?
    private var monitor: Any?
    /// Counts the pointer's comings and goings, for a late one to tell.
    private var turn = 0

    func show(win: NSWindow, rect: CGRect, text: String) {
        turn += 1
        // Told that the pointer left, AppKit shows the next tooltip sooner.
        target?.pointer(.mouseExited)
        remove()
        guard let content = win.contentView else { return }
        let t = TipTarget(frame: rect)
        t.text = text
        content.addSubview(t)
        _ = t.addToolTip(t.bounds, owner: t, userData: nil)
        t.pointer(.mouseEntered)
        target = t
        monitor = NSEvent.addLocalMonitorForEvents(matching: [
            .leftMouseDown, .rightMouseDown, .otherMouseDown, .scrollWheel, .keyDown,
        ]) { [weak self] event in
            MainActor.assumeIsolated { self?.remove() }
            return event
        }
    }

    func hide() {
        turn += 1
        let left = turn
        // The pointer may be on its way to the next button of a row.
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.1) { [weak self] in
            guard let self, self.turn == left else { return }
            self.remove()
        }
    }

    /// Takes the tooltip away at once, where AppKit would leave it for a
    /// second once told that the pointer left.
    private func remove() {
        if let monitor { NSEvent.removeMonitor(monitor) }
        monitor = nil
        target?.removeAllToolTips()
        target?.removeFromSuperview()
        target = nil
    }
}

/// An unseen view where the pointer is, which AppKit shows the tooltip of. It
/// takes no events.
@MainActor private final class TipTarget: NSView, NSViewToolTipOwner {
    var text = ""
    /// The area whose events AppKit times the tooltip by.
    private var area: NSTrackingArea?

    override func hitTest(_ point: NSPoint) -> NSView? { nil }
    override func isAccessibilityElement() -> Bool { false }

    override func addTrackingArea(_ trackingArea: NSTrackingArea) {
        area = trackingArea
        super.addTrackingArea(trackingArea)
    }

    /// Tells AppKit that the pointer came or went. It hears of a pointer that
    /// crosses the edge of the area, and this one is in it from the start.
    func pointer(_ type: NSEvent.EventType) {
        guard let area, let window, let owner = area.owner as? NSObject else { return }
        // AppKit shows none for a point outside the area.
        var point = convert(window.mouseLocationOutsideOfEventStream, from: nil)
        if !bounds.contains(point) { point = NSPoint(x: bounds.midX, y: bounds.midY) }
        let id = Unmanaged.passUnretained(area).toOpaque()
        guard let event = NSEvent.enterExitEvent(
            with: type, location: convert(point, to: nil), modifierFlags: [],
            timestamp: ProcessInfo.processInfo.systemUptime, windowNumber: window.windowNumber, context: nil,
            eventNumber: 0, trackingNumber: Int(bitPattern: id), userData: id
        ), event.trackingArea === area else { return }
        let tell = type == .mouseEntered ? #selector(NSResponder.mouseEntered(with:)) : #selector(NSResponder.mouseExited(with:))
        if owner.responds(to: tell) { owner.perform(tell, with: event) }
    }

    func view(_ view: NSView, stringForToolTip tag: NSView.ToolTipTag, point: NSPoint, userData data: UnsafeMutableRawPointer?) -> String {
        text
    }
}
