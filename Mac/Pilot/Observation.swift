import AppKit

// Only compare observations within the same task. The system can assign
// different handles to the same controls between reads.
extension PilotFrame {
  func uniqueEditor(completeScan: Bool) -> Int? {
    guard completeScan else { return nil }
    let editors = items.filter {
      ["AXTextField", "AXTextArea", "AXComboBox"].contains(
        $0.role.replacingOccurrences(of: " focused", with: ""))
    }
    return editors.count == 1 ? editors.first?.id : nil
  }
  func sameView(as other: PilotFrame) -> Bool {
    image == other.image
      && items.elementsEqual(other.items) {
        $0.role == $1.role && $0.label == $1.label
      }
  }
}

// A cheap local check between the executor and the next planner call.
// Do not ask the model to navigate a stale view while the UI is updating.
@MainActor enum Observation {
  // A single composite works with both single-image API adapters. The
  // executor always uses the original current frame, never this comparison.
  nonisolated static func comparison(_ before: Data, _ after: Data) -> Data? {
    func decode(_ bytes: Data) -> CGImage? {
      guard let source = CGImageSourceCreateWithData(bytes as CFData, nil) else { return nil }
      return CGImageSourceCreateImageAtIndex(source, 0, nil)
    }
    guard let a = decode(before), let b = decode(after), a.width == b.width, a.height == b.height
    else { return nil }
    let scale = min(1, 960.0 / Double(max(a.width, a.height)))
    let w = max(1, Int(Double(a.width) * scale))
    let h = max(1, Int(Double(a.height) * scale))
    guard
      let canvas = CGContext(
        data: nil, width: w * 2, height: h, bitsPerComponent: 8, bytesPerRow: 0,
        space: CGColorSpaceCreateDeviceRGB(), bitmapInfo: CGImageAlphaInfo.noneSkipLast.rawValue)
    else { return nil }
    canvas.draw(a, in: CGRect(x: 0, y: 0, width: w, height: h))
    canvas.draw(b, in: CGRect(x: w, y: 0, width: w, height: h))
    guard let image = canvas.makeImage() else { return nil }
    return NSBitmapImageRep(cgImage: image).representation(
      using: .jpeg, properties: [.compressionFactor: 0.85])
  }
  static func afterAction(_ old: PilotFrame, on surface: DesktopSurface, settle: Bool = false)
    async throws
    -> PilotFrame
  {
    if settle { try await Task.sleep(for: .milliseconds(240)) }
    let deadline = ContinuousClock.now.advanced(by: .milliseconds(350))
    for delay in [65, 90] {
      try await Task.sleep(for: .milliseconds(delay))
      let fresh = try await surface.read()
      try Task.checkCancellation()
      if !fresh.sameView(as: old) || ContinuousClock.now >= deadline {
        return fresh
      }
    }
    try await Task.sleep(for: .milliseconds(140))
    return try await surface.read()
  }
}
