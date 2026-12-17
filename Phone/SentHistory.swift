import SwiftUI
import CryptoKit

extension WindowTarget {
    var historyLabel: String {
        title.isEmpty || title == app ? app : app + " · " + title
    }
}

struct SentCommand: Codable, Identifiable, Sendable {
    let id: String
    let text: String
    let computer: String
    let window: String?
    let date: Date?
    var cleared: Bool? = nil
    var status: String { cleared == true ? "已清除的草稿" : "已发送" }
}

enum SentHistory {
    static func digest(_ string: String) -> String {
        SHA256.hash(data:Data(string.utf8)).map { String(format:"%02x",$0) }.joined()
    }
    private static func directory(_ account: String) -> URL {
        FileManager.default.urls(for:.applicationSupportDirectory,in:.userDomainMask)[0]
            .appendingPathComponent("SentHistory").appendingPathComponent(digest(account))
    }
    static func erase(_ account:String) throws {let dir=directory(account);if FileManager.default.fileExists(atPath:dir.path){try FileManager.default.removeItem(at:dir)}}
    static func contains(_ id: String, account: String) -> Bool {
        FileManager.default.fileExists(atPath:directory(account).appendingPathComponent(id).path)
    }
    static func save(_ command: SentCommand, account: String) throws {
        var dir = directory(account)
        try FileManager.default.createDirectory(at:dir,withIntermediateDirectories:true,
            attributes:[.protectionKey:FileProtectionType.complete])
        var values = URLResourceValues()
        values.isExcludedFromBackup = true
        try dir.setResourceValues(values)
        let url = dir.appendingPathComponent(command.id)
        if !FileManager.default.fileExists(atPath:url.path) {
            try JSONEncoder().encode(command).write(to:url,options:[.atomic,.completeFileProtection])
        }
    }
    static func read(account: String) throws -> [SentCommand] {
        let dir = directory(account)
        guard FileManager.default.fileExists(atPath:dir.path) else { return [] }
        let urls = try FileManager.default.contentsOfDirectory(at:dir,includingPropertiesForKeys:nil,options:.skipsHiddenFiles)
        let decoder = JSONDecoder()
        return try urls.map { try decoder.decode(SentCommand.self,from:Data(contentsOf:$0)) }
            .sorted { ($0.date ?? .distantPast, $0.id) > ($1.date ?? .distantPast, $1.id) }
    }
}

struct HistorySheet: View {
    @Environment(\.locale) private var locale
    @ObservedObject var model: PhoneModel
    @Environment(\.dismiss) private var dismiss
    @State private var records: [SentCommand]?
    @State private var error = ""
    @State private var overwrite: SentCommand?
    @State private var query = ""
    var body: some View {
        NavigationStack {
            Group {
                if !error.isEmpty { ContentUnavailableView(locale.interfaceText(error),systemImage:"exclamationmark.circle") }
                else if let records, records.isEmpty { ContentUnavailableView(locale.interfaceText("还没有指令记录"),systemImage:"clock.arrow.circlepath") }
                else if let records {
                    let needle = query.trimmingCharacters(in:.whitespacesAndNewlines)
                    let matches = records.filter { record in
                        needle.isEmpty || [record.text,record.computer,record.window ?? "",locale.interfaceText(record.status)].contains { $0.localizedCaseInsensitiveContains(needle) }
                    }
                    if matches.isEmpty { ContentUnavailableView.search(text:needle) }
                    else { List(matches) { command in
                        NavigationLink {
                            ScrollView {
                                VStack(alignment:.leading,spacing:16) {
                                    Text([command.computer,command.window].compactMap{$0}.joined(separator:" · ")).font(.caption).foregroundStyle(.secondary)
                                    Text(locale.interfaceText(command.status)).font(.caption.weight(.medium))
                                    Text(command.text).textSelection(.enabled).frame(maxWidth:.infinity,alignment:.leading)
                                }.padding()
                            }.navigationTitle(locale.interfaceText("指令")).navigationBarTitleDisplayMode(.inline)
                             .toolbar(.visible, for:.navigationBar)
                             .toolbar {
                                if model.target != nil {
                                    Button(locale.interfaceText("取回编辑")) {
                                        if model.draft.isEmpty || model.draft == command.text { restore(command) }
                                        else { overwrite = command }
                                    }
                                }
                             }
                        } label: {
                            VStack(alignment:.leading,spacing:7) {
                                Text(locale.interfaceText(command.status)).font(.caption2).foregroundStyle(.secondary)
                                Text(command.text).lineLimit(2)
                                HStack {
                                    Text([command.computer,command.window].compactMap{$0}.joined(separator:" · ")).lineLimit(1)
                                    Spacer()
                                    if let date = command.date { Text(date, format: .dateTime.month().day().hour().minute()) }
                                    else { Text(locale.interfaceText("上版记录")) }
                                }.font(.caption).foregroundStyle(.secondary)
                            }.padding(.vertical,4)
                        }.accessibilityIdentifier("sent-command-" + command.id)
                    }
                    }
                } else { StationLoading(label:"正在读取历史",inline:true) }
            }
            .frame(maxWidth:.infinity,maxHeight:.infinity)
            .toolbar(.hidden, for:.navigationBar)
            .searchable(text:$query,prompt:Text(locale.interfaceText("搜索指令记录")))
            .scrollDismissesKeyboard(.interactively)
            .accessibilityElement(children:.contain).accessibilityIdentifier("history-sheet")
            .accessibilityAction(.escape) { dismiss() }
        }
        .task(id:model.historyAccount) {
            guard let key=model.historyAccount else { records=[];return }
            do {
                let result = try await Task.detached(priority:.userInitiated) { try SentHistory.read(account:key) }.value
                if !Task.isCancelled { records=result }
            } catch { self.error="未能读取本机指令记录" }
        }
        .alert(locale.interfaceText("替换当前草稿？"),isPresented:Binding(get:{overwrite != nil},set:{if !$0 {overwrite=nil}}),presenting:overwrite) { command in
            Button(locale.interfaceText("取回编辑")) { restore(command) }
            Button(locale.interfaceText("取消"),role:.cancel) {}
        }.tint(.primary)
    }
    private func restore(_ command:SentCommand) {
        model.draft=command.text
        model.preserveDraft()
        dismiss()
    }
}
