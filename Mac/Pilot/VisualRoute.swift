import AppKit

// The choice of workspace is independent from whether a running window has
// finished loading. In particular nil never implicitly means "use a text LLM".
enum PilotTarget: Equatable {
  case automatic, whiteboard, pinned
}

enum VisualRoute: Equatable {
  case local
  case task(Launch?)
  case open(Launch)
  case awaitingName
  case pause

  static func decide(_ raw: String, target: PilotTarget, followUp: AppQuestion?, demo: Bool) -> Self
  {
    if demo || Command.stopPhrase(raw) { return .local }
    if Spoken.negated(raw) {
      // Keep restrictions attached to a positive request. An isolated
      // negative instruction never launches or manipulates a window.
      guard target != .whiteboard, let split = raw.firstIndex(where: { "，,。；;".contains($0) })
      else { return .pause }
      let head = Command.trim(String(raw[..<split]))
      let rest = Command.trim(String(raw[split...]))
      guard !head.isEmpty, !rest.isEmpty, !Spoken.negated(head), !Command.fragment(head),
        !["取消", "不要了", "算了", "别动", "停止", "不用了", "不要打开", "不用打开", "别打开", "别启动", "不打开"].contains(
          where: rest.contains),
        !["不要", "不用", "别"].contains(rest)
      else { return .pause }
      if let (app, tail) = Launch.parse(raw), app != .pad, !tail.isEmpty { return .task(app) }
      return .task(nil)
    }
    if let reply = followUp?.answer(raw) { return .open(reply) }
    if let (app, rest) = Launch.parse(raw) {
      if app == .pad { return .local }
      return rest.isEmpty ? .open(app) : .task(app)
    }
    if Launch.request(raw) == "" { return .awaitingName }
    if Command.fragment(raw) { return .pause }
    if target == .whiteboard { return .local }
    if target == .automatic, let app = scopedApplication(raw) { return .task(app) }
    return .task(nil)
  }
}

extension VisualRoute {
  // Resolve the subject, never the action. Match an installed name at the
  // start of a clause only, so text to type cannot cause an app switch.
  static func scopedApplication(_ raw: String) -> Launch? {
    let clause = Spoken.strip(Spoken.clean(raw), ["我让", "让", "在", "用", "把", "去"])
    guard let (app, _) = Launch.leadingApplication(clause), app != .pad else { return nil }
    return app
  }
}

// Keep the latest goal scoped to its original window. An interrupted goal may have partial effects.
struct PilotTurn {
  let window: WindowRef
  let goal: String
  let time: ContinuousClock.Instant
  var finished = true
  func context(for target: WindowRef, at now: ContinuousClock.Instant = .now) -> String? {
    guard window.sameWindow(as: target), time.duration(to: now) < .seconds(45), goal.count <= 200
    else { return nil }
    if !finished {
      return "同一窗口上一句尚未完成，可能已有部分动作。若本句是补充或更正，理解为同一目标并核对当前画面，不能重复已经发生的动作。若是新指令，只执行最新指令。上一句："
        + String(reflecting: goal)
    }
    return "同一窗口已完成的上一句，仅用于理解指代，不能据此重做或扩大当前请求：" + String(reflecting: goal)
  }
}

// Only query WindowServer metadata here. No screen pixels are collected while
// idle. Skip Pilot panels, never skip past a protected app to operate behind it.
@MainActor enum ForegroundTarget {
  static func select(frontPID: pid_t?, own: pid_t, windows: [WindowRef], top: WindowRef?)
    -> WindowRef?
  {
    guard let frontPID else { return nil }
    if frontPID == own { return top }
    return windows.first(where: { $0.pid == frontPID })
  }
  static func resolve(_ windows: [WindowRef]) -> WindowRef? {
    let front = NSWorkspace.shared.frontmostApplication
    return select(
      frontPID: front?.processIdentifier, own: ProcessInfo.processInfo.processIdentifier,
      windows: windows.filter { WindowRef.supported($0.bundle) },
      top: windows.first.flatMap { WindowRef.supported($0.bundle) ? $0 : nil })
  }
}

// Only handle complete, unambiguous navigation locally. A description, compound
// instruction or uncertain match belongs to the visual planner.
enum DirectNavigation: Equatable {
  case scroll(Int)
  case click(String)

  init?(_ utterance: String) {
    let text = Spoken.clean(utterance)
    switch text {
    case "下滑", "往下滑", "向下滑", "向下滚动", "往下滚动", "下翻一页", "向下翻页": self = .scroll(-420)
    case "上滑", "往上滑", "向上滑", "向上滚动", "往上滚动", "上翻一页", "向上翻页": self = .scroll(420)
    default:
      let verbatim = Spoken.strip(utterance, ["请", "帮我", "麻烦你", "麻烦", "给我"])
      guard let prefix = ["点击", "点一下", "点按"].first(where: verbatim.hasPrefix) else { return nil }
      var title = Command.trim(String(verbatim.dropFirst(prefix.count)))
      if title.hasPrefix("「"), title.hasSuffix("」") { title = String(title.dropFirst().dropLast()) }
      guard !title.isEmpty, title.count <= 48,
        !["然后", "并且", "，", ",", "。", "；", "再点", "之后"].contains(where: title.contains),
        !ContinuationPolicy.requiresSingleStep(title)
      else { return nil }
      self = .click(title)
    }
  }

  @MainActor func perform(on surface: DesktopSurface) async throws -> String? {
    try Task.checkCancellation()
    switch self {
    case .scroll(let amount):
      try await surface.perform(.scroll(amount), in: PilotFrame(items: [], image: nil))
      return amount < 0 ? "已向下滚动" : "已向上滚动"
    case .click(let title):
      let frame = try await surface.read()
      let matches = frame.items.filter { $0.role != "text" && $0.label == title }
      guard matches.count == 1, let item = matches.first,
        ["AXButton", "AXTab", "AXRadioButton", "AXCheckBox"].contains(item.role),
        !ContinuationPolicy.requiresSingleStep(item.label)
      else { return nil }
      try Task.checkCancellation()
      try await surface.perform(.click(item.id), in: frame)
      return "已点击「" + title + "」"
    }
  }
}
