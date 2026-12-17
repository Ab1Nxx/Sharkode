import AppKit
import ApplicationServices
import ScreenCaptureKit

struct WindowRef: Identifiable, Equatable {
  let id: CGWindowID
  let pid: pid_t
  let box: CGRect
  let name: String
  let bundle: String
  var label: String { "\(name) · \(id)" }
  static func supported(_ id: String) -> Bool {
    ![
      "password", "keychain", "securityagent", "systempreferences", "terminal", "iterm",
      "wallet", "bitwarden", "keepass", "1password",
    ].contains(where: id.lowercased().contains)
  }
  static func list(includingProtected: Bool = false) -> [Self] {
    let rows =
      CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements], kCGNullWindowID)
      as? [[String: Any]] ?? []
    return rows.compactMap { row in
      guard row[kCGWindowLayer as String] as? Int == 0,
        let pid = row[kCGWindowOwnerPID as String] as? pid_t,
        pid != ProcessInfo.processInfo.processIdentifier,
        let id = row[kCGWindowNumber as String] as? CGWindowID,
        let raw = row[kCGWindowBounds as String] as? NSDictionary,
        let rect = CGRect(dictionaryRepresentation: raw),
        rect.width > 110, rect.height > 80, let app = NSRunningApplication(processIdentifier: pid),
        app.activationPolicy == .regular, let name = app.localizedName,
        let bundle = app.bundleIdentifier,
        includingProtected || Self.supported(bundle)
      else { return nil }
      return Self(id: id, pid: pid, box: rect, name: name, bundle: bundle)
    }
  }
  // Include minimized windows and other Spaces so surfacing an old document
  // cannot be mistaken for a newly created window.
  func windowIDs() -> Set<CGWindowID>? {
    guard
      let rows = CGWindowListCopyWindowInfo([.optionAll, .excludeDesktopElements], kCGNullWindowID)
        as? [[String: Any]]
    else { return nil }
    let ids = Set(
      rows.compactMap { row -> CGWindowID? in
        guard row[kCGWindowOwnerPID as String] as? pid_t == pid else { return nil }
        return row[kCGWindowNumber as String] as? CGWindowID
      })
    return ids.contains(id) ? ids : nil
  }
  // Follow only a window that did not exist immediately before our
  // navigation in this very process. Never jump to another open document.
  func acceptsNewWindow(_ next: Self, existing: Set<CGWindowID>, elapsed: Duration) -> Bool {
    next.pid == pid && next.bundle == bundle && next.id != id && !existing.contains(next.id)
      && elapsed >= .zero && elapsed < .seconds(2) && Self.supported(next.bundle)
  }
  func sameWindow(as other: Self) -> Bool {
    id == other.id && pid == other.pid && bundle == other.bundle
  }
  func unchanged() -> Bool { Self.list().contains(self) }
  static func point(_ raw: String, in bounds: CGRect) throws -> CGPoint {
    guard raw.utf8.count < 100,
      let pair = try? JSONDecoder().decode([Int].self, from: Data(raw.utf8)), pair.count == 2,
      pair.allSatisfy({ (1...999).contains($0) })
    else { throw LabError("模型未能定位目标。没有执行点击。") }
    return CGPoint(
      x: bounds.minX + CGFloat(pair[0]) * bounds.width / 1000,
      y: bounds.minY + CGFloat(pair[1]) * bounds.height / 1000)
  }
}

