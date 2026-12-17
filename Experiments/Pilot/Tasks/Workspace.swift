import SwiftUI

@MainActor final class Workspace: ObservableObject {
  @Published var instruction = "打开备忘录，写一份明天的工作计划" {
    didSet {
      guard oldValue != instruction else { return }
      invalidate()
      if instruction.contains("文本编辑") {
        target = .file
      } else if instruction.contains("备忘录") {
        target = .notes
      }
    }
  }
  @Published var cloud = false { didSet { invalidate() } }
  @Published var address = "" {
    didSet {
      if address != oldValue {
        key = ""
        invalidate()
      }
    }
  }
  @Published var key = "" { didSet { invalidate() } }
  @Published var model = "" { didSet { invalidate() } }
  @Published var wire = Wire.chat { didSet { invalidate() } }
  @Published var stream = true { didSet { invalidate() } }
  @Published var target = Destination.notes { didSet { approval = nil } }
  @Published var title = "" { didSet { approval = nil } }
  @Published var body = "" { didSet { approval = nil } }
  @Published private(set) var ready = false
  @Published private(set) var generating = false
  @Published private(set) var writing = false
  @Published private(set) var receipt: Receipt?
  @Published private(set) var info = "先生成草稿，核对后再新建。"
  @Published private(set) var failed = false
  @Published var approval: Approval?
  struct Approval: Identifiable {
    let id = UUID()
    let target: Destination
    let draft: Draft
    let time: ContinuousClock.Instant
  }
  var busy: Bool { generating || writing }
  private var job: Task<Void, Never>?
  private var version = UUID()
  private let write: @MainActor (Draft, Destination) async throws -> Receipt
  init(
    write: @escaping @MainActor (Draft, Destination) async throws -> Receipt = {
      try await Writer.create($0, destination: $1)
    }
  ) {
    self.write = write
    if let url = Bundle.main.url(forResource: "Defaults", withExtension: "plist"),
      let settings = NSDictionary(contentsOf: url)
    {
      address = settings["address"] as? String ?? ""
      model = settings["model"] as? String ?? ""
    }
  }
  func invalidate() {
    guard !writing else { return }
    version = UUID()
    job?.cancel()
    job = nil
    approval = nil
    generating = false
    ready = false
    failed = false
    receipt = nil
    info = "先生成草稿，核对后再新建。"
  }
  func cancel() {
    guard generating else { return }
    invalidate()
    info = "已停止生成，未写入。"
  }
  func problem(_ error: Error) {
    failed = true
    if let e = error as? LabError {
      info = e.message
    } else if let e = error as? URLError {
      info = "连接失败（\(e.errorCode)），请检查网络与中转站。"
    } else {
      info = "没有完成操作，请检查目标位置。"
    }
  }
  func generate() {
    guard !busy else { return }
    invalidate()
    let token = version
    let cloud = self.cloud
    generating = true
    info = cloud ? "正在请求模型，只发送写作指令…" : "正在整理草稿…"
    job = Task {
      defer {
        if token == version {
          generating = false
          job = nil
        }
      }
      do {
        try Task.checkCancellation()
        let request = try WritingRequest(instruction)
        let start = ContinuousClock.now
        let draft: Draft
        if cloud {
          let service = try Service(
            address: address, model: model, key: key, wire: wire, stream: stream)
          let answer = try await ModelAPI.ask(service, prompt: request.prompt)
          try Task.checkCancellation()
          draft = try Draft.decode(answer)
        } else {
          draft = try request.local()
        }
        guard token == version else { return }
        let dt = start.duration(to: .now).components
        title = draft.title
        body = draft.body
        ready = true
        info =
          cloud
          ? String(format: "模型用时 %.2f 秒，草稿可编辑。", Double(dt.seconds) + Double(dt.attoseconds) / 1e18)
          : "本地已生成，可直接修改标题和正文。"
      } catch { if token == version { problem(error) } }
    }
  }
  func review(now: ContinuousClock.Instant = .now) {
    guard ready, !busy, receipt == nil, approval == nil else { return }
    do {
      let draft = try Draft(title, body)
      approval = Approval(target: target, draft: draft, time: now)
    } catch { problem(error) }
  }
  func confirm(_ id: UUID) {
    guard !busy, ready, let a = approval, a.id == id, receipt == nil else { return }
    approval = nil
    guard a.time.duration(to: .now) < (.seconds(60)), target == a.target,
      (try? Draft(title, body)) == a.draft
    else {
      problem(LabError("确认已失效，请重新核对草稿。"))
      return
    }
    writing = true
    failed = false
    ready = false
    info = "正在新建并回读核对，请勿重复操作。"
    job = Task {
      defer {
        writing = false
        job = nil
      }
      do {
        let result = try await write(a.draft, a.target)
        receipt = result
        info = result.message
      } catch {
        if case WriteFailure.beforeCreation(let message) = error {
          ready = true
          problem(LabError(message))
        } else {
          problem(error)
        }
      }
    }
  }
}
