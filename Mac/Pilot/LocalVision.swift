import AppKit
import Vision

// Recognize only the selected window. A visual label is data, never an
// instruction. Coordinates from Vision use a bottom-left, normalized origin.
enum LocalVision {
  struct Label: Sendable {
    let title: String
    let x: Int
    let y: Int
  }
  static func labels(_ png: Data, englishOnly: Bool = false) async throws -> [Label] {
    let task = Task.detached(priority: .userInitiated) { () throws -> [Label] in
      try Task.checkCancellation()
      let request = VNRecognizeTextRequest()
      request.recognitionLevel = .accurate
      request.recognitionLanguages =
        englishOnly ? ["en-US"] : ["zh-Hans", "en-US"]
      request.usesLanguageCorrection = false
      let handler = VNImageRequestHandler(data: png, options: [:])
      try handler.perform([request])
      try Task.checkCancellation()
      return (request.results ?? []).compactMap { item -> Label? in
        guard let text = item.topCandidates(1).first, text.confidence >= 0.5 else { return nil }
        let x = Int((item.boundingBox.midX * 1000).rounded())
        let y = Int(((1 - item.boundingBox.midY) * 1000).rounded())
        guard (1...999).contains(x), (1...999).contains(y) else { return nil }
        return Label(title: text.string, x: x, y: y)
      }
    }
    return try await withTaskCancellationHandler {
      try await task.value
    } onCancel: {
      task.cancel()
    }
  }
  static func locate(_ label: String, png: Data, bounds: CGRect) async throws -> CGPoint? {
    let key = Launch.key(label)
    guard !key.isEmpty else { return nil }
    let found = try await labels(png, englishOnly: label.utf8.allSatisfy { $0 < 128 }).filter {
      Launch.key($0.title) == key
    }
    guard found.count == 1, let match = found.first else { return nil }
    return CGPoint(
      x: bounds.minX + CGFloat(match.x) * bounds.width / 1000,
      y: bounds.minY + CGFloat(match.y) * bounds.height / 1000)
  }
}
