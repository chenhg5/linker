import SwiftUI

/// Lines: the main group's members; every policy group under Advanced.
struct LinesView: View {
    @EnvironmentObject private var model: AppModel

    var body: some View {
        NavigationStack {
            List {
                if let group = model.mainGroup {
                    MemberList(group: group)
                }
                let others = (model.status?.groups ?? []).filter { $0.name != model.mainGroup?.name }
                if !others.isEmpty {
                    Section("Advanced: policy groups") {
                        ForEach(others) { group in
                            NavigationLink {
                                GroupView(group: group)
                            } label: {
                                LabeledContent(group.name, value: group.now ?? group.selected)
                            }
                        }
                    }
                }
            }
            .contentMargins(.bottom, tabBarClearance, for: .scrollContent)
            .navigationTitle("Lines")
            .toolbar {
                if let group = model.mainGroup {
                    Button("Test") { model.test(group: group.name) }
                        .disabled(model.busy)
                }
            }
        }
    }
}

/// One policy group's members.
struct GroupView: View {
    @EnvironmentObject private var model: AppModel
    let group: GroupState

    /// The live state of the group (it changes as lines are picked).
    private var live: GroupState {
        model.status?.groups?.first { $0.name == group.name } ?? group
    }

    var body: some View {
        List {
            MemberList(group: live)
        }
        .navigationTitle(group.name)
        .toolbar {
            Button("Test") { model.test(group: group.name) }
                .disabled(model.busy)
        }
    }
}

private struct MemberList: View {
    @EnvironmentObject private var model: AppModel
    let group: GroupState

    var body: some View {
        Section(group.name) {
            ForEach(group.members, id: \.self) { member in
                Button {
                    if group.type == "select" {
                        model.select(group: group.name, member: member)
                    }
                } label: {
                    HStack {
                        Text(member).foregroundStyle(.primary)
                        Spacer()
                        if let d = model.delays[member] {
                            if let ms = d.ms {
                                Text("\(ms) ms").font(.caption.monospacedDigit()).foregroundStyle(latencyColor(ms))
                            } else {
                                Text(Words.delayFailure(d)?.label ?? String(localized: "Timeout"))
                                    .font(.caption)
                                    .foregroundStyle(.red)
                            }
                        }
                        if member == group.selected {
                            Image(systemName: "checkmark").foregroundStyle(Color.accentColor)
                        }
                    }
                }
                .disabled(group.type != "select")
            }
        }
    }
}
