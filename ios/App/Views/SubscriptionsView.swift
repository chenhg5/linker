import SwiftUI

/// Subscriptions: the provider's line lists, as on the desktop
/// (web/src/pages/Subscriptions.tsx). Words come from Shared.strings.
struct SubscriptionsView: View {
    @EnvironmentObject private var model: AppModel
    @State private var adding = false

    var body: some View {
        List {
            if let subs = model.subscriptions {
                if subs.isEmpty {
                    ContentUnavailableView {
                        Label(Words.ui("sub.empty"), systemImage: "dot.radiowaves.up.forward")
                    } description: {
                        Text(Words.ui("sub.emptyBody"))
                    } actions: {
                        Button(Words.ui("sub.add")) { adding = true }
                            .buttonStyle(.borderedProminent)
                    }
                    .listRowBackground(Color.clear)
                } else {
                    Section {
                        ForEach(subs) { sub in
                            SubscriptionRow(sub: sub)
                                .swipeActions(edge: .trailing) {
                                    Button(role: .destructive) {
                                        model.removeSubscription(sub.name)
                                    } label: {
                                        Label("Remove", systemImage: "trash")
                                    }
                                    Button {
                                        model.updateSubscriptions(sub.name)
                                    } label: {
                                        Label(Words.ui("sub.updateOne", ["name": sub.name]), systemImage: "arrow.clockwise")
                                    }
                                    .tint(.accentColor)
                                }
                        }
                    } footer: {
                        Text(Words.ui("sub.subtitle"))
                    }
                }
            } else {
                ProgressView().frame(maxWidth: .infinity)
            }
        }
        .contentMargins(.bottom, tabBarClearance, for: .scrollContent)
        .navigationTitle(Words.ui("sub.title"))
        .toolbar {
            if let subs = model.subscriptions, !subs.isEmpty {
                Button {
                    model.updateSubscriptions()
                } label: {
                    Label(Words.ui("sub.updateAll"), systemImage: "arrow.clockwise")
                }
                .disabled(model.busy)
            }
            Button {
                adding = true
            } label: {
                Label(Words.ui("sub.add"), systemImage: "plus")
            }
        }
        .refreshable { await model.loadSubscriptions() }
        .onAppear { model.loadSubscriptions() }
        .sheet(isPresented: $adding) {
            AddSubscriptionView()
        }
    }
}

private struct SubscriptionRow: View {
    let sub: SubscriptionInfo

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(sub.name).font(.body.weight(.medium))
            Text(detail)
                .font(.caption)
                .foregroundStyle(.secondary)
                .lineLimit(2)
            if let usage = sub.usage, usage.total > 0 || usage.expire != nil {
                PlanBar(usage: usage)
            }
            if let error = sub.lastError, !error.isEmpty {
                Text(Words.ui("sub.failing", ["n": String(sub.failures ?? 1), "error": Words.reason(sub.lastErrorCode, sub.lastErrorArgs)?.text ?? error]))
                    .font(.caption)
                    .foregroundStyle(.red)
                    .lineLimit(3)
                Text(sub.updatedAt != nil
                    ? Words.ui("sub.usingCache", ["n": String(sub.nodes), "ago": ago(sub.updatedAt)])
                    : Words.ui("sub.neverOk"))
                    .font(.caption2)
                    .foregroundStyle(.secondary)
            }
        }
        .padding(.vertical, 2)
    }

    /// host/… · 12 lines · updated 3 hours ago · every 12h · customized
    private var detail: String {
        var parts = [sub.url, Words.ui("sub.line", ["nodes": String(sub.nodes), "ago": ago(sub.updatedAt)])]
        if let interval = sub.interval, !interval.isEmpty {
            parts.append(Words.ui("sub.every", ["interval": shortInterval(interval)]))
        } else {
            parts.append(Words.ui("subEdit.manual"))
        }
        if sub.customized { parts.append(Words.ui("sub.customized")) }
        return parts.joined(separator: " · ")
    }
}

/// Data used against the plan, and its expiry; warning colours on alerts.
struct PlanBar: View {
    let usage: SubscriptionUsage

