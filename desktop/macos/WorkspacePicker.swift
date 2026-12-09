import AppKit

private struct Workspace: Decodable {
    let id, label, description, group, keywords, kind, status: String
    let icon: String?

    private static let symbols = [
        "compass": "safari", "layers": "square.3.stack.3d", "server": "server.rack",
        "bookmark": "bookmark", "globe": "globe", "trash": "trash", "boxes": "shippingbox",
        "branch": "arrow.triangle.branch", "diamond": "diamond", "database": "cylinder",
        "folder": "folder", "pulse": "waveform.path.ecg", "flask": "testtube.2",
        "sliders": "slider.horizontal.3", "home": "house",
    ]

    var symbol: String { Self.symbols[icon ?? ""] ?? "square.grid.2x2" }
}

private struct PickerRequest: Decodable {
    let current: String
    let workspaces: [Workspace]

    func matches(_ query: String) -> [Workspace] {
        func fold(_ text: String) -> String {
            text.folding(options: [.caseInsensitive, .diacriticInsensitive], locale: .current)
        }
        let words = fold(query).split(whereSeparator: { $0.isWhitespace }).map(String.init)
        guard !words.isEmpty else { return workspaces }
        let ranked = workspaces.enumerated().compactMap { index, workspace -> (workspace: Workspace, score: Int, index: Int)? in
            let label = fold(workspace.label)
            let searchable = fold([workspace.label, workspace.description, workspace.group,
                                   workspace.keywords, workspace.kind, workspace.status].joined(separator: " "))
            guard words.allSatisfy({ searchable.contains($0) }) else { return nil }
            let score = label == words.joined(separator: " ") ? words.count + 1
                : words.filter { label.contains($0) }.count
            return (workspace, score, index)
        }
        return ranked.sorted {
            $0.score == $1.score ? $0.index < $1.index : $0.score > $1.score
        }.map { $0.workspace }
    }
}

public typealias WorkspacePickerCompletion = @Sendable @convention(c) (UInt, UnsafePointer<CChar>?) -> Void

// The caller owns the input only until this function returns. The callback's
// result pointer, in turn, is valid only for the duration of the callback.
@_cdecl("runway_pick_workspace")
public func runwayPickWorkspace(_ payload: UnsafePointer<CChar>?, _ token: UInt,
                                _ completion: WorkspacePickerCompletion) {
    let data = payload.map { Data(bytes: $0, count: strlen($0)) }
    DispatchQueue.main.async {
        guard let data, let request = try? JSONDecoder().decode(PickerRequest.self, from: data) else {
            completion(token, nil)
            return
        }
        WorkspacePicker.present(request, token: token, completion: completion)
    }
}

@MainActor
private final class WorkspaceResultsTable: NSTableView {
    var openHighlightedWorkspace: (() -> Void)?

    // AppKit otherwise routes Return through doubleAction, which may have no
    // clicked row when focus moved to the table by keyboard.
    override func keyDown(with event: NSEvent) {
        let modifiers = event.modifierFlags.intersection([.shift, .control, .option, .command])
        if modifiers.isEmpty, ["\r", "\u{3}"].contains(event.charactersIgnoringModifiers ?? "") {
            openHighlightedWorkspace?()
            return
        }
        super.keyDown(with: event)
    }
}

@MainActor
private final class WorkspacePicker: NSObject, NSTableViewDataSource, NSTableViewDelegate, NSSearchFieldDelegate {
    private static var active: WorkspacePicker?
    private let request: PickerRequest
    private let token: UInt
    private var completion: WorkspacePickerCompletion?
    private var visible: [Workspace] = []

    private let panel = NSPanel(contentRect: NSRect(x: 0, y: 0, width: 530, height: 425),
                                styleMask: [.titled], backing: .buffered, defer: false)
    private let search = NSSearchField()
    private let table = WorkspaceResultsTable()
    private let empty = NSTextField(labelWithString: "")
    private let openButton = NSButton(title: "Open", target: nil, action: nil)

    static func present(_ request: PickerRequest, token: UInt, completion: WorkspacePickerCompletion) {
        guard active == nil, let parent = NSApp?.keyWindow ?? NSApp?.mainWindow,
              parent.isVisible, parent.attachedSheet == nil, parent.sheetParent == nil else {
            completion(token, nil)
            return
        }
        let picker = WorkspacePicker(request: request, token: token, completion: completion)
        active = picker
        for window in [parent, picker.panel] {
            NotificationCenter.default.addObserver(picker, selector: #selector(windowWillClose(_:)),
                                                   name: NSWindow.willCloseNotification, object: window)
        }
        parent.beginSheet(picker.panel) { [weak picker] _ in picker?.cancel() }
        picker.panel.makeFirstResponder(picker.search)
    }

