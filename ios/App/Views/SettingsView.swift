import SwiftUI

/// Settings: lines and rules, import, appearance, and about.
struct SettingsView: View {
    @EnvironmentObject private var model: AppModel
    @State private var importText = ""
    @AppStorage(OnboardingView.key) private var guide = ""
    @AppStorage(ThemeChoice.key) private var theme = ThemeChoice.system.rawValue

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    NavigationLink {
                        SubscriptionsView()
                    } label: {
                        SettingsLabel(Words.ui("sub.title"), icon: "dot.radiowaves.up.forward")
                    }
                    NavigationLink {
                        SitesView()
                    } label: {
                        SettingsLabel(Words.ui("sites.title"), icon: "signpost.right.and.left")
                    }
                    NavigationLink {
                        RulesView()
                    } label: {
                        SettingsLabel(Words.ui("rules.title"), icon: "list.number")
                    }
                    NavigationLink {
                        ModulesView()
                    } label: {
                        SettingsLabel(Words.ui("mod.title"), icon: "puzzlepiece.extension")
                    }
                }
                .panelRows()

                Section {
                    TextEditor(text: $importText)
                        .frame(minHeight: 100)
                        .font(.footnote.monospaced())
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .scrollContentBackground(.hidden)
                    HStack {
                        Button("Paste") {
                            importText = UIPasteboard.general.string ?? ""
                        }
                        Spacer()
                        Button("Import") {
                            model.importText(importText)
                            importText = ""
                        }
                        .fontWeight(.semibold)
                        .disabled(importText.isEmpty || model.busy)
                    }
                    .buttonStyle(.borderless)
                } header: {
                    Text("Import nodes")
                } footer: {
                    Text("Share links (vless://, vmess://, ss://, trojan://, hy2://, tuic://), a base64 list, or a Clash or Surge config.")
                }
                .panelRows()

                Section {
                    LinkerSegmented(
                        options: ThemeChoice.allCases.map { SegmentOption(value: $0.rawValue, label: $0.name) },
                        selection: ThemeChoice(rawValue: theme)?.rawValue ?? ThemeChoice.system.rawValue
                    ) { theme = $0 }
                    .accessibilityElement(children: .contain)
                    .accessibilityLabel(Words.ui("set.theme"))
                    .listRowInsets(EdgeInsets(top: Space.m, leading: Space.l, bottom: Space.m, trailing: Space.l))
                    AccentPicker(selection: model.accent) { model.setAccent($0) }
                        .disabled(model.status == nil)
                } header: {
                    Text(Words.ui("set.theme"))
                }
                .panelRows()

                Section {
                    Button(Words.ui("onb.reopenButton")) { guide = "active" }
                        .disabled(guide == "active")
                } header: {
                    Text(Words.ui("onb.reopen"))
                } footer: {
                    Text(Words.ui("onb.reopenHint"))
                }
                .panelRows()

                Section("About") {
                    LabeledContent("Nodes", value: "\(model.status?.nodes ?? 0)")
                    #if targetEnvironment(simulator)
                    LabeledContent("Simulator", value: "proxy on 127.0.0.1:\(Shared.simulatorProxyPort)")
                    #endif
                    Link("Source code (GPL-3.0)", destination: URL(string: "https://github.com/chenhg5/linker")!)
                }
                .panelRows()
            }
            .linkerList()
            .contentMargins(.bottom, tabBarClearance, for: .scrollContent)
            .navigationTitle(Words.ui("nav.settings"))
        }
    }
}

/// A settings row: a monochrome symbol in the accent and a title, as the
/// desktop's sidebar (no colourful icon tiles).
private struct SettingsLabel: View {
    let title: String
    let icon: String

    init(_ title: String, icon: String) {
        self.title = title
        self.icon = icon
    }

    @Environment(\.linkerAccent) private var accent

    var body: some View {
        Label {
            Text(title).foregroundStyle(Palette.fg)
        } icon: {
            Image(systemName: icon)
                .foregroundStyle(accent.ink)
        }
    }
}

/// The accent colours as swatches, each as it looks in the current mode,
/// with the chosen one ringed and named. Linker keeps the choice, so the
/// desktop app and the LAN web page show the same colour
/// (docs/appearance.md).
private struct AccentPicker: View {
    let selection: AccentChoice
    let pick: (AccentChoice) -> Void

    @Environment(\.isEnabled) private var enabled

    var body: some View {
        VStack(alignment: .leading, spacing: Space.s) {
            HStack {
                Text(Words.ui("set.accent")).foregroundStyle(Palette.fg)
                Spacer()
                Text(selection.name).foregroundStyle(Palette.muted)
            }
            HStack(spacing: Space.m) {
                ForEach(AccentChoice.allCases) { a in
                    Button {
                        pick(a)
                    } label: {
                        ZStack {
                            Circle().fill(a.color)
                            Circle().strokeBorder(Palette.line, lineWidth: 1)
                            if a == selection {
                                Image(systemName: "checkmark")
                                    .font(.caption.weight(.bold))
                                    .foregroundStyle(a.onAccent)
                            }
                        }
                        .frame(width: 30, height: 30)
                        .padding(3)
                        .overlay {
                            if a == selection {
                                Circle().strokeBorder(a.color, lineWidth: 2)
                            }
                        }
                        .frame(minWidth: 44, minHeight: 44)
                        .contentShape(Circle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(a.name)
                    .accessibilityAddTraits(a == selection ? .isSelected : [])
                }
            }
            .opacity(enabled ? 1 : 0.5)
            .sensoryFeedback(.selection, trigger: selection)
        }
        .padding(.vertical, Space.xs)
    }
}
