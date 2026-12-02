import SwiftUI

struct HomeView: View {
    @EnvironmentObject private var model: AppModel
    @AppStorage(OnboardingView.key) private var guide = ""

    var body: some View {
        NavigationStack {
            if model.status != nil, OnboardingView.shows(state: guide, nodes: model.status?.nodes) {
                OnboardingView()
            } else {
                home
            }
        }
    }

    private var home: some View {
            List {
                Section {
                    // The whole row connects and disconnects, not only the
                    // switch: the switch just shows the state.
                    Button {
                        model.toggle()
                    } label: {
                        HStack {
                            VStack(alignment: .leading) {
                                Text(model.running ? LocalizedStringKey("Connected") : LocalizedStringKey("Not connected"))
                                    .font(.headline)
                                    .foregroundStyle(.primary)
                                if let t = model.traffic, model.running {
                                    Text("↑ \(formatSpeed(t.upBps))  ↓ \(formatSpeed(t.downBps))")
                                        .font(.caption.monospacedDigit())
                                        .foregroundStyle(.secondary)
                                }
                            }
                            Spacer()
                            Toggle("", isOn: .constant(model.running))
                                .labelsHidden()
                                .allowsHitTesting(false)
                        }
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .disabled(model.busy || model.status == nil)
                    .accessibilityAddTraits(model.running ? .isSelected : [])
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
                            GroupView(name: group.name)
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
            .contentMargins(.bottom, tabBarClearance, for: .scrollContent)
            .navigationTitle("Linker")
    }
}
