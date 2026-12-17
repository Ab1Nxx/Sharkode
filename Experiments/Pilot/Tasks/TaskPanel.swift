import SwiftUI

struct TaskPanel: View {
  @ObservedObject var lab: Workspace
  var embedded = false
  @State private var settings = false
  @State private var confirmReplace = false
  var body: some View {
    VStack(alignment: .leading, spacing: 16) {
      HStack {
        Image(systemName: "sparkles").foregroundStyle(.blue).font(.title)
        Text("Sharkode Pilot").font(.system(size: 22, weight: .bold, design: .rounded))
        Spacer()
        Text(embedded ? "写作" : "写作实验  03").font(.headline).foregroundStyle(.secondary)
      }
      Divider()
      VStack(alignment: .leading, spacing: 10) {
        HStack {
          Text("想写点什么？").font(.headline)
          Spacer()
          Picker("写作方式", selection: $lab.cloud) {
            Text("本地模板").tag(false)
            Text("中转站模型").tag(true)
          }.labelsHidden().pickerStyle(.segmented).fixedSize()
          #if !PILOT_HOST
          if lab.cloud {
            Button {
              settings = true
            } label: {
              Label("配置", systemImage: "slider.horizontal.3")
            }
          }
          #endif
        }
        TextField("输入指令，也可使用系统听写", text: $lab.instruction, axis: .vertical)
          .lineLimit(2...4).textFieldStyle(.roundedBorder).controlSize(.large)
        HStack {
          Menu("试一试") {
            Button("明天的工作计划") { lab.instruction = "打开备忘录，写一份明天的工作计划" }
            Button("速记到文本编辑") { lab.instruction = "打开文本编辑，记下明天上午十点测试远程控制，重点看响应速度和中途取消。" }
            Button("带重点的计划") { lab.instruction = "用文本编辑写一份明天的工作计划：先完成安卓和 iPhone 的连接对比测试。" }
          }.fixedSize()
          Spacer()
          if lab.generating {
            Button("停止生成") { lab.cancel() }.keyboardShortcut(.cancelAction)
          } else {
            Button(lab.cloud ? "发送指令并生成草稿" : "生成草稿") {
              if lab.cloud && (lab.model.isEmpty || lab.address.isEmpty) {
                settings = true
              } else if !lab.body.isEmpty && lab.receipt == nil {
                confirmReplace = true
              } else {
                lab.generate()
              }
            }.buttonStyle(.borderedProminent).controlSize(.large)
          }
        }
        if lab.cloud {
          Text("只向配置的模型服务发送写作请求，可能计费。请勿填写敏感信息。")
            .font(.caption).foregroundStyle(.secondary)
        }
      }.disabled(lab.writing)
      VStack(alignment: .leading, spacing: 10) {
        HStack {
          Label("草稿", systemImage: "doc.text").font(.headline)
          Spacer()
          Text("\(lab.body.count) 字").font(.caption).foregroundStyle(.secondary)
        }
        Divider()
        if lab.body.isEmpty && lab.title.isEmpty && !lab.ready {
          VStack(spacing: 12) {
            Image(systemName: "square.and.pencil").font(.largeTitle).foregroundStyle(.tertiary)
            Text("草稿会出现在这里").font(.title3)
            Text("可以先改好内容，再选保存位置。").foregroundStyle(.secondary)
          }.frame(maxWidth: .infinity, maxHeight: .infinity)
        } else {
          TextField("标题", text: $lab.title).font(.title2.bold()).textFieldStyle(.plain)
          TextEditor(text: $lab.body).font(.system(size: 14)).lineSpacing(4)
            .scrollContentBackground(.hidden).padding(.horizontal, -5)
        }
      }.padding(16).frame(minHeight: 206, idealHeight: 255, maxHeight: .infinity)
        .background(Color(nsColor: .textBackgroundColor), in: RoundedRectangle(cornerRadius: 12))
        .disabled(lab.busy || lab.receipt != nil)
      HStack {
        if lab.busy {
          ProgressView().controlSize(.small)
        } else {
          Image(
            systemName: lab.failed
              ? "exclamationmark.triangle"
              : lab.receipt != nil ? "checkmark.circle.fill" : "info.circle"
          )
          .foregroundStyle(
            lab.failed ? Color.orange : lab.receipt != nil ? Color.green : Color.secondary)
        }
        Text(lab.info).font(.callout).fixedSize(horizontal: false, vertical: true)
      }
      HStack {
        Picker("保存到", selection: $lab.target) {
          ForEach(Destination.allCases, id: \.self) { Text($0.rawValue).tag($0) }
        }.pickerStyle(.segmented).fixedSize().disabled(lab.busy || lab.receipt != nil)
        Spacer()
        if let receipt = lab.receipt {
          if let url = receipt.file {
            Button("在访达中显示") { NSWorkspace.shared.activateFileViewerSelecting([url]) }
          }
          Button("下一篇") {
            lab.invalidate()
            lab.body = ""
            lab.title = ""
            lab.instruction = ""
          }.controlSize(.large)
        } else {
          Button("核对并新建…") { lab.review() }.buttonStyle(.borderedProminent).controlSize(.large)
            .disabled(!lab.ready || lab.busy)
        }
      }
    }.padding(22).frame(
      minWidth: 544, idealWidth: 586, maxWidth: 810, minHeight: 552, idealHeight: 624
    )
    #if !PILOT_HOST
    .sheet(isPresented: $settings) { ModelSettings(lab: lab) }
    #endif
    .sheet(item: $lab.approval) { a in review(a) }
    .alert("替换当前草稿？", isPresented: $confirmReplace) {
      Button("保留草稿", role: .cancel) {}
      Button("重新生成") { lab.generate() }
    } message: {
      Text("新草稿生成成功后，当前未保存的编辑将被替换。")
    }
    .onDisappear {
      lab.cancel()
      if !embedded { lab.key = "" }
    }
  }
  private func review(_ a: Workspace.Approval) -> some View {
    VStack(alignment: .leading, spacing: 16) {
      Label(
        a.target == .notes ? "新建一条备忘录" : "新建一个本地文本文件",
        systemImage: a.target == .notes ? "note.text" : "doc.plaintext"
      ).font(.title2.bold())
      Text(
        a.target == .notes
          ? "保存到默认账户的非共享文件夹，可能通过账户同步。首次使用会请求自动化权限。" : "保存在本机 Sharkode Pilot 的草稿目录，用「文本编辑」打开。"
      )
      .foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
      ScrollView {
        VStack(alignment: .leading, spacing: 12) {
          Text(verbatim: a.draft.title).font(.headline)
          Text(verbatim: a.draft.body).lineSpacing(4)
        }.frame(maxWidth: .infinity, alignment: .leading).padding(16)
      }.frame(height: 238).background(
        Color(nsColor: .textBackgroundColor), in: RoundedRectangle(cornerRadius: 10))
      HStack {
        Button("返回修改") { lab.approval = nil }.keyboardShortcut(.cancelAction)
        Spacer()
        Button("确认新建") { lab.confirm(a.id) }.buttonStyle(.borderedProminent)
      }.controlSize(.large)
    }.padding(24).frame(width: 500).interactiveDismissDisabled()
  }
}
#if !PILOT_HOST
struct ModelSettings: View {
  @ObservedObject var lab: Workspace
  @Environment(\.dismiss) var dismiss
  var body: some View {
    VStack(alignment: .leading, spacing: 16) {
      Text("模型连接").font(.title2.bold())
      Form {
        Picker("接口协议", selection: $lab.wire) {
          ForEach(Wire.allCases, id: \.self) { Text($0.rawValue).tag($0) }
        }
        TextField("接口地址", text: $lab.address)
        TextField("模型 ID", text: $lab.model)
        SecureField("API Key", text: $lab.key)
        Toggle("流式响应", isOn: $lab.stream)
      }.textFieldStyle(.roundedBorder)
      Text("密钥只在本次运行中使用。修改接口地址会清空密钥。").font(.caption).foregroundStyle(.secondary)
      HStack {
        Button("清空密钥") { lab.key = "" }
        Spacer()
        Button("完成") { dismiss() }.keyboardShortcut(.defaultAction)
      }
    }.padding(24).frame(width: 470)
  }
}
#endif
#if !PILOT_TEST && !PILOT_LIVE
  @main struct TaskPilot: App {
    @StateObject var lab = Workspace()
    var body: some Scene {
      Window("Sharkode Pilot · 写作实验", id: "tasks") { TaskPanel(lab: lab) }
        .windowResizability(.contentSize).defaultPosition(.center)
    }
  }
#endif