    var body: some View {
        let bad = usage.alert == "expired" || usage.alert == "exhausted"
        let warn = usage.alert == "expiring" || usage.alert == "low"
        let tone: Color = bad ? .red : warn ? .orange : .accentColor
        VStack(alignment: .leading, spacing: 2) {
            if usage.total > 0 {
                ProgressView(value: Double(min(usage.used, usage.total)), total: Double(usage.total))
                    .tint(tone)
                    .accessibilityLabel(Words.ui("plan.used"))
            }
            HStack(spacing: 4) {
                if bad || warn {
                    Image(systemName: "exclamationmark.triangle.fill")
                }
                Text(planText)
            }
            .font(.caption2)
            .foregroundStyle(bad ? Color.red : warn ? Color.orange : Color.secondary)
        }
    }

    /// "50 GB left of 100 GB · expires 2026-12-31 (40 days)", then the alert.
    private var planText: String {
        var parts: [String] = []
        if usage.total > 0 {
            parts.append(Words.ui("plan.left", ["left": formatBytes(usage.remaining), "total": formatBytes(usage.total)]))
        }
        if let expire = usage.expire, let days = usage.daysLeft {
            let date = String(expire.prefix(10))
            parts.append(days <= 0
                ? Words.ui("plan.expired", ["date": date])
                : Words.ui("plan.expires", ["date": date, "n": String(days)]))
        }
        if let alert = usage.alert, !alert.isEmpty {
            parts.append(Words.ui("plan.alert.\(alert)"))
        }
        return parts.joined(separator: " · ")
    }
}

/// Adds a subscription: the URL, and a name that defaults to the host.
struct AddSubscriptionView: View {
    @EnvironmentObject private var model: AppModel
    @Environment(\.dismiss) private var dismiss
    @State private var url = ""
    @State private var name = ""

    private var fallback: String {
        AppModel.subscriptionName(url.trimmingCharacters(in: .whitespacesAndNewlines)) ?? Words.ui("sub.defaultName")
    }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField("https://", text: $url, axis: .vertical)
                        .keyboardType(.URL)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                    Button("Paste") {
                        url = UIPasteboard.general.string ?? url
                    }
                } header: {
                    Text(Words.ui("sub.url"))
                } footer: {
                    Text(Words.ui("sub.urlHint"))
                }
                Section {
                    TextField(url.isEmpty ? Words.ui("sub.namePlaceholder") : fallback, text: $name)
                } header: {
                    Text(Words.ui("sub.name"))
                } footer: {
                    Text(Words.ui("sub.nameOptional"))
                }
            }
            .navigationTitle(Words.ui("sub.addTitle"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    if model.busy {
                        ProgressView()
                    } else {
                        // "Add" (it also updates): a longer label squeezes the title.
                        Button(Words.ui("sub.add")) {
                            model.addSubscription(name: name, url: url) { dismiss() }
                        }
                        .disabled(!url.lowercased().hasPrefix("http"))
                    }
                }
            }
        }
    }
}

/// When something last happened: "just now", "3 hours ago", "never".
func ago(_ iso: String?) -> String {
    guard let iso, let date = ISO8601DateFormatter().date(from: iso) ?? isoFractional.date(from: iso) else {
        return Words.ui("sub.never")
    }
    let s = Date().timeIntervalSince(date)
    if s < 60 { return Words.ui("sub.justNow") }
    if s < 3600 { return Words.ui("sub.min", ["n": String(Int(s / 60))]) }
    if s < 86400 { return Words.ui("sub.hour", ["n": String(Int(s / 3600))]) }
    return Words.ui("sub.day", ["n": String(Int(s / 86400))])
}

private let isoFractional: ISO8601DateFormatter = {
    let f = ISO8601DateFormatter()
    f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
    return f
}()

/// "12h0m0s" -> "12h", as the desktop shows it.
func shortInterval(_ s: String) -> String {
    if s.hasSuffix("0m0s") { return String(s.dropLast(4)) }
    if s.hasSuffix("0s") { return String(s.dropLast(2)) }
    return s
}
