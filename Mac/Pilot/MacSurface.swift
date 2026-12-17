import AppKit

@MainActor final class MacSurface: DesktopSurface {
  private(set) var driver: WindowDriver
  var name: String { driver.ref.name }
  let withImage: Bool
  let cursor: VirtualCursor
  private struct Node {
    let obj: AXUIElement
    let rect: CGRect
    let name: String
  }
  private let followsNewWindows: Bool
  private var transition: (known: Set<CGWindowID>, time: ContinuousClock.Instant)?
  private func beginNavigation() {
    guard followsNewWindows else { return }
    transition = driver.ref.windowIDs().map { ($0, .now) }
  }
  private var completeScan = false
  private var lastEntry: (AXUIElement, String, Int?)?
  func verifyInsertion(_ text: String) async throws -> Bool {
    guard let (field, value, offset) = lastEntry, value == text, let offset else { return false }
    for delay in [35, 75, 140] {
      try await Task.sleep(for: .milliseconds(delay))
      if driver.hasInsertion(text, in: field, at: offset) { return true }
    }
    return false
  }
  func newTurn() {
    transition = nil
    lastEntry = nil
    clicks.removeAll()
  }
  private var nodes = [Int: Node]()
  private var visualTargets = [Int: LocalVision.Label]()
  private var cachedVisual: (Data, [LocalVision.Label])?
  private var menuRoot: AXUIElement?
  private var menus = [Int: AXUIElement]()
  private var clicks = [(CGPoint, Data)]()
  init(
    driver: WindowDriver, withImage: Bool, cursor: VirtualCursor, followsNewWindows: Bool = false
  ) {
    self.followsNewWindows = followsNewWindows
    self.driver = driver
    self.withImage = withImage
    self.cursor = cursor
  }
  typealias AX = WindowDriver
  static func title(_ obj: AXUIElement) -> String {
    let name = AX.name(obj)
    if !name.isEmpty { return name }
    if let hint = AX.attr(obj, kAXPlaceholderValueAttribute) as? String { return hint }
    if AX.attr(obj, kAXRoleAttribute) as? String == "AXStaticText" {
      return AX.attr(obj, kAXValueAttribute) as? String ?? ""
    }
    return ""
  }
  private func ready() throws {
    try Task.checkCancellation()
    guard driver.valid(), driver.ref.unchanged(), NSEvent.pressedMouseButtons == 0 else {
      throw LabError("目标窗口或焦点已变化，任务已停止。")
    }
    if let f = AX.element(driver.root, kAXFocusedUIElementAttribute), AX.secure(f) {
      throw LabError("请先离开受保护的输入框。")
    }
  }
  private func refreshGeometry() throws -> Bool {
    try Task.checkCancellation()
    let old = driver.ref
    guard !driver.app.isTerminated, driver.app.isActive,
      let current = WindowRef.list().first(where: { $0.pid == old.pid }),
      current != old
    else { return false }
    let changed = !current.sameWindow(as: old)
    if changed {
      guard let transition,
        old.acceptsNewWindow(
          current, existing: transition.known, elapsed: transition.time.duration(to: .now))
      else {
        throw LabError("目标窗口已切换，任务已停止。")
      }
    }
    let updated = try WindowDriver(current)
    guard updated.valid(), changed || CFEqual(updated.window, driver.window) else {
      throw LabError("无法核对新窗口，任务已停止。")
    }
    if changed { newTurn() }
    visualTargets.removeAll()
    cachedVisual = nil
    driver = updated
    menuRoot = nil
    nodes.removeAll()
    menus.removeAll()
    return true
  }
  func read() async throws -> PilotFrame {
    // A click can replace the window while the AX scan or capture is in
    // flight. Retry only observation, never dispatch the action again.
    for delay in [50, 110, 210] {
      do { return try await readOnce() } catch {
        try Task.checkCancellation()
        guard let transition, transition.time.duration(to: .now) < .seconds(2),
          driver.app.isActive, !driver.valid(), NSEvent.pressedMouseButtons == 0
        else { throw error }
        try await Task.sleep(for: .milliseconds(delay))
      }
    }
    return try await readOnce()
  }
  private func readOnce() async throws -> PilotFrame {
    _ = try refreshGeometry()
    try ready()
    async let pixels: Data? = withImage ? driver.capture() : nil
    nodes.removeAll()
    var list = [
      PilotFrame.Item(
        id: 1, role: "text", label: WindowLayout.describe(driver.ref.box, in: driver.visibleDisplay)
      )
    ]
    menus.removeAll()
    if let menu = menuRoot ?? AX.element(driver.root, kAXMenuBarAttribute) {
      let children = AX.attr(menu, kAXChildrenAttribute) as? [AXUIElement] ?? []
      for child in children.prefix(45) {
        let name = AX.name(child)
        guard !name.isEmpty, name.count <= 65,
          AX.attr(child, kAXEnabledAttribute) as? Bool != false,
          !["Apple", ""].contains(name)
        else { continue }
        let sub = (AX.attr(child, kAXChildrenAttribute) as? [AXUIElement])?.first
        let group = sub.map { AX.attr($0, kAXRoleAttribute) as? String == "AXMenu" } ?? false
        let id = list.count + 1
        menus[id] = child
        list.append(.init(id: id, role: group ? "menuGroup" : "menuItem", label: name))
      }
    }
    completeScan = true
    var queue = [driver.window]
    var i = 0
    // Visual planning can fall back to pixels for deep trees. Never infer a
    // unique input field from a traversal that ran out of time.
    let deadline = ContinuousClock.now.advanced(by: .milliseconds(withImage ? 270 : 400))
    let roles: Set<String> = [
      "AXButton", "AXRadioButton", "AXLink", "AXPopUpButton", "AXMenuButton", "AXCheckBox", "AXTab",
      "AXTextField", "AXTextArea", "AXStaticText", "AXComboBox", "AXRow", "AXCell", "AXMenuItem",
    ]
    while i < queue.count && i < 950 && list.count < 110 && ContinuousClock.now < deadline {
      let obj = queue[i]
      i += 1
      if i % 16 == 0 {
        await Task.yield()
        try Task.checkCancellation()
      }
      guard !AX.secure(obj) else {
        completeScan = false
        continue
      }
      if let children = AX.attr(obj, kAXChildrenAttribute) as? [AXUIElement] {
        if queue.count + children.count > 1000 { completeScan = false }
        queue.append(contentsOf: children.prefix(1000 - queue.count))
      }
      guard let role = AX.attr(obj, kAXRoleAttribute) as? String, roles.contains(role),
        AX.attr(obj, kAXEnabledAttribute) as? Bool != false,
        let rect = try? PilotAX.frame(obj, limit: 32768),
        driver.ref.box.contains(CGPoint(x: rect.midX, y: rect.midY))
      else { continue }
      let label = Self.title(obj)
      let editable = ["AXTextArea", "AXTextField", "AXComboBox"].contains(role)
      guard !label.isEmpty || editable, label.count <= 100 else {
        if editable { completeScan = false }
        continue
      }
      let id = list.count + 1
      let isText = role == "AXStaticText"
      if !isText { nodes[id] = Node(obj: obj, rect: rect, name: label) }
      let focused =
        editable
        && AX.element(driver.root, kAXFocusedUIElementAttribute).map { CFEqual($0, obj) } == true
      list.append(
        .init(
          id: id, role: isText ? "text" : role + (focused ? " focused" : ""),
          label: label.isEmpty ? "输入框" : label,
          center: isText
            ? nil
            : [
              Int((rect.midX - driver.ref.box.minX) * 1000 / driver.ref.box.width),
              Int((rect.midY - driver.ref.box.minY) * 1000 / driver.ref.box.height),
            ]))
    }
    completeScan = completeScan && i == queue.count
    try ready()
    let png = try await pixels
    visualTargets.removeAll()
    // Custom-drawn surfaces often expose a menu bar and no actual controls.
    // Offer observed labels as local click anchors, never as instructions.
    if let png, menuRoot == nil, nodes.count < 10 || !completeScan {
      let labels: [LocalVision.Label]
      if let (cached, results) = cachedVisual, cached == png {
        labels = results
      } else {
        labels = (try? await LocalVision.labels(png)) ?? []
        try Task.checkCancellation()
        cachedVisual = (png, labels)
      }
      let native = Set(nodes.values.map { Launch.key($0.name) })
      for label in labels where list.count < 140 && label.title.count <= 42 {
        let key = Launch.key(label.title)
        guard !key.isEmpty, !native.contains(key) else { continue }
        let id = list.count + 1
        visualTargets[id] = label
        list.append(.init(id: id, role: "visual", label: label.title, center: [label.x, label.y]))
      }
    }
    var compressed: Data?
    if let png, let bitmap = NSBitmapImageRep(data: png),
      let jpg = bitmap.representation(using: .jpeg, properties: [.compressionFactor: 0.76]),
      jpg.count < png.count
    {
      compressed = jpg
    }
    try ready()
    guard list.count > 1 || png != nil else { throw LabError("窗口未提供可读控件，请开启「视觉操作」后再试。") }
    return PilotFrame(items: list, image: png, upload: compressed)
  }