@MainActor final class WindowDriver {
  let ref: WindowRef
  let app: NSRunningApplication
  let root: AXUIElement
  let window: AXUIElement
  typealias AX = PilotAX
  static func attr(_ e: AXUIElement, _ key: String) -> CFTypeRef? { AX.attr(e, key) }
  static func element(_ e: AXUIElement, _ key: String) -> AXUIElement? {
    guard let obj = attr(e, key), CFGetTypeID(obj) == AXUIElementGetTypeID() else { return nil }
    return (obj as! AXUIElement)
  }
  static func name(_ e: AXUIElement) -> String {
    for k in [kAXTitleAttribute, kAXDescriptionAttribute, kAXHelpAttribute] {
      if let s = attr(e, k) as? String, !s.isEmpty { return s }
    }
    return ""
  }
  // WindowServer may publish a splash window before the accessibility
  // hierarchy exists. Require stable geometry and focus before the first read.
  static func launched(from first: WindowRef) async throws -> WindowDriver {
    guard let app = NSRunningApplication(processIdentifier: first.pid),
      app.bundleIdentifier == first.bundle
    else { throw LabError("目标应用已变化。") }
    let start = ContinuousClock.now
    var observed: WindowRef?
    var hadFocus = false
    repeat {
      try Task.checkCancellation()
      guard !app.isTerminated, !hadFocus || app.isActive else { throw LabError("目标应用已切换。") }
      hadFocus = hadFocus || app.isActive
      let candidate = WindowRef.list().first { $0.pid == first.pid && $0.bundle == first.bundle }
      if let candidate, candidate == observed, app.isActive,
        let driver = try? WindowDriver(candidate), driver.valid()
      {
        return driver
      }
      observed = candidate
      try await Task.sleep(for: .milliseconds(75))
    } while start.duration(to: .now) < .seconds(2)
    throw LabError("应用已打开，暂时未找到稳定的前台窗口。")
  }
  init(_ ref: WindowRef) throws {
    guard AXIsProcessTrusted() else { throw LabError("外部窗口需要辅助功能权限。点「辅助功能」后在系统设置中授权。") }
    guard ref.unchanged(), let app = NSRunningApplication(processIdentifier: ref.pid),
      app.bundleIdentifier == ref.bundle
    else { throw LabError("窗口已变化，请重新选择。") }
    self.ref = ref
    self.app = app
    let root = AXUIElementCreateApplication(ref.pid)
    AXUIElementSetMessagingTimeout(root, 0.2)
    self.root = root
    let wins = Self.attr(root, kAXWindowsAttribute) as? [AXUIElement] ?? []
    let matches = wins.filter { (try? AX.frame($0, limit: 32768)) == ref.box }
    guard matches.count == 1, let win = matches.first else {
      throw LabError("未能唯一匹配窗口，请分开重叠的窗口或重新选择。")
    }
    window = win
  }
  func valid() -> Bool {
    !app.isTerminated && app.isActive && (try? AX.frame(window, limit: 32768)) == ref.box
      && Self.element(root, kAXFocusedWindowAttribute).map { CFEqual($0, window) } == true
      && (Self.attr(window, "AXSheets") as? [AXUIElement] ?? []).isEmpty
      && WindowRef.list().first(where: { $0.pid == ref.pid }) == ref
  }
  func activate() async throws {
    try Task.checkCancellation()
    guard ref.unchanged(), !app.isTerminated else { throw LabError("窗口已经变化，请重新选择。") }
    if valid() { return }
    NSApp.yieldActivation(to: app)
    app.activate(options: [])
    AXUIElementPerformAction(window, kAXRaiseAction as CFString)
    for _ in 0..<12 {
      try await Task.sleep(for: .milliseconds(30))
      if valid() { return }
    }
    throw LabError("无法锁定所选窗口。请关闭弹窗并重试。")
  }
  static func isEditor(_ e: AXUIElement) -> Bool {
    guard !secure(e), let role = attr(e, kAXRoleAttribute) as? String,
      attr(e, kAXEnabledAttribute) as? Bool != false,
      attr(e, "AXEditable") as? Bool != false
    else { return false }
    return ["AXTextField", "AXTextArea", "AXComboBox"].contains(role)
      || (["AXGroup", "AXWebArea"].contains(role) && attr(e, "AXEditable") as? Bool == true)
  }

