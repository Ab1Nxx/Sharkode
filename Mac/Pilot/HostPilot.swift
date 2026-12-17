#if PILOT_HOST
  import SwiftUI
  import AVFoundation
  import Speech

  enum PilotStore {
    static let model = "host.pilot.model.v1"
    static let cloudKey = "host.pilot.cloudSpeech"
    @MainActor static func selectCloud(
      _ enabled: Bool, for live: LiveControl, defaults: UserDefaults = .standard
    ) {
      live.setCloudListening(enabled)
      defaults.set(live.cloudListening, forKey: cloudKey)
    }
    @MainActor static func restore(
      _ live: LiveControl, modelKey: String = model, defaults: UserDefaults = .standard,
      legacySpeechKey: String = "host.pilot.speech.v1"
    ) throws {
      if defaults.object(forKey: cloudKey) == nil {
        let previous = SecureStore.read(String.self, legacySpeechKey)
        defaults.set(previous?.isEmpty == false, forKey: cloudKey)
        if previous != nil { try? SecureStore.remove(legacySpeechKey) }
      }
      live.setCloudListening(defaults.bool(forKey: cloudKey))
      if let profile = SecureStore.read(PilotProfile.self, modelKey) {
        try live.configure(profile)
      }
    }
  }

  private enum PilotPermission: String, Identifiable {
    case accessibility = "辅助功能"
    case screen = "屏幕录制"
    case microphone = "麦克风"
    case speech = "语音识别"
    var id: String { rawValue }
    var granted: Bool {
      switch self {
      case .accessibility: return AXIsProcessTrusted()
      case .screen: return CGPreflightScreenCaptureAccess()
      case .microphone: return AVCaptureDevice.authorizationStatus(for: .audio) == .authorized
      case .speech: return SFSpeechRecognizer.authorizationStatus() == .authorized
      }
    }
    var pane: String {
      switch self {
      case .accessibility: return "Accessibility"
      case .screen: return "ScreenCapture"
      case .microphone: return "Microphone"
      case .speech: return "SpeechRecognition"
      }
    }
    @MainActor func request() async {
      guard !granted else { return }
      switch self {
      case .accessibility: PilotAX.prompt()
      case .screen: _ = CGRequestScreenCaptureAccess()
      case .microphone: _ = await AVCaptureDevice.requestAccess(for: .audio)
      case .speech:
        _ = await withCheckedContinuation { c in
          SFSpeechRecognizer.requestAuthorization { c.resume(returning: $0) }
        }
      }
    }
    func settings() {
      if let url = URL(
        string: "x-apple.systempreferences:com.apple.preference.security?Privacy_" + pane)
      {
        NSWorkspace.shared.open(url)
      }
    }
  }

  struct HostPilot: View {
    let account: CloudAccount?
    @StateObject private var live = LiveControl()
    @Environment(\.dismiss) private var dismiss
    @State private var loaded = false
    @State private var missing = [PilotPermission]()
    @State private var settings = false
    @State private var liveSettings = false
    @State private var speech = false
    @State private var error = ""
    @State private var prompted = Set<PilotPermission>()
    private var requirements: [PilotPermission] {
      live.usingLive || live.cloudListening
        ? [.accessibility, .screen, .microphone] : [.accessibility, .screen, .microphone, .speech]
    }
    private var ready: Bool {
      loaded && missing.isEmpty
        && (live.usingLive || (live.continuous && (live.cloudListening || live.mic.available)))
    }
    var body: some View {
      VStack(spacing: 0) {
        HStack {
          Label("Sharkode Pilot", systemImage: "sparkles").font(.title2.bold())
          Spacer()
          Menu {
            Button("视觉模型") { settings = true }
            Button("Gemini Live（可选）") { liveSettings = true }
          } label: {
            Label("模型配置", systemImage: "slider.horizontal.3")
          }.fixedSize()
            .disabled(live.active || live.listening || live.requesting || live.demo)
          Button("完成") {
            live.stop()
            dismiss()
          }
        }.padding(.horizontal, 22).padding(.top, 18)
        if ready {
          LivePanel(live: live, speechSettings: $speech)
        } else if loaded {
          VStack(alignment: .leading, spacing: 15) {
            Text("启用语音控制").font(.headline)
            Text("Pilot 将自动跟随前台窗口。准备好以下项目后即可使用。").foregroundStyle(.secondary)
            ForEach(requirements) { item in
              HStack {
                let needs = missing.contains(item)
                Image(systemName: needs ? "circle" : "checkmark.circle.fill").foregroundStyle(
                  needs ? Color.secondary : Color.green)
                Text(item.rawValue)
                Spacer()
                if needs { Button("去授权") { item.settings() } }
              }
            }
            if !missing.isEmpty {
              let app = Bundle.main.bundleURL
              HStack {
                Text(
                  "请允许「\(app.deletingPathExtension().lastPathComponent)」。若列表里只有同名旧版，可用「＋」添加当前应用，再按提示重新打开。"
                )
                .font(.callout).foregroundStyle(.secondary).fixedSize(
                  horizontal: false, vertical: true)
                Button("定位当前应用") {
                  NSWorkspace.shared.activateFileViewerSelecting([app])
                }.help(app.path)
              }
            }
            Divider()
            if live.usingLive {
              Label("Gemini Live 已启用", systemImage: "waveform")
            } else {
              HStack {
                Label(live.cloudListening ? "阿里云千问" : "本机中文听写", systemImage: "waveform")
                Spacer()
                Button(live.cloudListening ? "切换语音来源" : "启用阿里云") { speech = true }
              }
              if !live.cloudListening && !live.mic.available {
                Text("本机中文听写不可用，可切换到阿里云。").foregroundStyle(.orange)
              }
              HStack {
                Label(live.continuous ? "模型已配置" : "配置支持图片的模型", systemImage: "brain")
                Spacer()
                if !live.continuous {
                  Button("去配置") { settings = true }.buttonStyle(.borderedProminent)
                }
              }
            }
            if !error.isEmpty { Text(error).foregroundStyle(.orange) }
            Spacer(minLength: 0)
          }.padding(24)
        } else {
          ProgressView().frame(maxHeight: .infinity)
        }
      }.frame(width: 580, height: 594)
        .interactiveDismissDisabled(live.active || live.listening || live.requesting)
        .sheet(isPresented: $liveSettings, onDismiss: refresh) {
          GeminiEditor(live: live)
        }
        .sheet(isPresented: $settings) {
          PilotModelEditor(lab: live.writer) { profile in
            if let profile { try live.configure(profile) } else { live.forgetProfile() }
            refresh()
          }
        }
        .sheet(isPresented: $speech, onDismiss: refresh) { SpeechSettings(live: live) }
        .task {
          do { try PilotStore.restore(live) } catch { self.error = "请重新检查模型配置。" }
          live.liveProfile = SecureStore.read(GeminiProfile.self, GeminiProfile.storage)
          refresh()
          loaded = true
          if Bundle.main.bundleIdentifier == "org.example.community.host.pilotdev",
            CommandLine.arguments.contains("--pilot")
          {
            let state =
              "Pilot ready=\(ready) cloudSpeech=\(live.cloudListening) visual=\(live.continuous) live=\(live.usingLive) missing=\(missing.count)\n"
            FileHandle.standardOutput.write(Data(state.utf8))
            if CommandLine.arguments.contains("--pilot-test-speech"), !PilotModelProbe.ranSpeech {
              PilotModelProbe.ranSpeech = true
              do {
                guard let token = SpeechGateway.deviceToken(account) else {
                  throw LabError("no enrollment")
                }
                let summary = try await PilotModelProbe.speech(token)
                FileHandle.standardOutput.write(Data(("Pilot synthetic " + summary + "\n").utf8))
              } catch {
                let reason = (error as? LabError)?.message ?? "unavailable"
                FileHandle.standardOutput.write(Data(("Pilot synthetic " + reason + "\n").utf8))
              }
            }
            if ready, CommandLine.arguments.contains("--pilot-test-navigation"),
              !PilotModelProbe.ranNavigation
            {
              PilotModelProbe.ranNavigation = true
              let w = live.writer
              if let service = try? Service(
                address: w.address, model: w.model, key: w.key, wire: w.wire, stream: w.stream)
              {
                await PilotModelProbe.navigation(service)
              }
            }
            // Only explicit local development launches may run this once.
            if ready, CommandLine.arguments.contains("--pilot-test-turn"), !PilotModelProbe.ranTurn
            {
              PilotModelProbe.ranTurn = true
              do {
                let w = live.writer
                let service = try Service(
                  address: w.address, model: w.model, key: w.key, wire: w.wire, stream: w.stream)
                let summary = try await PilotModelProbe.checkTurn(service)
                FileHandle.standardOutput.write(Data(("Pilot synthetic " + summary + "\n").utf8))
              } catch {
                FileHandle.standardOutput.write(Data("Pilot synthetic unavailable\n".utf8))
              }
            }
          }
          while !Task.isCancelled {
            if !speech && !settings && !liveSettings {
              refresh()
              if let next = missing.first(where: { !prompted.contains($0) }), NSApp.isActive {
                prompted.insert(next)
                await next.request()
                refresh()
              }
            }
            try? await Task.sleep(for: .milliseconds(900))
          }
        }
        .onChange(of: account?.token, initial: true) { _, _ in
          live.syncSpeechBinding(account)
        }
        .onDisappear { live.teardown() }
    }
    private func refresh() {
      let denied = requirements.filter { !$0.granted }
      if missing != denied {
        if !denied.isEmpty { live.stop() }
        missing = denied
      }
    }
  }

  @MainActor enum PilotModelProbe {
    // Development-only end-to-end probe, never uses the microphone or runs
    // recognized text. Generate a fixed sentence locally without playback.
    static var ranSpeech = false
    static func speech(_ token: String) async throws -> String {
      let file = FileManager.default.temporaryDirectory.appendingPathComponent(
        UUID().uuidString + ".caf")
      defer { try? FileManager.default.removeItem(at: file) }
      let say = Process()
      say.executableURL = URL(fileURLWithPath: "/usr/bin/say")
      say.arguments = [
        "-v", "Tingting", "-o", file.path, "--data-format=LEI16@16000", "今天是星期三，我们正在测试实时语音识别。",
      ]
      try say.run()
      while say.isRunning { try await Task.sleep(for: .milliseconds(30)) }
      let sample = try AVAudioFile(forReading: file)
      let stream = CloudSpeech()
      defer { stream.stop() }
      var first: Duration?
      var final: Duration?
      var seen = ""
      var failed = false
      let started = ContinuousClock.now
      let sink = try stream.start(
        format: sample.processingFormat, deviceToken: token,
        words: { value, end in
          if !end && first == nil { first = started.duration(to: .now) }
          if end {
            seen += value
            final = started.duration(to: .now)
          }
        }, failed: { _ in failed = true })
      let duration = Double(sample.length) / sample.processingFormat.sampleRate
      while sample.framePosition < sample.length && !failed {
        guard let buffer = AVAudioPCMBuffer(pcmFormat: sample.processingFormat, frameCapacity: 320)
        else { throw LabError("buffer") }
        try sample.read(into: buffer)
        sink.push(buffer)
        try await Task.sleep(
          until: started.advanced(
            by: .seconds(Double(sample.framePosition) / sample.processingFormat.sampleRate)),
          clock: .continuous)
      }
      for _ in 0..<36 {
        let zero = AVAudioPCMBuffer(pcmFormat: sample.processingFormat, frameCapacity: 320)!
        zero.frameLength = 320
        zero.floatChannelData![0].update(repeating: 0, count: 320)
        sink.push(zero)
        try await Task.sleep(for: .milliseconds(20))
      }
      for _ in 0..<80 where !failed && !seen.contains("语音识别") {
        try await Task.sleep(for: .milliseconds(100))
      }
      guard !failed, let first, let final, seen.contains("星期三"), seen.contains("语音识别") else {
        throw LabError("recognition incomplete")
      }
      return "speech PASS bound=true first=\(first) clip=\(duration) final=\(final)"
    }
    static var ranNavigation = false
    // No input from the real desktop. Require three correct transitions on
    // freshly randomized controls, and record only aggregate timings.
    private final class NewDocument: DesktopSurface {
      let name = "Studio " + String(Int.random(in: 100...999))
      var index = 0
      var nextID = 0
      private var scene: PilotFrame?
      private(set) var usedVision = false
      let began = ContinuousClock.now
      var first: Duration?
      func read() async throws -> PilotFrame {
        if let scene { return scene }
        let labels = [
          ["新建", "最近使用", "设置", "打开文件"],
          ["工作表", "文字稿", "幻灯片", "流程图"],
          ["从空白开始", "导入现有文档", "查看全部模板", "示例模板"],
          ["单元格 A1", "工作簿 1", "公式栏", "Sheet1"],
        ][index]
        // The middle panel is custom drawn. No semantic names are supplied
        // for that panel until they have actually been located by local OCR.
        let order = labels.shuffled()
        let image = NSImage(size: NSSize(width: 520, height: 360))
        image.lockFocus()
        NSColor.white.setFill()
        NSRect(x: 0, y: 0, width: 520, height: 360).fill()
        for (i, title) in order.enumerated() {
          let y = CGFloat(275 - i * 80)
          NSColor(white: 0.93, alpha: 1).setFill()
          NSBezierPath(
            roundedRect: NSRect(x: 40, y: y, width: 440, height: 60), xRadius: 10, yRadius: 10
          ).fill()
          (title as NSString).draw(
            at: NSPoint(x: 82, y: y + 13),
            withAttributes: [
              .font: NSFont.systemFont(ofSize: 25, weight: .medium),
              .foregroundColor: NSColor.black,
            ])
        }
        image.unlockFocus()
        guard let tiff = image.tiffRepresentation,
          let png = NSBitmapImageRep(data: tiff)?.representation(using: .png, properties: [:])
        else { throw LabError("无法生成测试界面。") }
        let ids = Array(10...98).shuffled()
        var items = [PilotFrame.Item]()
        if index == 1 {
          let detected = try await LocalVision.labels(png)
          for (id, label) in zip(ids, detected) {
            items.append(
              .init(id: id, role: "visual", label: label.title, center: [label.x, label.y]))
          }
          usedVision = true
        } else {
          for (id, label) in zip(ids, order) {
            items.append(.init(id: id, role: index == 3 ? "text" : "AXButton", label: label))
          }
        }
        guard let target = items.first(where: { $0.label == labels[0] }) else {
          throw LabError("未定位模拟控件。")
        }
        nextID = target.id
        let frame = PilotFrame(items: items, image: png)
        scene = frame
        return frame
      }
      func perform(_ step: DesktopStep, in frame: PilotFrame) async throws {
        guard index < 3, step == .click(nextID) else { throw LabError("wrong control") }
        if first == nil { first = began.duration(to: .now) }
        scene = nil
        index += 1
      }
    }
    static func navigation(_ api: Service) async {
      func report(_ s: String) {
        FileHandle.standardOutput.write(Data(("Pilot navigation " + s + "\n").utf8))
      }
      let slug = api.model.lowercased().filter { $0.isLetter || $0.isNumber || "-._".contains($0) }
      report("model=\(String(slug.prefix(48))) protocol=\(api.wire.rawValue) stream=\(api.stream)")
      let start = ContinuousClock.now
      do {
        try await check(api) { _ in }
        report("image=PASS elapsed=\(start.duration(to:.now))")
      } catch { report("image=failed elapsed=\(start.duration(to:.now))") }
      let desk = NewDocument()
      var verified = false
      do {
        let result = try await DesktopLoop.run(
          goal: "我想弄个一行一列能算数记账的那种，帮我从头建个空的就行，别用模板。", surface: desk, service: api, afterLaunch: true,
          progress: { _ in }
        )
        verified = desk.index == 3 && result.contains("已在")
      } catch {}
      report(
        "end verified=\(verified) steps=\(desk.index) ocr=\(desk.usedVision) first=\(String(describing:desk.first)) total=\(desk.began.duration(to:.now))"
      )
    }
    static var ranTurn = false
    // In-memory control tree only. No desktop, device input, user content
    // or real action may be accessed by this development regression.
    private final class SyntheticPane: DesktopSurface {
      let name = "Canvas"
      let left = Int.random(in: 10...99)
      let right = Int.random(in: 100...199)
      var changed = false
      func read() async throws -> PilotFrame {
        PilotFrame(
          items: [
            .init(id: 1, role: "text", label: "左栏第 2 项"),
            .init(id: left, role: "AXButton", label: "左栏下一项"),
            .init(id: 2, role: "text", label: changed ? "右栏第 3 项" : "右栏第 2 项"),
            .init(id: right, role: "AXButton", label: "右栏下一项"),
          ].shuffled(), image: nil)
      }
      func perform(_ step: DesktopStep, in frame: PilotFrame) async throws {
        guard !changed, step == .click(right) else { throw LabError("选择错误或重复执行") }
        changed = true
      }
    }
    static func checkTurn(_ service: Service) async throws -> String {
      let surface = SyntheticPane()
      let start = ContinuousClock.now
      var calls = 0
      let result = try await DesktopLoop.run(
        goal: "把左边那栏往后移一项。不对，是右边。左边别动，看到右栏第 3 项就停。", surface: surface, service: service,
        progress: { phase in
          if phase == "正在思考" { calls += 1 }
        })
      guard surface.changed, result.contains("右栏第 3 项") else { throw LabError("未验证结果") }
      return "self-correction PASS phases=\(calls) total=\(start.duration(to:.now))"
    }

    // Check only the Freefall-compatible Realtime handshake on the exact
    // configured origin. Never send a screen, microphone frame or task.
    static func realtime(_ service: Service) async throws {
      let request = try service.diagnosticRequest(realtime: true)
      let config = URLSessionConfiguration.ephemeral
      config.httpCookieStorage = nil
      config.urlCredentialStorage = nil
      let session = URLSession(configuration: config, delegate: NoRedirects(), delegateQueue: nil)
      let socket = session.webSocketTask(with: request)
      socket.maximumMessageSize = 256 * 1024
      let timer = Task {
        try await Task.sleep(for: .seconds(15))
        socket.cancel(with: .goingAway, reason: nil)
      }
      defer {
        timer.cancel()
        socket.cancel(with: .normalClosure, reason: nil)
        session.finishTasksAndInvalidate()
      }
      socket.resume()
      do {
        let first = try await withTaskCancellationHandler {
          try await socket.receive()
        } onCancel: {
          socket.cancel(with: .goingAway, reason: nil)
        }
        try Task.checkCancellation()
        guard case .string(let raw) = first,
          let event = try? JSONSerialization.jsonObject(with: Data(raw.utf8)) as? [String: Any],
          event["type"] as? String == "session.created"
        else { throw LabError("未收到实时会话就绪事件。请检查接口及实时模型 ID。") }
      } catch {
        try Task.checkCancellation()
        if let known = error as? LabError { throw known }
        let code =
          (socket.response as? HTTPURLResponse).map { "HTTP " + String($0.statusCode) + " · " }
          ?? ""
        if (socket.response as? HTTPURLResponse)?.statusCode == 101 {
          throw LabError("WebSocket 已升级，但未收到会话就绪事件。")
        }
        throw LabError(code + "Realtime 握手未通过，请确认中转站和所选模型支持该协议。")
      }
    }

    static func catalog(_ service: Service) async throws -> String {
      let config = URLSessionConfiguration.ephemeral
      config.httpCookieStorage = nil
      config.urlCredentialStorage = nil
      config.urlCache = nil
      config.timeoutIntervalForResource = 8
      let session = URLSession(configuration: config, delegate: NoRedirects(), delegateQueue: nil)
      defer { session.invalidateAndCancel() }
      let (bytes, response) = try await session.bytes(
        for: service.diagnosticRequest(realtime: false))
      guard let http = response as? HTTPURLResponse else { throw LabError("无法获取模型列表。") }
      try ModelAPI.validate(http.statusCode)
      var data = Data()
      for try await byte in bytes {
        guard data.count < 2_000_000 else { throw LabError("模型列表过大。") }
        data.append(byte)
      }
      guard let names = Service.liveCandidates(data) else { throw LabError("未识别服务的模型列表。") }
      if names.isEmpty { return "列表中未发现名称含 Realtime 或 Gemini Live / Native Audio 的模型。" }
      return "实时模型候选（尚未验证） " + names.prefix(4).joined(separator: "、")
    }

    // Use the same request and action parser as a real visual step. The
    // generated number exists only in the image. Never perform the result.
    static func check(_ service: Service, progress: @MainActor (String) -> Void) async throws {
      let answer = String(Int.random(in: 10000...99999))
      let image = NSImage(size: NSSize(width: 540, height: 240))
      image.lockFocus()
      NSColor.white.setFill()
      NSRect(x: 0, y: 0, width: 540, height: 240).fill()
      (answer as NSString).draw(
        at: NSPoint(x: 110, y: 66),
        withAttributes: [
          .font: NSFont.monospacedDigitSystemFont(ofSize: 94, weight: .medium),
          .foregroundColor: NSColor.black,
        ])
      image.unlockFocus()
      guard let tiff = image.tiffRepresentation,
        let jpg = NSBitmapImageRep(data: tiff)?.representation(
          using: .jpeg, properties: [.compressionFactor: 0.84])
      else { throw LabError("无法生成测试图。") }
      let frame = PilotFrame(items: [], image: jpg)
      let prompt = DesktopLoop.prompt(
        "读取图片中的五位数字。这是识图测试，请返回 action 为 ask、value 为这五位数字的 JSON，不输出其他文字。",
        app: "Pilot", frame: frame, history: [])
      let raw = try await ModelAPI.ask(service, prompt: prompt, png: jpg, progress: progress)
      try Task.checkCancellation()
      guard case .ask(let actual) = try DesktopStep.decode(raw), actual == answer else {
        throw LabError("模型已响应，但未正确读出测试图中的数字。")
      }
    }
  }

  struct PilotModelEditor: View {
    let lab: Workspace
    var saved: (PilotProfile?) throws -> Void
    @State private var address: String
    @State private var model: String
    @State private var key: String
    @State private var wire: Wire
    @State private var stream: Bool
    @State private var error = ""
    @State private var check: Task<Void, Never>?
    @State private var checkMessage = ""
    @State private var started = Date()
    @Environment(\.dismiss) private var dismiss
    init(lab: Workspace, saved: @escaping (PilotProfile?) throws -> Void) {
      self.lab = lab
      self.saved = saved
      _address = State(initialValue: lab.address)
      _model = State(initialValue: lab.model)
      _key = State(initialValue: lab.key)
      _wire = State(initialValue: lab.wire)
      _stream = State(initialValue: lab.stream)
    }
    var body: some View {
      VStack(alignment: .leading, spacing: 15) {
        Text("Pilot 模型连接").font(.title2.bold())
        Form {
          TextField("接口地址", text: $address, prompt: Text("https://…/v1")).onChange(of: address) {
            _, _ in key = ""
          }
          TextField("模型 ID", text: $model, prompt: Text("支持图片输入的模型"))
          SecureField("API 密钥", text: $key)
          DisclosureGroup("高级选项") {
            Picker("接口协议", selection: $wire) {
              ForEach(Wire.allCases, id: \.self) { Text($0.rawValue).tag($0) }
            }
            Toggle("流式响应", isOn: $stream)
            Button("检测 Realtime 握手") { testConnection(realtime: true) }
              .disabled(model.isEmpty || address.isEmpty).help("只检测当前服务，未连接时查询可用模型列表，不发送声音和画面。")
          }
        }.textFieldStyle(.roundedBorder).disabled(check != nil)
        HStack {
          Button(check == nil ? "测试识图" : "停止测试") {
            if let check { check.cancel() } else { testConnection() }
          }.disabled(model.isEmpty || address.isEmpty)
          if check != nil {
            ProgressView().controlSize(.small)
            Text(started, style: .timer).monospacedDigit().fixedSize()
          }
          Text(checkMessage.isEmpty ? "仅发送随机数字测试图和提示词，可能产生费用。" : checkMessage)
            .font(.callout).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
        }
        Text("配置保存在这台 Mac 的钥匙串中。更换地址时需重新填写密钥。").font(.callout).foregroundStyle(.secondary)
        Text(
          "启用后，Pilot 会在执行任务时自动向所填服务发送指令、当前目标窗口的截图、控件、菜单和操作记录，可能产生费用。Pilot 会直接执行指令，不再逐步确认。说「停止操作」或点停止即可打断，已执行的操作不会撤回。"
        ).font(.callout).fixedSize(horizontal: false, vertical: true)
        if !error.isEmpty { Text(error).foregroundStyle(.orange) }
        HStack {
          if !lab.address.isEmpty {
            Button("移除配置", role: .destructive) { commit(clear: true) }.disabled(check != nil)
          }
          Spacer()
          Button("取消") { dismiss() }.keyboardShortcut(.cancelAction)
          Button("保存并启用") { commit(clear: false) }.buttonStyle(.borderedProminent)
            .disabled(check != nil || model.isEmpty || address.isEmpty)
        }
      }.padding(24).frame(width: 480)
        .onDisappear { check?.cancel() }
        .onChange(of: address) { _, _ in clearCheck() }
        .onChange(of: key) { _, _ in clearCheck() }
        .onChange(of: model) { _, _ in clearCheck() }
        .onChange(of: stream) { _, _ in clearCheck() }
        .onChange(of: wire) { _, _ in clearCheck() }
    }
    private func clearCheck() {
      error = ""
      checkMessage = ""
    }
    private func testConnection(realtime: Bool = false) {
      error = ""
      started = Date()
      checkMessage = realtime ? "正在检测实时连接…" : "正在请求模型…"
      check = Task { @MainActor in
        defer { check = nil }
        do {
          let service = try Service(
            address: address, model: model, key: key, wire: wire, stream: stream)
          if realtime {
            do {
              try await PilotModelProbe.realtime(service)
              checkMessage = "Realtime 握手通过，未发送音频或画面。"
            } catch let failure as LabError {
              try Task.checkCancellation()
              checkMessage = "正在检查实时模型列表…"
              let hint = (try? await PilotModelProbe.catalog(service)) ?? "未能读取模型列表。"
              try Task.checkCancellation()
              checkMessage = hint
              self.error = failure.message
            }
            return
          }
          try await PilotModelProbe.check(service) { checkMessage = $0 }
          let elapsed = String(format: "%.1f", -started.timeIntervalSinceNow)
          checkMessage = "识图通过 · " + (stream ? "流式" : "非流式") + " · " + elapsed + " 秒"
        } catch is CancellationError {
          checkMessage = "测试已停止。"
        } catch {
          checkMessage = realtime ? "未建立实时会话" : "识图测试未通过"
          self.error = (error as? LabError)?.message ?? "模型连接失败。"
        }
      }
    }
    private func commit(clear: Bool) {
      do {
        if clear {
          try SecureStore.remove(PilotStore.model)
          try saved(nil)
        } else {
          let config = try PilotProfile(
            address: address, model: model, key: key, wire: wire, stream: stream)
          try SecureStore.save(config, PilotStore.model)
          try saved(config)
        }
        dismiss()
      } catch { self.error = error.localizedDescription }
    }
  }
#endif
