import SwiftUI

struct GeminiEditor: View {
  @ObservedObject var live: LiveControl
  @State private var draft: GeminiProfile
  @State private var status = ""
  @State private var test: Task<Void, Never>?
  @Environment(\.dismiss) private var dismiss
  init(live: LiveControl) {
    self.live = live
    _draft = State(initialValue: live.liveProfile ?? GeminiProfile())
  }
  var body: some View {
    VStack(alignment: .leading, spacing: 16) {
      Label("Gemini Live", systemImage: "waveform").font(.title2.bold())
      Text("点麦克风后，语音和目标窗口的变化画面将持续发送到以下服务。模型可操作窗口，工具结果可包含控件名称。点停止立即断开。服务商可能按用量收费。")
        .foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
      Form {
        TextField("WebSocket 地址", text: $draft.endpoint)
          .onChange(of: draft.endpoint) { _, _ in draft.key = "" }
        TextField("模型 ID", text: $draft.model)
        Picker("密钥方式", selection: $draft.bearer) {
          Text("x-goog-api-key").tag(false)
          Text("Bearer").tag(true)
        }
        SecureField("Live 密钥", text: $draft.key)
        Toggle("麦克风使用 Live", isOn: $draft.enabled)
      }.textFieldStyle(.roundedBorder).disabled(test != nil)
      Text("仅支持 Gemini Live 原生协议。密钥单独保存在本机钥匙串。仅请求文字回复，请使用支持 TEXT 输出的实时模型。").font(.callout).foregroundStyle(
        .secondary)
      HStack {
        Button(test == nil ? "测试连接" : "停止测试") {
          if let test { test.cancel() } else { probe() }
        }.disabled(draft.key.isEmpty)
        if test != nil { ProgressView().controlSize(.small) }
        Text(status.isEmpty ? "仅建立会话，不发送音视频。" : status).font(.callout)
          .fixedSize(horizontal: false, vertical: true)
      }
      Divider()
      HStack {
        if live.liveProfile != nil {
          Button("移除 Live", role: .destructive) { save(true) }.disabled(test != nil)
        }
        Spacer()
        Button("取消") { dismiss() }.keyboardShortcut(.cancelAction)
        Button(draft.enabled ? "保存并启用" : "保存") { save(false) }
          .buttonStyle(.borderedProminent).disabled(test != nil || draft.key.isEmpty)
      }
    }.padding(24).frame(width: 490)
      .onDisappear { test?.cancel() }
      .onChange(of: draft) { _, _ in status = "" }
  }
  private func save(_ remove: Bool) {
    do {
      if remove {
        try SecureStore.remove(GeminiProfile.storage)
        live.liveProfile = nil
      } else {
        _ = try draft.request()
        try SecureStore.save(draft, GeminiProfile.storage)
        live.liveProfile = draft
      }
      live.status = live.usingLive ? "Live 已启用，点麦克风连接。" : "Live 已关闭。"
      dismiss()
    } catch { status = error.localizedDescription }
  }
  private func probe() {
    status = "正在等待模型会话就绪…"
    test = Task { @MainActor in
      defer { test = nil }
      do {
        let link = try GeminiLink(draft)
        defer { link.close() }
        try await link.connect()
        try Task.checkCancellation()
        status = "会话已就绪，未发送音视频。"
      } catch { status = Task.isCancelled ? "测试已停止。" : error.localizedDescription }
    }
  }
}