  private func inputTarget(in frame: PilotFrame) async throws -> AXUIElement {
    // Focus often arrives a few run-loop iterations after a click.
    for delay in [0, 45, 90] {
      if delay > 0 { try await Task.sleep(for: .milliseconds(delay)) }
      try ready()
      if let target = try driver.focusedEditor() { return target }
    }
    guard let id = frame.uniqueEditor(completeScan: completeScan), let node = nodes[id],
      AX.isEditor(node.obj), Self.title(node.obj) == node.name,
      (AX.attr(node.obj, kAXValueAttribute) as? String) == "",
      try PilotAX.frame(node.obj, limit: 32768) == node.rect,
      let hit = try? driver.hit(CGPoint(x: node.rect.midX, y: node.rect.midY)),
      CFEqual(hit, node.obj) || Self.belongs(hit, to: node.obj)
    else {
      throw Reobserve(reason: "尚未输入。先按用户意图点击目标输入框，再输入。多个输入框无法区分时只询问位置。")
    }
    // Request focus without dispatching a generic click or altering existing text.
    _ = AXUIElementSetAttributeValue(node.obj, kAXFocusedAttribute as CFString, kCFBooleanTrue)
    for _ in 0..<5 {
      try await Task.sleep(for: .milliseconds(45))
      try ready()
      if let current = try driver.focusedEditor() {
        guard CFEqual(node.obj, current) || Self.belongs(current, to: node.obj) else {
          throw Reobserve(reason: "输入焦点已改变，尚未输入。")
        }
        return current
      }
    }
    throw Reobserve(reason: "没有取得输入焦点，请先点击目标输入框。")
  }

