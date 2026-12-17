import SwiftUI

struct LivePanel: View {
  @ObservedObject var live: LiveControl
  @Binding var speechSettings: Bool
  @Environment(\.colorScheme) var scheme
  @Environment(\.accessibilityReduceMotion) var reduce
  private var purple: Color {
    scheme == .dark
      ? Color(red: 0.66, green: 0.59, blue: 1) : Color(red: 0.39, green: 0.28, blue: 0.89)
  }
  private var busy: Bool { live.active || live.demo || live.requesting }
  private var recording: Bool { live.listening || live.requesting }
  private var actionsLocked: Bool { busy || recording }
  var body: some View {
    VStack(alignment: .leading, spacing: 16) {
      HStack {
        Label(live.modeTitle, systemImage: "viewfinder")
          .lineLimit(1).truncationMode(.middle).foregroundStyle(purple).help(live.modeTitle)
        Spacer()
        Button {
          live.changeCaption(CaptionChange(visible: !live.captionsOn))
        } label: {
          Label("字幕", systemImage: live.captionsOn ? "captions.bubble.fill" : "captions.bubble")
        }
        .help("可以说「字幕调成黄色」「字号放大一点」")
        Button {
          live.stop()
          live.writing = true
        } label: {
          Label("写作", systemImage: "square.and.pencil")
        }
        .disabled(busy)
      }.controlSize(.large)
      HStack(spacing: 12) {
        Button {
          live.toggleMic()
        } label: {
          ZStack {
            Circle().fill((recording ? Color.red : purple).opacity(0.13)).frame(
              width: 75, height: 75
            )
            .scaleEffect(reduce ? 1 : 1 + live.volume * 0.18)
            Circle().fill(recording ? Color.red : purple).frame(width: 59, height: 59)
            Image(systemName: recording ? "stop.fill" : "mic.fill").font(
              .system(size: 23, weight: .medium)
            ).foregroundStyle(.white)
          }
        }.buttonStyle(.plain).accessibilityLabel(recording ? "停止聆听" : "开始聆听").disabled(
          live.demo || (!recording && live.active))
        VStack(alignment: .leading, spacing: 6) {
          Text(
            live.demo
              ? "模拟语音演示"
              : live.requesting
                ? (live.usingLive ? "连接 Live…" : "正在连接麦克风")
                : live.listening ? live.hearingPhase : "点麦克风，直接说"
          ).font(.system(size: 19, weight: .semibold))
          if live.listening {
            HStack(spacing: 3) {
              ForEach(0..<18, id: \.self) { i in
                Capsule().fill(purple.opacity(0.78)).frame(
                  width: 4, height: 4 + (reduce ? 0 : live.volume * 20 * abs(sin(Double(i) * 1.7))))
              }
            }.frame(height: 21)
          } else {
            Text(live.demo ? "使用预设片段，不录音" : (live.usingLive ? "发送语音和目标窗口画面" : "也可以打字，按回车执行"))
              .foregroundStyle(.secondary)
          }
        }
        Spacer()
        if !live.usingLive {
          Button {
            speechSettings = true
          } label: {
            Label(
              live.cloudListening ? "阿里云" : "本机听写",
              systemImage: live.cloudListening ? "cloud.fill" : "waveform")
          }.help("切换语音识别来源").disabled(actionsLocked).fixedSize()
        }
        if busy || recording {
          Button {
            live.stop()
          } label: {
            Label("停止", systemImage: "stop.circle.fill")
          }.tint(.red).buttonStyle(.bordered).controlSize(.large)
            .help(live.hotkey ? "全局停止 " + live.hotkeyText : "此窗口内按 Esc 停止")
        }
      }.padding(.horizontal, 14).padding(.vertical, 12)
        .background(purple.opacity(0.075), in: RoundedRectangle(cornerRadius: 18))
      HStack {
        TextField(live.usingLive ? "文字指令使用普通模型" : "输入指令", text: $live.input).textFieldStyle(
          .roundedBorder
        ).controlSize(.large)
          .onSubmit { if !live.demo { live.send() } }.disabled(
            actionsLocked || !live.continuous)
        Button("执行") { live.send() }.buttonStyle(.borderedProminent).controlSize(.large)
          .disabled(live.input.isEmpty || actionsLocked || !live.continuous)
      }
      HStack {
        Menu("示例指令") {
          ForEach(
            [
              "帮我打开一个应用", "把它最小化", "把它切到最前面", "能产生字幕吗？",
              "把字幕调成黄色", "字号再大一点", "向下滚动", "打开备忘录，写一份明天的工作计划",
              "打开计算器", "移动到设置", "打开默认浏览器", "帮我找一个听歌的软件",
            ],
            id: \.self
          ) { s in Button(s) { live.input = s } }
          Divider()
          Menu("白板练习") {
            ForEach(["打开白板，输入你好，Sharkode", "点击星标", "点击换行"], id: \.self) { phrase in
              Button(phrase) {
                live.chooseWindow(nil)
                live.input = phrase
              }
            }
          }
        }.fixedSize().disabled(actionsLocked)
        Button("本机演示") { live.play() }.disabled(actionsLocked)
          .help("用白板演示输入和点击，不使用麦克风或模型。")
        Spacer()
        Button(live.usingLive ? "测试连接" : "测试识图") { live.checkModel() }
          .disabled(actionsLocked)
          .help(live.usingLive ? "只建立会话，不发送音视频。" : "发送生成的数字图和提示词，不发送桌面，可能计费。")
      }
      Divider()
      HStack {
        Image(systemName: "cursorarrow.rays").foregroundStyle(purple)
        Text("控制窗口").fontWeight(.medium)
        Menu {
          if live.usingLive || (live.interpret && live.vision) {
            Button("自动跟随前台窗口") { live.followFront() }
          }
          if !live.usingLive { Button("Pilot 白板") { live.chooseWindow(nil) } }
          Divider()
          ForEach(live.windows) { w in
            Button(w.label) {
              live.chooseWindow(w)
            }
          }
          Divider()
          Button("刷新窗口列表") { live.refresh() }
        } label: {
          Text(
            live.usingLive && recording
              ? (live.liveWindow.isEmpty ? "暂无窗口" : live.liveWindow) : live.targetLabel
          ).lineLimit(1)
        }
        Button {
          Launch.reload()
          live.refresh()
        } label: {
          Image(systemName: "arrow.clockwise")
        }.help("刷新窗口列表").accessibilityLabel("刷新窗口列表")
      }.controlSize(.large).disabled(actionsLocked)
      VStack(alignment: .leading, spacing: 10) {
        let working =
          live.active || live.requesting || live.demo
          || (live.listening && ["正在操作", "正在思考"].contains(live.status))
        let acting = live.status == "正在操作"
        let checking = live.status == "正在核对结果"
        HStack(spacing: 12) {
          Image(
            systemName: working
              ? (checking
                ? "doc.text.magnifyingglass" : (acting ? "cursorarrow.click.2" : "sparkles"))
              : (live.error ? "exclamationmark.circle.fill" : "waveform")
          )
          .font(.system(size: 21, weight: .medium))
          .foregroundStyle(live.error ? Color.orange : purple)
          .symbolEffect(.pulse, options: .repeating, isActive: working && !reduce)
          .frame(width: 30, height: 30)
          Text(
            verbatim: working
              ? (checking || acting ? live.status : (live.requesting ? "正在连接" : "正在思考"))
              : live.status
          )
          .font(.headline).lineLimit(3)
        }.frame(maxWidth: .infinity, alignment: .leading)
        if let question = live.question, !question.options.isEmpty {
          HStack {
            ForEach(Array(question.options.enumerated()), id: \.offset) { i, app in
              Button(app.rawValue) { live.chooseApp(i) }.lineLimit(1).help(
                app.path ?? app.rawValue)
            }
          }
        }
      }.padding(15).frame(
        maxWidth: .infinity, minHeight: 92, maxHeight: .infinity, alignment: .leading
      )
      .background(Color(nsColor: .controlBackgroundColor), in: RoundedRectangle(cornerRadius: 14))
      HStack {
        if live.usingLive {
          Label("实时音视频", systemImage: "waveform")
        } else if live.cloudListening {
          Label("自动合并停顿 · 说「停止操作」可打断", systemImage: "cloud")
        } else {
          Label("自动合并停顿 · 说「停止操作」可打断", systemImage: "mic")
        }
        Spacer()
        Text(live.hotkey ? "全局停止  " + live.hotkeyText : "窗口内按 Esc 停止").foregroundStyle(.secondary)
      }.font(.callout)
    }.padding(22)
      .tint(purple)
      .onAppear { live.setup() }
      .onDisappear { live.suspendControls() }
      .onReceive(
        NSWorkspace.shared.notificationCenter.publisher(
          for: NSWorkspace.didActivateApplicationNotification)
      ) { _ in
        if (live.usingLive || (live.vision && live.interpret)) && !live.active { live.refresh() }
      }
      .sheet(isPresented: $live.writing) {
        VStack(spacing: 0) {
          HStack {
            Spacer()
            Button("返回控制") { live.writing = false }
          }.padding([.horizontal, .top], 16)
          TaskPanel(lab: live.writer, embedded: true)
        }.interactiveDismissDisabled()
      }
  }
}
