# Sharkode Pilot

Pilot 集成在 [Mac Host](../../Mac/Pilot/) 中。手机负责传音，Mac 负责听写、理解指令、定位窗口和执行操作。Windows 暂不支持 Pilot。

## 自建与使用

1. 按[构建指南](../../README.md#build)编译客户端。配置自有网关、设备配对、TLS 和语音服务，替换示例域名及签名配置。社区快照未附带在用的服务凭据。
2. 在 Mac 的连接与隐私设置中允许 Pilot，配置自己的兼容模型接口，检查屏幕录制和辅助功能权限。需要看图时使用支持图像输入的模型。
3. 手机直连 Mac 主屏幕后，打开语音控制，选择 Pilot，按住说话，松手执行。手机入口与 Skydive 共用 `SkydiveProOnly`。自建管理员可以在权益策略中配置。
4. 建议先在无敏感内容的测试窗口试用。语音会送往配置的听写服务，窗口画面、指令及可见文字可能发送给模型服务。实际点击和输入会改变电脑内容，操作前请检查目标。退出 Pilot 可停止后续操作。

## 本机回归

在装有 Xcode 的 Mac 上，从仓库根目录运行以下命令。测试使用本机模拟响应、临时应用窗口和合成数据，无需真实模型密钥。

```sh
bash Tools/build-peer.sh
python3 Tests/Pilot/run.py --live
```

[窗口命中](../../Mac/Pilot/Window.swift)和[多步执行](../../Mac/Pilot/DesktopLoop.swift)分别处理可操作窗口与剩余任务。真实应用的版本、布局和模型输出仍会影响执行结果。

## English

Pilot runs inside the Mac host. Build the clients, configure your own gateway, speech service and model endpoint, and grant the host Accessibility and Screen Recording access. Connect directly to the main display and choose Pilot in the phone voice controls. The phone checks the shared `SkydiveProOnly` setting. Speech, screen content and instructions may reach your chosen providers. Use non-sensitive test windows. The commands above run local synthetic checks without model credentials.
