import SwiftUI

/// The tab bar: Home, Lines, Requests, Settings (docs/ios-plan.md §5),
/// in the accent colour Linker keeps (docs/ios-design.md).
struct ContentView: View {
    @EnvironmentObject private var model: AppModel
    @AppStorage(ThemeChoice.key) private var theme = ThemeChoice.system.rawValue

    var body: some View {
        let accent = model.accent
        TabView(selection: $model.tab) {
            HomeView()
                .tabItem { Label(Words.ui("nav.home"), systemImage: "house") }
                .tag(AppTab.home)
            LinesView()
                .tabItem { Label(Words.ui("nav.locations"), systemImage: "globe") }
                .tag(AppTab.lines)
            RequestsView()
                .tabItem { Label(Words.ui("nav.requests"), systemImage: "list.bullet.rectangle") }
                .tag(AppTab.requests)
            SettingsView()
                .tabItem { Label(Words.ui("nav.settings"), systemImage: "gearshape") }
                .tag(AppTab.settings)
        }
        // Above the tab bar, clear of every page's navigation bar buttons.
        .overlay(alignment: .bottom) {
            if let notice = model.notice {
                Toast(text: notice)
                    .padding(.horizontal, Space.l)
                    .padding(.bottom, tabBarClearance + Space.s)
                    .transition(.move(edge: .bottom).combined(with: .opacity))
                    .task(id: notice) {
                        try? await Task.sleep(for: .seconds(3))
                        if model.notice == notice { model.notice = nil }
                    }
                    .onTapGesture { model.notice = nil }
            }
        }
        .animation(.snappy, value: model.notice)
        .sensoryFeedback(.success, trigger: model.notice) { _, new in new != nil }
        .alert(
            "Something went wrong",
            isPresented: Binding(get: { model.errorMessage != nil }, set: { if !$0 { model.errorMessage = nil } }),
            presenting: model.errorMessage
        ) { _ in
            Button("OK", role: .cancel) {}
        } message: { message in
            Text(message)
        }
        .sensoryFeedback(.error, trigger: model.errorMessage) { _, new in new != nil }
        .environment(\.linkerAccent, accent)
        .tint(accent.color)
        .preferredColorScheme(ThemeChoice(rawValue: theme)?.colorScheme)
    }
}

/// A short confirmation, as the desktop's toast: a card with a tick.
private struct Toast: View {
    let text: String

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: Space.s) {
            Image(systemName: "checkmark.circle.fill")
                .foregroundStyle(Palette.good)
                .accessibilityHidden(true)
            Text(text)
                .font(.callout)
                .foregroundStyle(Palette.fg)
                .multilineTextAlignment(.leading)
        }
        .padding(.horizontal, Space.l)
        .padding(.vertical, Space.m)
        .background(Palette.panel, in: RoundedRectangle(cornerRadius: Radius.card, style: .continuous))
        .overlay(RoundedRectangle(cornerRadius: Radius.card, style: .continuous).strokeBorder(Palette.line, lineWidth: 0.5))
        .shadow(color: .black.opacity(0.12), radius: 16, x: 0, y: 6)
        .accessibilityElement(children: .combine)
    }
}

/// Bytes per second, e.g. "1.3 MB/s".
func formatSpeed(_ bps: Int64) -> String {
    formatBytes(bps) + "/s"
}

/// Bytes, e.g. "1.3 MB"; "0 bytes" rather than the formatter's "Zero KB".
func formatBytes(_ n: Int64) -> String {
    byteFormatter.string(fromByteCount: n)
}

private let byteFormatter: ByteCountFormatter = {
    let f = ByteCountFormatter()
    f.countStyle = .binary
    f.allowsNonnumericFormatting = false
    return f
}()

/// Room below scrolling content for the floating tab bar (iOS 26), so the
/// last rows can be scrolled clear of it.
let tabBarClearance: CGFloat = 72
