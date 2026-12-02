import SwiftUI

/// Requests: recent and active connections with their rule and policy.
struct RequestsView: View {
    @EnvironmentObject private var model: AppModel

    var body: some View {
        NavigationStack {
            List(model.requests) { r in
                VStack(alignment: .leading, spacing: 2) {
                    HStack {
                        Text(r.host).font(.body).lineLimit(1)
                        Spacer()
                        if r.active == true {
                            Image(systemName: "circle.fill").font(.system(size: 6)).foregroundStyle(.green)
                        }
                    }
                    Text("\(r.rule) → \((r.chain ?? []).joined(separator: " → "))")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                    HStack {
                        Text("↑ \(formatBytes(r.upload))  ↓ \(formatBytes(r.download))")
                        if let error = r.error, !error.isEmpty {
                            Text(error).foregroundStyle(.red).lineLimit(1)
                        }
                    }
                    .font(.caption2.monospacedDigit())
                    .foregroundStyle(.secondary)
                }
            }
            .overlay {
                if model.requests.isEmpty {
                    ContentUnavailableView("No requests yet", systemImage: "list.bullet.rectangle")
                }
            }
            .contentMargins(.bottom, tabBarClearance, for: .scrollContent)
            .navigationTitle("Requests")
            .refreshable { await model.loadRequests() }
            .onAppear { model.loadRequests() }
        }
    }
}
