import SettingsKit
import SwiftUI

// The presentation of SettingsKit's demo app: the pages in a sidebar with
// search, and the chosen one with Back, Forward and a search of its own in
// the toolbar.

/// The pages in a sidebar beside the chosen page.
struct SettingsSplit: View {
    let context: SettingsPresentationContext
    /// A page to show, which the app asks for.
    @Binding var requestedPage: String?
    /// The page the window shows as it opens again.
    @AppStorage("RelaySettingsPage") private var lastPage = "General"
    @State private var columns = NavigationSplitViewVisibility.all

    var body: some View {
        NavigationSplitView(columnVisibility: $columns) {
            Reveal(context: context) {
                if context.isSearching {
                    List {
                        SearchResults(query: context.searchText.wrappedValue, results: context.searchResults) {
                            context.open($0.destination, style: .split)
                        }
                    }
                } else {
                    List(selection: selection) {
                        ForEach(context.nodes) { section in
                            Section {
                                ForEach(section.children ?? []) { page in
                                    PageLabel(title: page.title, symbol: page.systemImage)
                                        .foregroundStyle(.primary)
                                        .background { ChosenRow(chosen: page.id == selection.wrappedValue) }
                                        .tag(page.id)
                                }
                            }
                        }
                    }
                }
            }
            .listStyle(.sidebar)
            .searchable(text: context.searchText, placement: .sidebar, prompt: "Search Settings")
            .searchSuggestions { RecentPages(context: context, query: context.searchText) }
            // A window outside of a SwiftUI scene gets no button of its own.
            .toolbar(removing: .sidebarToggle)
            .toolbar {
                if columns != .detailOnly {
                    ToolbarItemGroup(placement: .primaryAction) {
                        Spacer() // to the sidebar's trailing edge
                        sidebarButton
                    }
                }
            }
            // Outermost, else the search field's wrapper hides it.
            .navigationSplitViewColumnWidth(min: 220, ideal: 250, max: 300)
        } detail: {
            NavigationStack(path: context.navigationPath) {
                Group {
                    if let group = context.selectedGroup.wrappedValue {
                        PageView(group: group, context: context).id(group.id)
                    } else {
                        Color.clear.settingsNavigationControls()
                    }
                }
                .navigationDestination(for: SettingsGroupConfiguration.self) { PageView(group: $0, context: context) }
            }
            .toolbar {
                if columns == .detailOnly {
                    ToolbarItem(placement: .navigation) { sidebarButton }
                }
            }
        }
        .task(id: pages.map(\.id)) {
            guard context.selectedGroup.wrappedValue == nil,
                  let page = pages.first(where: { $0.title == lastPage }) ?? pages.first
            else { return }
            context.open(SettingsDestination(pageIDs: [page.id]), style: .split)
        }
        .task(id: "\(requestedPage ?? "")\(pages.count)") {
            guard let title = requestedPage, let page = pages.first(where: { $0.title == title }) else { return }
            context.open(SettingsDestination(pageIDs: [page.id]), style: .split)
            requestedPage = nil
        }
        .onChange(of: context.selectedGroup.wrappedValue?.title) { _, title in
            if let title { lastPage = title }
        }
    }

    private var sidebarButton: some View {
        let title = columns == .detailOnly ? "Show Sidebar" : "Hide Sidebar"
        return Button(title, systemImage: "sidebar.left") {
            withAnimation { columns = columns == .detailOnly ? .all : .detailOnly }
        }
        .help(title)
    }

    private var pages: [SettingsNode] { context.nodes.flatMap { $0.children ?? [] } }

    private var selection: Binding<UUID?> {
        Binding {
            context.selectedGroup.wrappedValue?.id
        } set: { id in
            guard let id, id != context.selectedGroup.wrappedValue?.id else { return }
            context.open(SettingsDestination(pageIDs: [id]), style: .split)
        }
    }
}

/// A page, with the toolbar's controls and search within it.
private struct PageView: View {
    let group: SettingsGroupConfiguration
    let context: SettingsPresentationContext
    @State private var query = ""

    var body: some View {
        Reveal(context: context, pageID: group.id) {
            Form {
                if query.isEmpty {
                    group.content
                } else {
                    SearchResults(query: query, results: DefaultSettingsSearch().search(nodes: context.nodes, query: query, within: group.id)) {
                        query = ""
                        context.open($0.destination, style: .split)
                    }
                }
            }
            // AppKit must not turn the sections into rows of results.
            .id(query.isEmpty)
        }
        .formStyle(.grouped)
        .navigationTitle(group.title)
        .settingsNavigationControls()
        .searchable(text: $query, prompt: "Search \(group.title)")
        .onChange(of: context.revealRequest?.id) {
            if context.revealRequest?.pageID == group.id { query = "" }
        }
    }
}

/// Scrolls to the setting that a search result opens.
private struct Reveal<Content: View>: View {
    let context: SettingsPresentationContext
    var pageID: UUID?
    @ViewBuilder let content: Content

