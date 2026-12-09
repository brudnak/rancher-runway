import AppKit

// Headless CI has no key window. Supply a host for the actual AppKit sheet.
private final class TestApplication: NSApplication {
    weak var host: NSWindow?
    override var keyWindow: NSWindow? { host ?? super.keyWindow }
}

private let receiveSelection: WorkspacePickerCompletion = { token, value in
    precondition(Thread.isMainThread)
    let selection = value.map(String.init(cString:)) ?? "<failed>"
    DispatchQueue.main.async {
        precondition(PickerSmoke.replies[token] == nil, "Duplicate callback")
        PickerSmoke.replies[token] = selection
    }
}

@main
@MainActor
private enum PickerSmoke {
    fileprivate static var replies: [UInt: String] = [:]

    private static func present(_ token: UInt) {
        let rows = """
        {"current":"runs","workspaces":[
          {"id":"runs","label":"Runs","description":"Progress","group":"Operate","keywords":"","kind":"","status":""},
          {"id":"steve","label":"Steve Lab","description":"Inspect cache","group":"Local","keywords":"SQL","kind":"Lab","status":""}
        ]}
        """
        rows.withCString { runwayPickWorkspace($0, token, receiveSelection) }
    }

    private static func wait(for description: String, until ready: () -> Bool) {
        let deadline = Date(timeIntervalSinceNow: 5)
        while !ready() {
            precondition(Date() < deadline, "Timed out waiting for \(description)")
            RunLoop.main.run(until: Date(timeIntervalSinceNow: 0.01))
        }
    }

    private static func control<T: NSView>(_ type: T.Type, in view: NSView) -> T? {
        if let match = view as? T { return match }
        return view.subviews.lazy.compactMap { control(type, in: $0) }.first
    }

    private static func sendKey(_ character: String, code: UInt16, to window: NSWindow) {
        let event = NSEvent.keyEvent(with: .keyDown, location: .zero, modifierFlags: [],
                                     timestamp: ProcessInfo.processInfo.systemUptime,
                                     windowNumber: window.windowNumber, context: nil,
                                     characters: character, charactersIgnoringModifiers: character,
                                     isARepeat: false, keyCode: code)!
        window.sendEvent(event)
    }

    static func main() {
        let app = TestApplication.shared as! TestApplication
        app.setActivationPolicy(.accessory)
        app.finishLaunching()
        let frame = NSRect(x: -30000, y: -30000, width: 800, height: 600)
        let host = NSWindow(contentRect: frame, styleMask: [.titled], backing: .buffered, defer: false)
        host.isReleasedWhenClosed = false
        host.alphaValue = 0
        host.animationBehavior = .none
        app.host = host
        host.orderBack(nil)
        defer { host.close() }

        func attachedSheet() -> NSWindow? {
            app.windows.first { $0.sheetParent === host }
        }

        present(1)
        wait(for: "workspace picker") { attachedSheet() != nil }
        let sheet = attachedSheet()!
        let search = control(NSSearchField.self, in: sheet.contentView!)!
        let table = control(NSTableView.self, in: sheet.contentView!)!
        precondition(table.numberOfRows == 2)
        search.stringValue = "sql"
        NotificationCenter.default.post(name: NSControl.textDidChangeNotification, object: search)
        precondition(table.numberOfRows == 1, "Expected a keyword match for Steve Lab")

        // A table consumes Return itself after the user tabs or clicks into it.
        precondition(sheet.makeFirstResponder(table))
        sendKey("\r", code: 36, to: sheet)
        wait(for: "selection from the focused table") { replies[1] != nil && attachedSheet() == nil }
        precondition(replies[1] == "steve")

        present(2)
        wait(for: "reopened picker") { attachedSheet() != nil }
        sendKey("\u{1b}", code: 53, to: attachedSheet()!)
        wait(for: "Escape cancellation") { replies[2] != nil }
        precondition(replies[2] == "")
    }
}
