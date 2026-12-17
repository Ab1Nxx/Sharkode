import AppKit

enum WriteFailure: Error { case beforeCreation(String) }

struct Receipt {
  let file: URL?
  let message: String
}

enum Writer {
  static let editor = URL(fileURLWithPath: "/System/Applications/TextEdit.app")
  static func save(_ draft: Draft, in dir: URL) throws -> URL {
    try FileManager.default.createDirectory(
      at: dir, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700])
    let file = dir.appendingPathComponent("Pilot-" + UUID().uuidString + ".txt")
    let bytes = Data(draft.text.utf8)
    try bytes.write(to: file, options: .withoutOverwriting)
    guard try Data(contentsOf: file) == bytes else { throw LabError("已新建文件，回读内容不一致，请先检查。") }
    return file
  }
  @MainActor static func create(_ draft: Draft, destination: Destination) async throws -> Receipt {
    switch destination {
    case .file:
      let root = try FileManager.default.url(
        for: .applicationSupportDirectory, in: .userDomainMask, appropriateFor: nil, create: true
      )
      .appendingPathComponent("Sharkode Pilot/Drafts", isDirectory: true)
      let file = try save(draft, in: root)
      do {
        _ = try await NSWorkspace.shared.open(
          [file], withApplicationAt: editor, configuration: NSWorkspace.OpenConfiguration())
        return Receipt(file: file, message: "新文件已回读核对，已用「文本编辑」打开。")
      } catch {
        return Receipt(file: file, message: "已保存并核对文件。文本编辑未能打开，可在访达中查看。")
      }
    case .notes:
      return try await Task.detached(priority: .userInitiated) {
        var actual: NSString?
        let status = PilotCreateNote(draft.html, &actual)
        switch status {
        case 1:
          throw WriteFailure.beforeCreation("无法访问默认文件夹。请检查备忘录账户及系统设置中的「隐私与安全性 → 自动化」，也可以改用文本编辑。")
        case 2: throw WriteFailure.beforeCreation("未能确认默认文件夹为非共享状态，已停止。")
        default:
          guard status == 0, let actual, draft.matches(actual as String) else {
            throw LabError("备忘录可能已新建，未能核对完整内容。请先查看，避免重复创建。")
          }
          return Receipt(file: nil, message: "已在备忘录中新建一条，标题和正文回读一致。")
        }
      }.value
    }
  }
}
