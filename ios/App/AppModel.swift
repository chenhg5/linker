import Foundation
import Network
import SwiftUI

/// The app's state: what the daemon reports, refreshed while the app is in
/// the foreground, and the actions the screens take.
@MainActor
final class AppModel: ObservableObject {
    @Published private(set) var status: Status?
    @Published private(set) var traffic: Traffic?
    @Published private(set) var requests: [RequestEntry] = []
    @Published private(set) var delays: [String: Delay] = [:]
    @Published private(set) var busy = false
    @Published var errorMessage: String?

    private var client: LinkerClient?
    private var timer: Timer?
    /// Tells Linker when the network changes (it does not poll on phones).
    private let pathMonitor = NWPathMonitor()

    /// The group a beginner's "line" choice controls: the first select
    /// group (web/src/simple.ts does the same).
    var mainGroup: GroupState? {
        status?.groups?.first { $0.type == "select" }
    }

    var running: Bool { status?.running ?? false }

    func open() {
        guard client == nil else { return }
        Task {
            do {
                let opened = try await Task.detached { try LinkerClient.open() }.value
                client = opened
                pathMonitor.pathUpdateHandler = { _ in opened.networkChanged() }
                pathMonitor.start(queue: DispatchQueue(label: "dev.linker.ios.path"))
                refresh()
            } catch {
                errorMessage = error.localizedDescription
            }
        }
    }

    /// Polls status and traffic once a second while the app is active.
    func setActive(_ active: Bool) {
        timer?.invalidate()
        timer = nil
        guard active else { return }
        open()
        timer = Timer.scheduledTimer(withTimeInterval: 1, repeats: true) { [weak self] _ in
            Task { @MainActor in self?.refresh() }
        }
    }

    func refresh() {
        guard let client else { return }
        Task {
            let result: (Status, Traffic)? = await background {
                (try client.get("/v1/status", as: Status.self), try client.get("/v1/traffic", as: Traffic.self))
            }
            if let result {
                status = result.0
                traffic = result.1
            }
        }
    }

    func loadRequests() {
        perform { client in
            let list = try client.get("/v1/requests?limit=200", as: RequestList.self)
            return { model in model.requests = list.requests }
        }
    }

    // MARK: Actions

    func toggle() {
        let path = running ? "/v1/core/stop" : "/v1/core/start"
        perform { client in
            try client.post(path, Empty())
            return nil
        }
    }

    func setMode(_ mode: String) {
        perform { client in
            try client.post("/v1/mode", ModeRequest(mode: mode))
            return nil
        }
    }

    func select(group: String, member: String) {
        perform { client in
            try client.post("/v1/groups/select", SelectRequest(group: group, member: member))
            return nil
        }
    }

    func test(group: String) {
        perform { client in
            let result = try client.post("/v1/test", TestRequest(group: group), as: TestResult.self)
            return { model in
                for d in result.results { model.delays[d.name] = d }
            }
        }
    }

    /// Share links, a base64 list or a Clash/Surge config pasted as text.
    func importText(_ text: String) {
        perform { client in
            try client.post("/v1/nodes/import", ImportRequest(text: text))
            return nil
        }
    }

    func addSubscription(name: String, url: String) {
        perform { client in
            try client.post("/v1/subscriptions/add", SubscriptionAdd(name: name, url: url, group: "Proxy", update: true))
            return nil
        }
    }

    // MARK: Plumbing

    /// An update to the model, made on the main thread.
    typealias Apply = @MainActor (AppModel) -> Void

    /// Runs work off the main thread; its result (an update to apply on the
    /// main thread) or error lands on the model, then status refreshes.
    private func perform(_ work: @escaping (LinkerClient) throws -> Apply?) {
        guard let client else { return }
        busy = true
        Task {
            do {
                let apply = try await Task.detached { try work(client) }.value
                apply?(self)
            } catch {
                errorMessage = error.localizedDescription
            }
            busy = false
            refresh()
        }
    }

    private func background<T>(_ work: @escaping () throws -> T) async -> T? {
        try? await Task.detached { try work() }.value
    }
}
