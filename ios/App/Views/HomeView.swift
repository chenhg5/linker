import SwiftUI

struct HomeView: View {
    @EnvironmentObject private var model: AppModel

    var body: some View {
        NavigationStack {
            List {
                Section {
                    Toggle(isOn: Binding(get: { model.running }, set: { _ in model.toggle() })) {
                        VStack(alignment: .leading) {
                            Text(model.running ? LocalizedStringKey("Connected") : LocalizedStringKey("Not connected"))
                                .font(.headline)
                            if let t = model.traffic, model.running {
                                Text("↑ \(formatSpeed(t.upBps))  ↓ \(formatSpeed(t.downBps))")
                                    .font(.caption.monospacedDigit())
                                    .foregroundStyle(.secondary)
                            }
                        }
                    }
                    .disabled(model.busy || model.status == nil)
                }

                Section("Mode") {
                    Picker("Mode", selection: Binding(get: { model.status?.mode ?? "rule" }, set: { model.setMode($0) })) {
                        Text("Rule").tag("rule")
                        Text("Global").tag("global")
                        Text("Direct").tag("direct")
                    }
                    .pickerStyle(.segmented)
                    .disabled(model.status == nil)
                }

                Section("Line") {
                    if let group = model.mainGroup {
                        NavigationLink {
                            GroupView(group: group)
                        } label: {
                            LabeledContent(group.name, value: group.now ?? group.selected)
                        }
                    } else {
                        Text("Add a subscription or nodes in Settings.")
                            .foregroundStyle(.secondary)
                    }
                }

                if let error = model.status?.lastError, !error.isEmpty {
                    Section("Last error") {
                        Text(error).font(.footnote).foregroundStyle(.red)
                    }
                }
            }
            .navigationTitle("Linker")
        }
    }
}
