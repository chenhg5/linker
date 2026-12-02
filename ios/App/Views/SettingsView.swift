import SwiftUI

/// Settings: import nodes and subscriptions, and about.
struct SettingsView: View {
    @EnvironmentObject private var model: AppModel
    @State private var subName = ""
    @State private var subURL = ""
    @State private var importText = ""

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField("Name", text: $subName)
                    TextField("Subscription URL", text: $subURL)
                        .keyboardType(.URL)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                    Button("Add subscription") {
                        model.addSubscription(name: subName.isEmpty ? "Subscription" : subName, url: subURL)
                        subURL = ""
                    }
                    .disabled(subURL.isEmpty || model.busy)
                } header: {
                    Text("Subscriptions")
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
