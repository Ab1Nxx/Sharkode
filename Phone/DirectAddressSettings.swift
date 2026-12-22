#if canImport(SharkPeer)
import SwiftUI
import SharkPeer

struct DirectAddressHint: Codable, Equatable {
    let address: String
    let port: Int

    static func key(_ account: String, _ device: String) -> String {
        account + "/direct/" + device.lowercased()
    }

    @MainActor static func read(device: UUID) -> Self? {
        guard let account = SecureStore.read(CloudAccount.self, CloudAccount.storage) else { return nil }
        return SecureStore.read(Self.self, key(PhoneModel.library(account), device.uuidString))
    }
}

struct DirectAddressSettings: View {
    @ObservedObject var model: PhoneModel
    @State private var selection: String?

    private var selected: PairedComputer? {
        model.computers.first { $0.id == selection } ?? model.computers.first
    }

    var body: some View {
        Form {
            if let account = model.historyAccount, let computer = selected {
                Section {
                    if model.computers.count > 1 {
                        Picker("被控电脑", selection: Binding(get: { computer.id }, set: { selection = $0 })) {
                            ForEach(model.computers) { item in
                                Text(verbatim: item.displayName).tag(item.id)
                            }
                        }.accessibilityIdentifier("direct-target-device")
                    } else {
                        LabeledContent("被控电脑", value: computer.displayName)
                    }
                }
                let key = DirectAddressHint.key(account, computer.id)
                DirectAddressEditor(key: key) {
                    if model.historyAccount == account, model.computers.first?.id == computer.id {
                        TailnetSession.reconnect()
                    }
                }.id(key)
            } else {
                Section {
                    Text("绑定电脑后可设置直连地址。")
                        .foregroundStyle(.secondary)
                }
            }
        }
        .contentMargins(.top, 6, for: .scrollContent)
        .scrollDismissesKeyboard(.interactively)
        .stationGlassList()
        .navigationTitle("直连设置")
        .navigationBarTitleDisplayMode(.inline)
    }
}

private struct DirectAddressEditor: View {
    let key: String
    let onSaved: () -> Void
    @State private var saved: DirectAddressHint?
    @State private var address = ""
    @State private var port = ""
    @State private var saveFailed = false
    @State private var result = ""
    @State private var checking = false
    @FocusState private var focused: Field?

    private enum Field: Hashable { case address, port }

    private var typedAddress: String { address.trimmingCharacters(in: .whitespacesAndNewlines) }
    private var typedPort: String { port.trimmingCharacters(in: .whitespacesAndNewlines) }
    private var validAddress: Bool { PeerValidDirectTarget(typedAddress, 0) }
    private var validPort: Int? {
        if typedPort.isEmpty { return 0 }
        guard typedPort.allSatisfy({ $0.isASCII && $0.isNumber }),
              let value = Int(typedPort), (1...65535).contains(value) else { return nil }
        return value
    }
    private var hint: DirectAddressHint? {
        guard validAddress, let validPort else { return nil }
        return DirectAddressHint(address: typedAddress, port: validPort)
    }

    private func load(_ hint: DirectAddressHint?) {
        saved = hint
        address = hint?.address ?? ""
        port = hint.map { $0.port == 0 ? "" : String($0.port) } ?? ""
    }

    private func save(_ hint: DirectAddressHint?) {
        do {
            if let hint { try SecureStore.save(hint, key) }
            else { try SecureStore.remove(key) }
            focused = nil
            load(hint)
            onSaved()
        } catch {
            saveFailed = true
        }
    }

    var body: some View {
        Section {
            LabeledContent("IP / 域名") {
                TextField("自动发现", text: $address)
                    .multilineTextAlignment(.trailing)
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .keyboardType(.URL)
                    .submitLabel(.next)
                    .onSubmit { focused = .port }
                    .focused($focused, equals: .address)
                    .privacySensitive()
                    .accessibilityIdentifier("direct-target-address")
            }
            LabeledContent("UDP 端口") {
                TextField("自动", text: $port)
                    .multilineTextAlignment(.trailing)
                    .keyboardType(.numberPad)
                    .focused($focused, equals: .port)
                    .privacySensitive()
                    .accessibilityIdentifier("direct-target-port")
            }
            if !validAddress && (!typedAddress.isEmpty || !typedPort.isEmpty) {
                Text("请输入有效的 IP 地址或域名。")
                    .font(.footnote).foregroundStyle(.orange)
            } else if validPort == nil {
                Text("UDP 端口可留空，或填写 1–65535。")
                    .font(.footnote).foregroundStyle(.orange)
            }
            Button(checking ? "正在检查…" : "检查地址解析") {
                guard let target = hint else { return }
                focused = nil
                checking = true
                result = ""
                Task {
                    let value = await Task.detached { PeerCheckDirectTarget(target.address, target.port) }.value
                    checking = false
                    guard target == hint else { return }
                    result = ["invalid", "unresolved"].contains(value) ? "未找到可用地址，请检查网络或域名。" : "地址可用（\(value)）。端口与电脑连通性将在连接时验证。"
                }
            }
            .disabled(hint == nil || checking)
            .onChange(of: hint) { result = "" }
            if !result.isEmpty { Text(result).font(.footnote).foregroundStyle(.secondary) }
            Button("保存并应用") { if let hint { save(hint) } }
                .disabled(hint == nil || hint == saved)
                .accessibilityIdentifier("direct-target-save")
            if saved != nil {
                Button("恢复自动发现", role: .destructive) { save(nil) }
                    .accessibilityIdentifier("direct-target-reset")
            }
        } header: {
            Text("直连地址")
        } footer: {
            VStack(alignment: .leading, spacing: 4) {
                Text("例如 203.0.113.10 或 mac.example.com。")
                Text("端口留空时尝试使用协商结果。使用公网端口映射时，请更新电脑端 Sharkode，将外部 UDP 端口转发到电脑的 UDP 52918，然后在此填写外部端口。直连失败后仍可尝试其他线路。")
            }
        }
        .onAppear { load(SecureStore.read(DirectAddressHint.self, key)) }
        .alert("无法保存设置", isPresented: $saveFailed) { Button("好") {} }
    }
}
#endif