    var body: some View {
        ScrollViewReader { proxy in
            content.task(id: context.revealRequest?.id) {
                guard let request = context.revealRequest, request.pageID == pageID else { return }
                await Task.yield()
                guard !Task.isCancelled else { return }
                proxy.scrollTo(request.targetID, anchor: .center)
                context.completeReveal(request)
            }
        }
    }
}

/// The settings a search finds, each under the page it is on.
private struct SearchResults: View {
    let query: String
    let results: [SettingsSearchResult]
    let select: (SettingsSearchResult) -> Void

    var body: some View {
        if results.isEmpty {
            ContentUnavailableView.search(text: query)
        } else {
            ForEach(results) { result in
                let path = result.breadcrumbs.filter { !$0.title.isEmpty }
                Button { select(result) } label: {
                    PageLabel(title: result.entry.searchTitle,
                              symbol: result.entry.systemImage ?? path.last { $0.systemImage != nil }?.systemImage,
                              detail: path.map(\.title).joined(separator: " › "))
                }
                .buttonStyle(.plain)
            }
        }
    }
}

/// The pages seen last, under the empty search field.
private struct RecentPages: View {
    let context: SettingsPresentationContext
    @Binding var query: String
    @Environment(\.dismissSearch) private var dismissSearch

    var body: some View {
        if query.isEmpty, !context.recentPages.isEmpty {
            Section("Recents") {
                ForEach(context.recentPages) { result in
                    Button {
                        context.open(result.destination, style: .split)
                        dismissSearch()
                    } label: {
                        PageLabel(title: result.entry.title, symbol: result.entry.systemImage)
                    }
                }
            }
        }
    }
}

/// A row of the sidebar: the page's icon and name.
private struct PageLabel: View {
    let title: String
    let symbol: String?
    var detail = ""

    var body: some View {
        HStack(spacing: 9) {
            PageIcon(symbol: symbol ?? "gearshape", size: 20)
            VStack(alignment: .leading, spacing: 4) {
                Text(title)
                if !detail.isEmpty {
                    Text(detail).font(.caption).foregroundStyle(.secondary)
                }
            }
            Spacer(minLength: 0)
        }
        .padding(.vertical, 2)
        .contentShape(.rect)
    }
}

/// What a page is for, in the card it starts with.
struct PageIntroduction: View {
    let title: String
    /// What the page’s title and controls don’t say, "" for nothing.
    var summary = ""
    let symbol: String

    var body: some View {
        Section {
            VStack(alignment: .leading, spacing: 12) {
                PageIcon(symbol: symbol, size: 40)
                VStack(alignment: .leading, spacing: 4) {
                    Text(title).font(.title2.bold()).accessibilityAddTraits(.isHeader)
                    if !summary.isEmpty {
                        Text(summary)
                            .font(.subheadline)
                            .foregroundStyle(.secondary)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .listRowInsets(EdgeInsets(top: 16, leading: 16, bottom: 16, trailing: 16))
        }
    }
}

/// The icon of a page: white on a tile of its color.
struct PageIcon: View {
    let symbol: String
    let size: CGFloat

    private var color: Color {
        switch symbol {
        case "paintpalette": .indigo
        case "bell.badge": .red
        case "terminal.fill": .blue
        case "chevron.left.forwardslash.chevron.right": .green
        case "command": .orange
        case "gauge.with.dots.needle.50percent": .purple
        default: .gray
        }
    }

    var body: some View {
        Image(systemName: symbol)
            // The widest symbol is drawn smaller, to fit its tile.
            .font(.system(size: size * (symbol.hasPrefix("chevron") ? 0.4 : 0.52), weight: .semibold))
            .foregroundStyle(.white)
            .frame(width: size, height: size)
            .background(color.gradient, in: .rect(cornerRadius: size * 0.25))
            .accessibilityHidden(true)
    }
}

/// The background of a row of the sidebar: the Active color of Relay's own
/// sidebar when chosen, in place of the system's, which is the accent color
/// while the list has the keys.
private struct ChosenRow: View {
    let chosen: Bool
    @Environment(\.colorScheme) private var colorScheme

    var body: some View {
        ZStack {
            PlainSelection()
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .fill(colorScheme == .dark ? Color.white.opacity(0.1) : Color.black.opacity(0.08))
                .opacity(chosen ? 1 : 0)
        }
        // To the edges of the row, as the system's.
        .padding(.horizontal, -6)
        .padding(.vertical, -4)
    }
}

/// Has the list a row is in draw no selection of its own. Choosing, with
/// the pointer and the arrows, stays the list's.
private struct PlainSelection: NSViewRepresentable {
    func makeNSView(context: Context) -> Probe { Probe() }
    func updateNSView(_ view: Probe, context: Context) { view.apply() }

    final class Probe: NSView {
        override func viewDidMoveToWindow() {
            super.viewDidMoveToWindow()
            apply()
        }

        override func layout() {
            super.layout()
            apply()
        }

        override func hitTest(_ point: NSPoint) -> NSView? { nil }

        func apply() {
            var view = superview
            while let ancestor = view {
                if let table = ancestor as? NSTableView {
                    if table.selectionHighlightStyle != .none { table.selectionHighlightStyle = .none }
                    return
                }
                view = ancestor.superview
            }
        }
    }
}
