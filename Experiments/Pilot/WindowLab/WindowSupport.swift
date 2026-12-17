import AppKit
import ApplicationServices

@MainActor enum PilotAX {
  static func prompt() {
    _ = AXIsProcessTrustedWithOptions(["AXTrustedCheckOptionPrompt": true] as CFDictionary)
  }
  static func attr(_ e: AXUIElement, _ name: String) -> CFTypeRef? {
    var v: CFTypeRef?
    guard AXUIElementCopyAttributeValue(e, name as CFString, &v) == .success else { return nil }
    return v
  }
  static func frame(_ e: AXUIElement, limit: CGFloat = 1000) throws -> CGRect {
    var p = CGPoint.zero
    var s = CGSize.zero
    guard let a = attr(e, kAXPositionAttribute), let b = attr(e, kAXSizeAttribute),
      CFGetTypeID(a) == AXValueGetTypeID(), CFGetTypeID(b) == AXValueGetTypeID(),
      AXValueGetValue(a as! AXValue, .cgPoint, &p), AXValueGetValue(b as! AXValue, .cgSize, &s),
      p.x.isFinite, p.y.isFinite, s.width > 8, s.height > 8, s.width < limit, s.height < limit
    else { throw LabError("控件尺寸不可用。") }
    return CGRect(origin: p, size: s)
  }
}

@MainActor final class DigitButton: NSButton {
  override func acceptsFirstMouse(for event: NSEvent?) -> Bool { true }
  override func mouseDown(with event: NSEvent) {
    guard event.window === window, isEnabled,
      bounds.contains(convert(event.locationInWindow, from: nil))
    else { return }
    highlight(true)
  }
  override func mouseUp(with event: NSEvent) {
    let armed = isHighlighted
    highlight(false)
    if armed, event.window === window, isEnabled,
      bounds.contains(convert(event.locationInWindow, from: nil)), let action
    {
      sendAction(action, to: target)
    }
  }
}

