import SwiftUI

struct SpeechSettings: View {
  @ObservedObject var live: LiveControl
  @Environment(\.dismiss) private var dismiss

  var body: some View {
    VStack(alignment: .leading, spacing: 16) {
      Label("语音输入", systemImage: "waveform").font(.title2.bold())
      Text(live.cloudListening ? "正在使用阿里云千问实时识别" : "正在使用 Mac 本机中文听写").font(.headline)
      Text("阿里云听写免登录，无需填写阿里云密钥。点麦克风后，检测到声音的片段会经 Sharkode 服务器发送给阿里云识别。停止后不再发送，Pilot 不保存录音。")
        .fixedSize(horizontal: false, vertical: true)
      Text(live.speechBound ? "已绑定手机，不占用访客每日试用次数。云端仍受服务总预算和频率限制。" : "未绑定手机时使用共享的访客试用额度。绑定后自动切换。")
      Text("边说边转写，停顿后合并成完整指令再操作。本机听写只在这台 Mac 上识别。").foregroundStyle(.secondary)
      HStack {
        Button("取消") { dismiss() }.keyboardShortcut(.cancelAction)
        Spacer()
        Button(live.cloudListening ? "改用本机听写" : "启用阿里云") {
          PilotStore.selectCloud(!live.cloudListening, for: live)
          dismiss()
        }.buttonStyle(.borderedProminent).disabled(live.listening || live.requesting)
      }
    }.padding(24).frame(width: 456)
  }
}
