# Sharkode Community

用于在手机或平板上查看电脑窗口、操作键盘鼠标、发送语音指令和接收任务状态的跨端源码快照。当前为私有审查版，未选定对外开源许可证。

| 目录 | 用途 |
| --- | --- |
| Phone、Shared、Widgets、LiveActivity | iPhone、iPad、Apple 平台共享协议与小组件 |
| Android | Android 原生客户端与本地调试构建 |
| Mac、Windows、Experiments | 电脑被控端及 Mac 所需的 Pilot 源码 |
| Peer | WebRTC 传输、ICE、STUN 及相关测试 |
| Cloud | 网关、配对、权限、消息、计量与后台接口 |
| Web | 管理后台静态资源、广告报告及采集脚本子集 |
| ThirdParty | 依赖源码及许可文件 |

## 本地验证

使用 Go 1.26.2。下列命令从仓库根目录执行，各模块单独测试。

```sh
(cd Cloud && go test ./...)
(cd Peer && go test ./...)
(cd Windows && go test ./...)
mkdir -p build
(cd Windows && GOOS=windows GOARCH=amd64 go build -o ../build/host.exe .)
(cd Cloud && go run .)
```

另开终端执行 `curl -i http://127.0.0.1:48700/health`，预期为 204。管理服务只监听本地 48701。使用隔离的空状态目录，避免加载正式环境变量。Windows 运行时的 WebView2 和视频助手须自行准备，编译通过不等同于安装包可分发。

### Apple

在安装 Xcode、XcodeGen 和 Go 的 Mac 上执行：

```sh
bash Tools/build-peer.sh
python3 Tools/apple-project.py
open PulseLink.xcodeproj
```

默认通过 SwiftPM 解析 Sparkle 2.10.1。也可将自行校验的同版本框架放在 ThirdParty/Sparkle.framework 后再生成工程。选择 PulseLink 或 PulseLink Host。模拟器和本机调试不使用官方签名。真机需配置自己的开发团队、标识和能力。

### Android

准备 JDK 21、Android SDK 35、Build Tools 35.0.0、NDK r27c，配置 ANDROID_HOME、ANDROID_NDK_HOME 和本地调试 keystore。安装 Peer/go.mod 对应版本的 gomobile 和 gobind 后执行 `bash Android/build-preview.sh`。只生成 arm64 调试包，产物在 build/android-preview。

## 接入自己的环境

默认地址为不可用的占位符。使用自己的服务前，需同步修改各端配置及下载校验正则，可用下列命令定位：

```sh
git grep -n -E 'example[.]invalid|gateway.*example.*invalid|192[.]0[.]2[.]45|REPLACE_WITH_OWN'
```

- 为账号网关配置自己的域名、TLS、直连发现与 STUN 服务。保留对绑定、权限、更新签名的校验。
- 另行设置客户端标识、系统登录、通知、邮件、支付、语音服务和更新签名。支付商品编号为示例。Apple 根证书是用于校验的公开证书。
- 仓库中包含业务逻辑及部分管理界面。公开前应审查服务边界、资源授权及第三方许可。官方账号、会员、数据、生产密钥、发布流水线及运行环境不随附。
- 示例数据不代表实际投放或业务。连接、推送和付费均未在自建环境完成端到端验收。

参考 [变更记录](CHANGELOG.md)。
