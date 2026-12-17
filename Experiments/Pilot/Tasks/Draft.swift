import Foundation

enum Destination: String, CaseIterable {
  case notes = "备忘录"
  case file = "文本编辑"
}

struct Draft: Equatable {
  let title: String
  let body: String
  var text: String { title + "\n" + body }
  init(_ title: String, _ body: String) throws {
    let title = title.trimmingCharacters(in: .whitespacesAndNewlines)
    let body = body.replacingOccurrences(of: "\r\n", with: "\n").trimmingCharacters(
      in: .whitespacesAndNewlines)
    guard !title.isEmpty, title.count <= 80, !title.contains(where: { $0.isNewline }),
      !body.isEmpty, body.count <= 4000,
      ![title, body].joined().unicodeScalars.contains(where: {
        ($0.value != 10 && CharacterSet.controlCharacters.contains($0))
          || (0x202A...0x202E).contains($0.value) || (0x2066...0x2069).contains($0.value)
      })
    else { throw LabError("请检查草稿。标题限一行 80 字，正文限 4000 字，均不能为空。") }
    self.title = title
    self.body = body
  }
  static func decode(_ raw: String) throws -> Draft {
    var s = raw.trimmingCharacters(in: .whitespacesAndNewlines)
    if s.hasPrefix("```json\n") && s.hasSuffix("\n```") { s = String(s.dropFirst(8).dropLast(4)) }
    guard s.utf8.count <= 32000,
      let obj = try? JSONSerialization.jsonObject(with: Data(s.utf8)) as? [String: String],
      obj.count == 2, let title = obj["title"], let body = obj["body"]
    else {
      throw LabError("模型没有返回标题和正文，未写入。可以重试或选择本地模板。")
    }
    return try Draft(title, body)
  }
  var html: String {
    let lines = text.components(separatedBy: "\n")
    return lines.enumerated().map { i, line in
      let escaped = line.replacingOccurrences(of: "&", with: "&amp;")
        .replacingOccurrences(of: "<", with: "&lt;").replacingOccurrences(of: ">", with: "&gt;")
        .replacingOccurrences(of: "\"", with: "&quot;").replacingOccurrences(of: "'", with: "&#39;")
        .replacingOccurrences(of: "  ", with: "&#160; ")
      return i == 0
        ? "<div><b>\(escaped)</b></div>" : "<div>\(escaped.isEmpty ? "<br>" : escaped)</div>"
    }.joined()
  }
  func matches(_ actual: String) -> Bool {
    func normalized(_ s: String) -> String {
      s.replacingOccurrences(of: "\u{a0}", with: " ").replacingOccurrences(of: "\r\n", with: "\n")
        .replacingOccurrences(of: "\u{2028}", with: "\n").trimmingCharacters(in: .newlines)
    }
    return normalized(actual) == normalized(text)
  }
}

struct WritingRequest {
  let text: String
  let day: String
  init(_ input: String, now: Date = Date()) throws {
    text = input.trimmingCharacters(in: .whitespacesAndNewlines)
    guard !text.isEmpty, text.count <= 1000 else { throw LabError("请输入 1 到 1000 字的写作指令。") }
    let blocked = [
      "删除笔记", "删除备忘录", "覆盖原", "清空备忘录", "发送邮件", "发送给", "转账", "付款", "执行命令", "运行脚本", "读取笔记",
    ]
    guard !blocked.contains(where: text.contains) else {
      throw LabError("目前只能起草新内容，不能读取旧笔记、修改、发送或付款。")
    }
    let f = DateFormatter()
    f.locale = Locale(identifier: "zh_CN")
    f.dateFormat = "M月d日 EEEE"
    let offset = text.contains("后天") ? 2 : text.contains("明天") || text.contains("明日") ? 1 : 0
    guard let date = Calendar.current.date(byAdding: .day, value: offset, to: now) else {
      throw LabError("无法确定日期。")
    }
    day = f.string(from: date)
  }
  var prompt: String {
    """
    你只负责起草一篇新笔记，无权执行操作。只输出一个 JSON 对象，键恰为 title 和 body，值为纯文本字符串，正文用换行符分段。标题单行不超过80字，正文不超过1500字。不要输出代码、HTML、链接或工具调用。不知道的事实不要编造。没有读取笔记或日历的能力。计划参考日期为\(day)。按用户语言撰写。
    用户写作需求如下
    \(text)
    """
  }
  func local() throws -> Draft {
    for prefix in ["帮我记一下", "帮我记下", "记一下", "记下", "记录一下", "记录", "速记"] {
      if let range = text.range(of: prefix) {
        let content = String(text[range.upperBound...]).trimmingCharacters(
          in: CharacterSet(charactersIn: " ：:,，\n"))
        return try Draft("随手记 · " + day, content)
      }
    }
    guard text.contains("计划") || text.contains("安排") || text.contains("日程") else {
      throw LabError("本地支持工作计划和「记下…」。其他写作任务请选择「中转站模型」。")
    }
    let topic = text.split(maxSplits: 1, whereSeparator: { $0 == "：" || $0 == ":" }).dropFirst()
      .first
    let title = "工作计划 · " + day
    let focus = topic.map { String($0) } ?? "梳理今天最重要的任务，明确完成标准"
    return try Draft(
      title,
      """
      09:00  \(focus)
      09:30  集中处理优先级最高的一项工作，留出两小时不安排会议。
      11:30  记录进展和阻碍，列出需要协助的问题。

      14:00  跟进协作事项，确认负责人和交付时间。
      15:00  完成剩余工作，检查上午的成果。
      17:30  复盘今天的进展，记下下一步。
      """)
  }
}
