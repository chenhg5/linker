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
    ByteCountFormatter.string(fromByteCount: bps, countStyle: .binary) + "/s"
}

func formatBytes(_ n: Int64) -> String {
    ByteCountFormatter.string(fromByteCount: n, countStyle: .binary)
}

/// Latency colours as on the desktop: green, yellow, red.
func latencyColor(_ ms: Int) -> Color {
    switch ms {
    case ..<300: return .green
    case ..<800: return .yellow
    default: return .red
    }
}