    private init(request: PickerRequest, token: UInt, completion: WorkspacePickerCompletion) {
        self.request = request
        self.token = token
        self.completion = completion
        super.init()
        configurePanel()
        updateResults()
    }

    private func configurePanel() {
        panel.title = "Jump to Workspace"
        panel.titleVisibility = .hidden
        panel.isReleasedWhenClosed = false
        panel.hidesOnDeactivate = false
        panel.initialFirstResponder = search
        let heading = NSTextField(labelWithString: "Jump to Workspace")
        heading.font = .systemFont(ofSize: 17, weight: .semibold)
        search.placeholderString = "Search workspaces"
        search.setAccessibilityLabel("Search workspaces")
        search.delegate = self

        let column = NSTableColumn(identifier: .init("workspace"))
        column.resizingMask = .autoresizingMask
        table.addTableColumn(column)
        table.headerView = nil
        table.style = .fullWidth
        table.selectionHighlightStyle = .regular
        table.allowsEmptySelection = false
        table.columnAutoresizingStyle = .uniformColumnAutoresizingStyle
        table.dataSource = self
        table.delegate = self
        table.target = self
        table.doubleAction = #selector(openClicked)
        table.openHighlightedWorkspace = { [weak self] in self?.openSelection() }
        table.setAccessibilityLabel("Matching workspaces")
        let scroll = NSScrollView()
        scroll.hasVerticalScroller = true
        scroll.autohidesScrollers = true
        scroll.borderType = .bezelBorder
        scroll.documentView = table

        let results = NSView()
        results.addSubview(scroll)
        empty.textColor = .secondaryLabelColor
        results.addSubview(empty)
        scroll.translatesAutoresizingMaskIntoConstraints = false
        empty.translatesAutoresizingMaskIntoConstraints = false
        NSLayoutConstraint.activate([
            scroll.topAnchor.constraint(equalTo: results.topAnchor),
            scroll.bottomAnchor.constraint(equalTo: results.bottomAnchor),
            scroll.leadingAnchor.constraint(equalTo: results.leadingAnchor),
            scroll.trailingAnchor.constraint(equalTo: results.trailingAnchor),
            empty.centerXAnchor.constraint(equalTo: results.centerXAnchor),
            empty.centerYAnchor.constraint(equalTo: results.centerYAnchor),
        ])

        let cancelButton = NSButton(title: "Cancel", target: self, action: #selector(cancel))
        cancelButton.keyEquivalent = "\u{1b}"
        openButton.target = self
        openButton.action = #selector(openSelection)
        openButton.keyEquivalent = "\r"
        let buttons = NSStackView(views: [NSView(), cancelButton, openButton])
        buttons.distribution = .fill
        let stack = NSStackView(views: [heading, search, results, buttons])
        stack.orientation = .vertical
        stack.alignment = .leading
        stack.distribution = .fill
        stack.spacing = 12
        let content = panel.contentView!
        content.addSubview(stack)
        stack.translatesAutoresizingMaskIntoConstraints = false
        NSLayoutConstraint.activate([
            stack.topAnchor.constraint(equalTo: content.topAnchor, constant: 16),
            stack.bottomAnchor.constraint(equalTo: content.bottomAnchor, constant: -16),
            stack.leadingAnchor.constraint(equalTo: content.leadingAnchor, constant: 20),
            stack.trailingAnchor.constraint(equalTo: content.trailingAnchor, constant: -20),
            search.widthAnchor.constraint(equalTo: stack.widthAnchor),
            results.widthAnchor.constraint(equalTo: stack.widthAnchor),
            buttons.widthAnchor.constraint(equalTo: stack.widthAnchor),
        ])
        content.layoutSubtreeIfNeeded()
    }

    func controlTextDidChange(_ notification: Notification) { updateResults() }

    private func updateResults() {
        visible = request.matches(search.stringValue)
        table.reloadData()
        empty.stringValue = request.workspaces.isEmpty ? "No workspaces available" : "No matching workspaces"
        empty.isHidden = !visible.isEmpty
        openButton.isEnabled = !visible.isEmpty
        guard !visible.isEmpty else { return }
        let initial = search.stringValue.isEmpty ? visible.firstIndex { $0.id == request.current } : nil
        select(row: initial ?? 0)
    }

    private func select(row: Int) {
        guard visible.indices.contains(row) else { return }
        table.selectRowIndexes(IndexSet(integer: row), byExtendingSelection: false)
        table.scrollRowToVisible(row)
    }

    func control(_ control: NSControl, textView: NSTextView, doCommandBy command: Selector) -> Bool {
        guard !textView.hasMarkedText() else { return false }
        switch command {
        case #selector(NSResponder.moveUp(_:)): select(row: table.selectedRow - 1)
        case #selector(NSResponder.moveDown(_:)): select(row: table.selectedRow + 1)
        case #selector(NSResponder.insertNewline(_:)): openSelection()
        case #selector(NSResponder.cancelOperation(_:)): cancel()
        default: return false
        }
        return true
    }

    func numberOfRows(in tableView: NSTableView) -> Int { visible.count }

    func tableView(_ tableView: NSTableView, heightOfRow row: Int) -> CGFloat {
        visible[row].status.isEmpty ? 44 : 61
    }

    func tableView(_ tableView: NSTableView, viewFor tableColumn: NSTableColumn?, row: Int) -> NSView? {
        let workspace = visible[row]
        let current = workspace.id == request.current
        let title = NSTextField(labelWithString: workspace.label)
        title.font = .systemFont(ofSize: 13, weight: .semibold)
        let detail = NSTextField(labelWithString: workspace.description)
        detail.font = .systemFont(ofSize: 12)
        detail.textColor = .secondaryLabelColor
        detail.lineBreakMode = .byTruncatingTail
        let texts = NSStackView(views: [title, detail])
        texts.orientation = .vertical
        texts.alignment = .leading
        texts.spacing = 2
        if !workspace.status.isEmpty {
            let status = NSTextField(labelWithString: workspace.status)
            status.font = .systemFont(ofSize: 11, weight: .medium)
            status.lineBreakMode = .byTruncatingTail
            texts.addArrangedSubview(status)
        }
        let icon = NSImageView()
        icon.image = NSImage(systemSymbolName: workspace.symbol, accessibilityDescription: nil)
        icon.symbolConfiguration = .init(pointSize: 15, weight: .regular)
        icon.contentTintColor = .secondaryLabelColor
        icon.setAccessibilityElement(false)
        icon.widthAnchor.constraint(equalToConstant: 20).isActive = true
        let line = NSStackView(views: [icon, texts, NSView()])
        line.distribution = .fill
        line.spacing = 10
        if current {
            let marker = NSTextField(labelWithString: "Current")
            marker.font = .systemFont(ofSize: 11)
            marker.textColor = .secondaryLabelColor
            marker.setContentCompressionResistancePriority(.required, for: .horizontal)
            line.addArrangedSubview(marker)
        }
        let cell = NSTableCellView()
        cell.addSubview(line)
        line.translatesAutoresizingMaskIntoConstraints = false
        NSLayoutConstraint.activate([
            line.leadingAnchor.constraint(equalTo: cell.leadingAnchor, constant: 10),
            line.trailingAnchor.constraint(equalTo: cell.trailingAnchor, constant: -10),
            line.centerYAnchor.constraint(equalTo: cell.centerYAnchor),
        ])
        let summary = [workspace.label, current ? "Current workspace" : "", workspace.description, workspace.status]
            .filter { !$0.isEmpty }.joined(separator: ". ")
        cell.toolTip = summary
        cell.setAccessibilityElement(true)
        cell.setAccessibilityRole(.cell)
        cell.setAccessibilityLabel(summary)
        return cell
    }

    @objc private func openClicked() {
        guard visible.indices.contains(table.clickedRow) else { return }
        finish(visible[table.clickedRow].id)
    }

    @objc private func openSelection() {
        guard visible.indices.contains(table.selectedRow) else { return }
        finish(visible[table.selectedRow].id)
    }

    @objc private func cancel() { finish("") }

    @objc private func windowWillClose(_ notification: Notification) { cancel() }

    private func finish(_ selection: String) {
        guard let reply = completion else { return }
        completion = nil
        NotificationCenter.default.removeObserver(self)
        panel.sheetParent?.endSheet(panel)
        panel.orderOut(nil)
        Self.active = nil
        selection.withCString { reply(token, $0) }
    }
}