  func perform(_ step: DesktopStep, in frame: PilotFrame) async throws {
    if try refreshGeometry() { throw Reobserve(reason: "窗口位置或大小变化") }
    try ready()
    _ = try step.describe(frame)
    transition = nil
    switch step {
    case .layout(let layout):
      let next = try await driver.arrange(layout)
      driver = try WindowDriver(next)
      menuRoot = nil
    case .key(let name):
      try ready()
      if name == "escape" && menuRoot != nil {
        menuRoot = nil
        return
      }
      if name == "return" || name == "space" { beginNavigation() }
      try driver.navigationKey(name)
    case .click(let id):
      if let anchor = visualTargets[id] {
        guard try frame.item(id).label == anchor.title else { throw Reobserve(reason: "文字位置已变化") }
        try await perform(.point(anchor.x, anchor.y), in: frame)
        return
      }
      if let menu = menus[id] {
        let item = try frame.item(id)
        if item.role == "menuGroup" {
          guard let sub = (AX.attr(menu, kAXChildrenAttribute) as? [AXUIElement])?.first else {
            throw Reobserve(reason: "菜单变化")
          }
          menuRoot = sub
          return
        }
        try ready()
        beginNavigation()
        guard AX.name(menu) == item.label, AX.attr(menu, kAXEnabledAttribute) as? Bool == true,
          AXUIElementPerformAction(menu, kAXPressAction as CFString) == .success
        else { throw LabError("菜单未接受操作。") }
        menuRoot = nil
        return
      }
      menuRoot = nil
      guard let node = nodes[id] else { throw LabError("控件不可点击。") }
      let p = CGPoint(x: node.rect.midX, y: node.rect.midY)
      let hit = try driver.hit(p)
      guard CFEqual(hit, node.obj) || Self.belongs(hit, to: node.obj) else {
        throw Reobserve(reason: "控件被遮挡")
      }
      try ready()
      guard Self.title(node.obj) == node.name,
        try PilotAX.frame(node.obj, limit: 32768) == node.rect,
        CFEqual(try driver.hit(p), hit)
      else { throw Reobserve(reason: "点击目标发生变化") }
      try await click(p, hit: hit)
    case .point(let x, let y):
      guard let image = frame.image else { throw LabError("没有图像。") }
      let p = try WindowRef.point("[\(x),\(y)]", in: driver.ref.box)
      let obj = try driver.hit(p)
      let region = try Self.region(image, x, y)
      guard !clicks.contains(where: { hypot($0.0.x - p.x, $0.0.y - p.y) < 6 && $0.1 == region })
      else { throw LabError("已阻止在同一位置重复点击。") }
      try await cursor.move(AX.screen(p))
      guard try Self.region(await driver.capture(), x, y) == region else {
        throw Reobserve(reason: "画面有变化")
      }
      try await click(p, hit: obj)
      clicks.append((p, region))
    case .type(let text):
      let field = try await inputTarget(in: frame)
      if let (prior, value, _) = lastEntry, CFEqual(prior, field), text == value {
        throw LabError("这段文字已输入，已阻止重复输入。")
      }
      try ready()
      guard CFEqual(field, try driver.field()) else { throw LabError("输入焦点已变化。") }
      lastEntry = (field, text, AX.caret(field))
      try await driver.type(text, into: field)
    case .scroll(let delta):
      let p = CGPoint(x: driver.ref.box.midX, y: driver.ref.box.midY)
      try driver.mouse(p, delta: delta)
    case .scrollAt(let x, let y, let percent):
      let p = try WindowRef.point("[\(x),\(y)]", in: driver.ref.box)
      let amount = Int((driver.ref.box.height * CGFloat(percent) / 100).rounded())
      try driver.mouse(p, delta: amount)
    default: throw LabError("不是可执行的步骤。")
    }
  }
  private func click(_ point: CGPoint, hit: AXUIElement) async throws {
    try await cursor.move(AX.screen(point))
    defer { cursor.stop() }
    if try refreshGeometry() { throw Reobserve(reason: "指针移动期间窗口布局变化") }
    try ready()
    guard let current = try? driver.hit(point), CFEqual(current, hit) else {
      throw Reobserve(reason: "指针移动期间点击位置发生变化")
    }
    beginNavigation()
    try driver.mouse(point)
  }
  static func belongs(_ obj: AXUIElement, to parent: AXUIElement) -> Bool {
    var node = obj
    for _ in 0..<5 {
      guard let next = AX.element(node, kAXParentAttribute) else { return false }
      if CFEqual(next, parent) { return true }
      node = next
    }
    return false
  }
  // Check the visible target again. Unrelated animation elsewhere in the
  // window should not invalidate the entire frame.
  static func region(_ data: Data, _ x: Int, _ y: Int) throws -> Data {
    guard let source = CGImageSourceCreateWithData(data as CFData, nil),
      let image = CGImageSourceCreateImageAtIndex(source, 0, nil)
    else { throw LabError("无法复核画面。") }
    let bounds = CGRect(x: 0, y: 0, width: image.width, height: image.height)
    let box = CGRect(
      x: image.width * x / 1000 - 64, y: image.height * y / 1000 - 32, width: 128, height: 64
    ).intersection(bounds)
    guard let patch = image.cropping(to: box),
      let value = NSBitmapImageRep(cgImage: patch).representation(using: .png, properties: [:])
    else { throw LabError("目标区域不可用。") }
    return value
  }
}
