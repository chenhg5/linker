import SwiftUI

/// Settings: import nodes and subscriptions, and about.
struct SettingsView: View {
    @EnvironmentObject private var model: AppModel
    @State private var importText = ""
    @AppStorage(OnboardingView.key) private var guide = ""

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    NavigationLink {
                        SubscriptionsView()
                    } label: {
                        Label(Words.ui("sub.title"), systemImage: "dot.radiowaves.up.forward")
                    }
                    NavigationLink {
                        RulesView()
                    } label: {
                        Label(Words.ui("rules.title"), systemImage: "list.number")
                    }
                    NavigationLink {
                        ModulesView()
                    } label: {
                        Label(Words.ui("mod.title"), systemImage: "puzzlepiece.extension")
                    }
                }

                Section {
                    TextEditor(text: $importText)
                        .frame(minHeight: 100)
                        .font(.footnote.monospaced())
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                    HStack {
                        Button("Paste") {
                            importText = UIPasteboard.general.string ?? ""
                        }
                        Spacer()
                        Button("Import") {
                            model.importText(importText)
                            importText = ""
                        }
                        .disabled(importText.isEmpty || model.busy)
                    }
                } header: {
                    Text("Import nodes")
                } footer: {
                    Text("Share links (vless://, vmess://, ss://, trojan://, hy2://, tuic://), a base64 list, or a Clash or Surge config.")
                }

                Section {
                    Button(Words.ui("onb.reopenButton")) { guide = "active" }
                        .disabled(guide == "active")
                } header: {
                    Text(Words.ui("onb.reopen"))
                } footer: {
                    Text(Words.ui("onb.reopenHint"))
                }

                Section("About") {
                    LabeledContent("Nodes", value: "\(model.status?.nodes ?? 0)")
                    #if targetEnvironment(simulator)
                    LabeledContent("Simulator", value: "proxy on 127.0.0.1:\(Shared.simulatorProxyPort)")
                    #endif
                    Link("Source code (GPL-3.0)", destination: URL(string: "https://github.com/chenhg5/linker")!)
                }
            }
            .contentMargins(.bottom, tabBarClearance, for: .scrollContent)
            .navigationTitle("Settings")
        }
    }
}
