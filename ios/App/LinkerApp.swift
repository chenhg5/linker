import SwiftUI

@main
struct LinkerApp: App {
    @StateObject private var model = AppModel()
    @Environment(\.scenePhase) private var scenePhase

    var body: some Scene {
        WindowGroup {
            ContentView()
                .environmentObject(model)
                .onChange(of: scenePhase) { _, phase in
                    model.setActive(phase == .active)
                }
                .onAppear { model.setActive(true) }
        }
    }
}
