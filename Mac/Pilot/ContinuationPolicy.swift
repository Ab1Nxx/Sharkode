import Foundation

// Actions with side effects are planned individually against a fresh view.
// They cannot be part of a speculative navigation batch.
enum ContinuationPolicy {
  static func isPermissionPrompt(_ text: String) -> Bool {
    let s = Command.trim(text).filter { !$0.isWhitespace }.lowercased()
    return [
      "确认执行", "确认继续", "请确认是否", "是否允许", "可以继续吗", "是否执行", "是否继续", "允许我", "需要我继续", "可以执行吗", "要我执行吗",
      "shalliproceed", "shouldiproceed", "confirmexecution",
    ].contains(where: s.contains)
  }
  static func requiresSingleStep(_ label: String) -> Bool {
    let text = label.folding(
      options: [.diacriticInsensitive, .widthInsensitive, .caseInsensitive],
      locale: Locale(identifier: "en_US_POSIX")
    ).lowercased()
    let compact = text.filter { $0.isLetter || $0.isNumber }
    guard !compact.isEmpty else { return true }
    if [
      "发送", "提交", "删除", "清空", "移除", "废纸篓", "覆盖", "发布", "分享", "付款", "支付", "购买", "转账", "汇款", "下单",
      "同意", "允许", "授权", "确认", "确定", "退出", "安装", "永久", "重置", "邀请", "公开", "上传", "导出", "保存", "执行",
      "运行", "部署", "合并", "批准", "订阅", "解锁", "停用", "抹掉", "撤销", "关闭账号",
    ].contains(where: compact.contains) {
      return true
    }
    let words = Set(text.split(whereSeparator: { !$0.isLetter }).map(String.init))
    return !words.isDisjoint(with: [
      "send", "submit", "delete", "remove", "trash", "erase", "clear", "overwrite", "replace",
      "publish", "share", "pay", "purchase", "buy", "transfer", "order", "allow", "agree",
      "authorize", "grant", "confirm", "ok", "quit", "install", "reset", "invite", "upload",
      "export", "save", "run", "execute", "deploy", "merge", "approve", "subscribe", "unlock",
      "disable", "revoke", "checkout", "post", "apply", "discard",
    ])
  }

}

struct PilotProfile: Codable, Equatable {
  let address: String
  let model: String
  let key: String
  let wire: String
  let stream: Bool
  init(address: String, model: String, key: String, wire: Wire, stream: Bool) throws {
    let api = try Service(address: address, model: model, key: key, wire: wire, stream: stream)
    self.address = address.trimmingCharacters(in: .whitespacesAndNewlines)
    self.model = api.model
    self.key = api.key
    self.wire = api.wire.rawValue
    self.stream = stream
  }
  @MainActor func apply(to lab: Workspace) throws {
    guard let protocolType = Wire(rawValue: wire) else { throw LabError("请重新选择接口协议。") }
    _ = try Service(address: address, model: model, key: key, wire: protocolType, stream: stream)
    lab.address = address
    lab.model = model
    lab.wire = protocolType
    lab.stream = stream
    lab.key = key
    lab.cloud = true
  }
}