  func focusedEditor() throws -> AXUIElement? {
    guard valid() else { throw LabError("窗口已切换，已暂停输入。") }
    guard let f = Self.element(root, kAXFocusedUIElementAttribute) else { return nil }
    if Self.secure(f) { throw LabError("这是受保护的输入框，请手动填写。") }
    guard Self.isEditor(f) else { return nil }
    guard let parent = Self.element(f, kAXWindowAttribute), CFEqual(parent, window) else {
      throw LabError("无法核对输入框所在的窗口，已暂停输入。")
    }
    if let selection = Self.attr(f, kAXSelectedTextRangeAttribute),
      CFGetTypeID(selection) == AXValueGetTypeID()
    {
      var range = CFRange()
      guard AXValueGetValue(selection as! AXValue, .cfRange, &range), range.location >= 0 else {
        throw LabError("应用没有提供有效的输入位置。")
      }
      guard range.length == 0 else { throw LabError("有文字被选中，已暂停以免覆盖。") }
    } else {
      // Some editors expose the selection as text instead of a range.
      guard let selected = Self.attr(f, kAXSelectedTextAttribute) as? String else {
        throw LabError("这个编辑器没有提供光标位置，无法安全输入。")
      }
      guard selected.isEmpty else { throw LabError("有文字被选中，已暂停以免覆盖。") }
    }
    return f
  }
  func field() throws -> AXUIElement {
    guard let field = try focusedEditor() else { throw LabError("还没有找到可以输入的位置。") }
    return field
  }
  static func secure(_ e: AXUIElement) -> Bool {
    let sub = attr(e, kAXSubroleAttribute) as? String ?? ""
    return sub.localizedCaseInsensitiveContains("secure")
      || attr(e, "AXProtectedContent") as? Bool == true
  }
  func locate(_ label: String) async throws -> CGPoint? {
    let limit = ContinuousClock.now.advanced(by: .seconds(1))
    var queue = [window]
    var index = 0
    var matches = [CGPoint]()
    while index < queue.count && index < 650 && ContinuousClock.now < limit {
      let obj = queue[index]
      index += 1
      if index % 16 == 0 {
        await Task.yield()
        try Task.checkCancellation()
      }
      if Self.secure(obj) { continue }
      if let r = Self.attr(obj, kAXRoleAttribute) as? String,
        [
          "AXButton", "AXCheckBox", "AXTextField", "AXRadioButton", "AXLink", "AXMenuButton",
          "AXPopUpButton", "AXStaticText", "AXTab",
        ].contains(r)
      {
        var title = Self.name(obj)
        if title.isEmpty && r == "AXStaticText" {
          title = Self.attr(obj, kAXValueAttribute) as? String ?? ""
        }
        if Command.trim(title).caseInsensitiveCompare(label) == .orderedSame,
          let rect = try? AX.frame(obj)
        {
          let p = CGPoint(x: rect.midX, y: rect.midY)
          if ref.box.contains(p) && !matches.contains(p) { matches.append(p) }
        }
      }
      if let children = Self.attr(obj, kAXChildrenAttribute) as? [AXUIElement] {
        queue.append(contentsOf: children.prefix(700))
      }
    }
    guard matches.count <= 1 else { throw LabError("有多个同名控件，已停止。请改用看图定位。") }
    return index == queue.count ? matches.first : nil
  }
  func hit(_ p: CGPoint) throws -> AXUIElement {
    var obj: AXUIElement?
    guard valid(), ref.box.insetBy(dx: 2, dy: 2).contains(p),
      AXUIElementCopyElementAtPosition(AXUIElementCreateSystemWide(), Float(p.x), Float(p.y), &obj)
        == .success,
      let obj,
      CFEqual(obj, window)
        || Self.element(obj, kAXWindowAttribute).map({ CFEqual($0, window) }) == true,
      !Self.secure(obj), Self.attr(obj, kAXEnabledAttribute) as? Bool != false
    else { throw LabError("控件被遮挡、不可操作或已更改。") }
    return obj
  }
  func capture() async throws -> Data {
    guard valid() else { throw LabError("窗口已改变。") }
    if let f = Self.element(root, kAXFocusedUIElementAttribute), Self.secure(f) {
      throw LabError("请离开密码框。")
    }
    let windows = try await SCShareableContent.excludingDesktopWindows(
      true, onScreenWindowsOnly: true
    ).windows
    guard
      let w = windows.first(where: {
        $0.windowID == ref.id && $0.owningApplication?.processID == ref.pid && $0.frame == ref.box
      })
    else { throw LabError("无法读取目标窗口。") }
    let config = SCStreamConfiguration()
    let ratio = min(1.5, 1280 / max(ref.box.width, ref.box.height))
    config.width = Int(ref.box.width * ratio)
    config.height = Int(ref.box.height * ratio)
    config.showsCursor = false
    config.ignoreShadowsSingleWindow = true
    let img = try await SCScreenshotManager.captureImage(
      contentFilter: SCContentFilter(desktopIndependentWindow: w), configuration: config)
    guard valid(),
      let png = NSBitmapImageRep(cgImage: img).representation(using: .png, properties: [:])
    else { throw LabError("无法生成窗口预览。") }
    return png
  }
  static func screen(_ point: CGPoint) -> CGPoint {
    CGPoint(x: point.x, y: CGDisplayBounds(CGMainDisplayID()).maxY - point.y)
  }
  static func wheel(at p: CGPoint, delta: Int) throws -> CGEvent {
    guard let value = Int32(exactly: delta), value != 0,
      let event = CGEvent(
        scrollWheelEvent2Source: nil, units: .pixel, wheelCount: 1,
        wheel1: value, wheel2: 0, wheel3: 0)
    else { throw LabError("无法生成滚动事件。") }
    event.location = p
    event.flags = []
    return event
  }
  func mouse(_ p: CGPoint, delta: Int = 0) throws {
    if delta != 0 {
      guard valid(), ref.box.contains(p), ref.unchanged() else {
        throw LabError("滚动区域已改变，已停止。")
      }
      _ = try hit(p)
      try Task.checkCancellation()
      try Self.wheel(at: p, delta: delta).postToPid(ref.pid)
      return
    }
    let relative = Self.screen(CGPoint(x: p.x - ref.box.minX, y: p.y - ref.box.minY))
    // Same window-relative coordinates as Mac/Desktop.swift. Do not warp the user's mouse.
    func make(_ kind: NSEvent.EventType) throws -> CGEvent {
      guard
        let e = NSEvent.mouseEvent(
          with: kind, location: relative, modifierFlags: [],
          timestamp: ProcessInfo.processInfo.systemUptime, windowNumber: Int(ref.id), context: nil,
          eventNumber: 0, clickCount: 1, pressure: kind == .leftMouseDown ? 1 : 0)?.cgEvent?.copy()
      else { throw LabError("生成窗口鼠标事件失败。") }
      e.flags = []
      return e
    }
    let down = try make(.leftMouseDown)
    let up = try make(.leftMouseUp)
    down.postToPid(ref.pid)
    up.postToPid(ref.pid)
  }
  static func caret(_ field: AXUIElement) -> Int? {
    guard let raw = attr(field, kAXSelectedTextRangeAttribute),
      CFGetTypeID(raw) == AXValueGetTypeID()
    else { return nil }
    var range = CFRange()
    guard AXValueGetValue(raw as! AXValue, .cfRange, &range), range.location >= 0, range.length == 0
    else { return nil }
    return range.location
  }
  // Compare just the inserted span locally. Never include editor contents in
  // a model request for this check, and never replay an uncertain write.
  func hasInsertion(_ text: String, in field: AXUIElement, at start: Int) -> Bool {
    guard start >= 0, start <= Int.max - text.utf16.count, let current = try? self.field(),
      CFEqual(current, field), Self.caret(field) == start + text.utf16.count
    else { return false }
    var span = CFRange(location: start, length: text.utf16.count)
    guard let range = AXValueCreate(.cfRange, &span) else { return false }
    var result: CFTypeRef?
    if AXUIElementCopyParameterizedAttributeValue(
      field, kAXStringForRangeParameterizedAttribute as CFString, range, &result) == .success,
      let inserted = result as? String
    {
      return inserted == text
    }
    guard let content = Self.attr(field, kAXValueAttribute) as? String else { return false }
    return Self.matchesInsertion(text, at: start, in: content)
  }
  static func matchesInsertion(_ text: String, at start: Int, in content: String) -> Bool {
    let n = text.utf16.count
    guard start >= 0, !text.isEmpty, start <= content.utf16.count - n,
      let range = Range(NSRange(location: start, length: n), in: content)
    else { return false }
    return content[range] == text
  }
  func type(_ string: String, into field: AXUIElement) async throws {
    let singleLine = Command.allowedTyping(string)
    guard
      singleLine
        || (Command.allowedDocument(string)
          && Self.attr(field, kAXRoleAttribute) as? String == "AXTextArea")
    else { throw LabError("请在支持多行输入的正文区域写入长文本。") }
    var writable = DarwinBoolean(false)
    let attribute = kAXSelectedTextAttribute as CFString
    if Self.caret(field) != nil,
      AXUIElementIsAttributeSettable(field, attribute, &writable) == .success, writable.boolValue
    {
      try Task.checkCancellation()
      guard CFEqual(try self.field(), field), NSEvent.pressedMouseButtons == 0,
        CGEventSource.flagsState(.hidSystemState).intersection([
          .maskCommand, .maskAlternate, .maskControl, .maskShift,
        ]).isEmpty
      else { throw LabError("输入焦点或键盘状态已变化。") }
      // A collapsed selection inserts at the caret without the clipboard.
      let result = AXUIElementSetAttributeValue(field, attribute, string as CFString)
      if result == .success { return }
      guard result == .attributeUnsupported || result == .notImplemented else {
        throw LabError("编辑器未能回报输入结果，请查看内容，未重复写入。")
      }
    }
    guard singleLine else { throw LabError("这个编辑器不支持直接写入整段正文，未发送回车。") }
    for c in string {
      try Task.checkCancellation()
      guard CFEqual(try self.field(), field), NSEvent.pressedMouseButtons == 0,
        CGEventSource.flagsState(.hidSystemState).intersection([
          .maskCommand, .maskAlternate, .maskControl, .maskShift,
        ]).isEmpty
      else { throw LabError("焦点或键盘状态改变，已停止输入。") }
      let units = Array(String(c).utf16)
      guard let down = CGEvent(keyboardEventSource: nil, virtualKey: 0, keyDown: true),
        let up = CGEvent(keyboardEventSource: nil, virtualKey: 0, keyDown: false)
      else { throw LabError("无法构造键盘事件。") }
      for e in [down, up] {
        e.flags = []
        e.keyboardSetUnicodeString(stringLength: units.count, unicodeString: units)
        e.postToPid(ref.pid)
      }
      try await Task.sleep(for: .milliseconds(10))
    }
  }
}
