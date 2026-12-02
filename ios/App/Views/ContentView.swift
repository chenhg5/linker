import SwiftUI

/// The tab bar: Home, Lines, Requests, Settings (docs/ios-plan.md §5).
struct ContentView: View {
    @EnvironmentObject private var model: AppModel

    var body: some View {
        TabView {
            HomeView()
                .tabItem { Label("Home", systemImage: "house") }
            LinesView()
                .tabItem { Label("Lines", systemImage: "globe") }
            RequestsView()
                .tabItem { Label("Requests", systemImage: "list.bullet.rectangle") }
            SettingsView()
                .tabItem { Label("Settings", systemImage: "gearshape") }
        }
        // Above the tab bar, clear of every page's navigation bar buttons.
        .overlay(alignment: .bottom) {
            if let notice = model.notice {
                Text(notice)
                    .font(.callout)
                    .padding(.horizontal, 16)
                    .padding(.vertical, 10)
                    .background(.regularMaterial, in: Capsule())
                    .padding(.horizontal, 16)
                    .padding(.bottom, tabBarClearance + 8)
                    .transition(.move(edge: .bottom).combined(with: .opacity))
                    .task(id: notice) {
                        try? await Task.sleep(for: .seconds(3))
                        if model.notice == notice { model.notice = nil }
                    }
                    .onTapGesture { model.notice = nil }
            }
        }
        .animation(.default, value: model.notice)
        .alert(
            "Something went wrong",
            isPresented: Binding(get: { model.errorMessage != nil }, set: { if !$0 { model.errorMessage = nil } }),
            presenting: model.errorMessage
        ) { _ in
            Button("OK", role: .cancel) {}
        } message: { message in
            Text(message)
        }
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

/// Latency colours as on the desktop: green, yellow, red.
func latencyColor(_ ms: Int) -> Color {
    switch ms {
    case ..<300: return .green
    case ..<800: return .yellow
    default: return .red
    }
}
