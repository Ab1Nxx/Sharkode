# Sharkode · Developer guide

[Home](../README.md) · [简体中文](guide.zh.md) · [Quick start](#start) · [Build](#build) · [Self-host](#configure) · [Source map](#source)

For a first run, try the [two connection tests](#start). If you can connect but see no video, trace the [first frame](#first-frame).

<a id="architecture"></a>

## How the devices connect

![Direct WebRTC between a phone and computer, with cloud signaling and an optional video relay](images/architecture-en.png)

**How do the devices find each other?** [Cloud](../Cloud/) verifies the account and device pairing, then exchanges connection details. [Peer](../Peer/) uses WebRTC and ICE to test possible routes. [STUN](../Peer/cmd/stun/) discovers public address mappings without carrying screen video.

**Where does the video go?** The [Mac](../Mac/) or [Windows](../Windows/) host captures a window or display. Video travels directly between devices when possible. On restricted networks, a [video relay](../Cloud/preview.go) can take over if policy permits. Input and video can follow different routes.

<a id="first-frame"></a>

## From connection to first frame

![If permitted, relayed video can appear while direct paths are probed. The first usable direct frame triggers the switch.](images/handoff-en.png)

A route can be ready while the screen is still blank. If you are investigating a slow start, trace these three steps.

1. **Find a path.** [Route detection](../Peer/connection_progress.go) distinguishes LAN, public IPv6, IPv4 NAT traversal and virtual networks. Available interfaces determine which routes can be tested.
2. **Show the first frame.** The [Apple viewer](../Shared/PeerPreview.swift) and [Android viewer](../Android/src/cn/sharkode/mobile/DirectPreview.java) handle direct connections, waiting and recovery. If allowed, relayed video can appear while the direct path is starting up.
3. **Switch to direct video.** The viewer waits for a usable direct frame before switching. If input already feels responsive but the picture lags, check [frame assembly](../Peer/video.go) and [Android decoding](../Android/src/cn/sharkode/mobile/VideoDecoder.java).

<a id="start"></a>

## Quick start

To use the app, visit the [Sharkode website](https://sharkode.cn/). To explore the code, install **Go 1.26.2** and Git. Run these two tests in a macOS or Linux shell without a phone or an account.

```sh
git clone https://github.com/challmy/Sharkode.git
cd Sharkode
(cd Peer && go test -count=1 -v -run '^TestConnection(Progress|Kinds)$' .)
```

`PASS` verifies connection progress and route classification. Real-world connectivity needs a separate test. You can also clone from [Gitee](https://gitee.com/tyro-ch/sharkode-community) and enter that checkout.

From the repository root, start a local gateway with a temporary data directory.

```sh
cd Cloud
PULSE_STATE="$(mktemp -d)" go run .
```

Check the gateway in a second terminal.

```sh
curl -i http://127.0.0.1:48700/health
```

**HTTP 204** means the gateway is responding. The admin service listens on `127.0.0.1:48701`. This check does not pair a device. Each run creates a fresh temporary directory.

<details>
<summary><strong>Run the Cloud, Peer and Windows test suites</strong></summary>

Run these commands from the repository root.

```sh
(cd Cloud && go test ./...)
(cd Peer && go test ./...)
(cd Windows && go test ./...)
```

</details>

<a id="build"></a>

## Build the clients

[Apple](#apple) · [Android](#android) · [Windows](#windows) · [Self-hosting](#configure)

<a id="apple"></a>

### iPhone, iPad and Mac

Start at the repository root on a Mac with Xcode, XcodeGen, Python 3 and Go.

```sh
bash Tools/build-peer.sh
python3 Tools/apple-project.py
open PulseLink.xcodeproj
```

Choose `PulseLink` for iPhone or iPad and `PulseLink Host` for Mac. The [project generator](../Tools/apple-project.py) resolves Sparkle 2.10.1 through SwiftPM by default. Alternatively, place a verified copy of that version in `ThirdParty/Sparkle.framework` before generating the project.

For physical devices, configure your own development team, identifiers and capabilities. Grant Screen Recording and Accessibility permissions on the Mac.

<a id="android"></a>

### Android client

Prepare JDK 21, Android SDK 35, Build Tools 35.0.0, NDK r27c and a local debug keystore. Set `ANDROID_HOME` and `ANDROID_NDK_HOME`. Install the tool versions pinned by the [Peer module](../Peer/go.mod).

```sh
mobile=$(cd Peer && go list -m -f '{{.Version}}' golang.org/x/mobile)
go install "golang.org/x/mobile/cmd/gomobile@$mobile"
go install "golang.org/x/mobile/cmd/gobind@$mobile"
export PATH="$(go env GOPATH)/bin:$PATH"
bash Android/build-preview.sh
```

Find the arm64 debug APK in `build/android-preview/`. This repository includes the preview build process only.

<a id="windows"></a>

### Windows client

```sh
mkdir -p build
(cd Windows && GOOS=windows GOARCH=amd64 go build -o ../build/host.exe .)
```

This produces the x64 host executable. Supply WebView2 and the video helper separately. See [Windows capture](../Windows/window_windows.go).

<a id="configure"></a>

### Connect to your own services

Locate placeholders for service addresses, download checks and update keys.

```sh
git grep -n -E 'example[.]invalid|gateway.*example.*invalid|192[.]0[.]2[.]45|REPLACE_WITH_OWN'
```

- **Network.** Set up a gateway domain, TLS, direct discovery and STUN. Update client addresses and download validation rules together.
- **Identity and updates.** Supply your own app identifiers and update signing keys. Keep pairing, permission and signature checks enabled. The included Apple root certificate verifies signatures.
- **Optional services.** Configure login, mail, push notifications, voice and payments as needed. Product IDs and operational data are examples. Keep private keys and credentials outside the repository.

This snapshot excludes official accounts, user data, production credentials and release pipelines. Self-hosted pairing, push and payments still need end-to-end verification.

<a id="source"></a>

## Source map

| Area | Entry points |
| --- | --- |
| Apple client | [Main view](../Phone/PhoneApp.swift) · [State](../Phone/PhoneModel.swift) · [Widgets](../Widgets/) · [Live Activities](../LiveActivity/) |
| Android client | [Main view](../Android/src/cn/sharkode/mobile/Main.java) · [Connection card](../Android/src/cn/sharkode/mobile/ConnectionCard.java) · [Frame timing](../Android/src/cn/sharkode/mobile/VideoDeliveryClock.java) |
| Desktop hosts | [Mac Host](../Mac/Host.swift) · [Mac desktop](../Mac/Desktop.swift) · [Windows](../Windows/) · [Pilot](../Experiments/Pilot/) |
| Transport | [Peer](../Peer/peer.go) · [ICE](../Peer/pionice/) · [Apple protocol](../Shared/Protocol.swift) |
| Cloud and admin | [Gateway](../Cloud/main.go) · [Task alerts](../Cloud/task_watch.go) · [Admin API](../Cloud/admin.go) · [Console assets](../Web/console-kit/) |

<a id="credits"></a>

## Open source credits

The sharks on the cover come from the app’s ASCII scene. Here are the projects behind the animation, networking and interface.

| Project | How Sharkode uses it |
| --- | --- |
| [ASCII Sharks](https://github.com/stackedlol/ascii-sharks) · drewdi | Shark motion and character rendering. We adapted the species, grid density and pause behavior. [Scene](../ThirdParty/SharkScene/scene.ts) · [Source and pinned revision](../ThirdParty/SharkScene/SOURCE.md) · [MIT](../ThirdParty/SharkScene/LICENSE) |
| [DistortionWavesKit](https://github.com/Jakubantalik/Libraries.dev) · Jakub Antalik | Wave transitions and refraction on Apple devices. [SwiftUI and Metal source](../ThirdParty/DistortionWavesKit/Sources/DistortionWavesKit/) · [MIT](../ThirdParty/DistortionWavesKit/LICENSE) |
| [Liquid Glass UI](https://liquidglass.onemorethink.dev/) | Visual and interaction inspiration, especially [Sweep](https://liquidglass.onemorethink.dev/docs/sweep) and [Action Button](https://liquidglass.onemorethink.dev/docs/action-button) |
| [Pion WebRTC](https://github.com/pion/webrtc) · [Pion ICE](https://github.com/pion/ice) | Cross-platform real-time connections and route discovery. [Notices](../ThirdParty/Peer-NOTICES.txt) · [ICE license](../Peer/pionice/LICENSE) |
| [Sparkle](https://github.com/sparkle-project/Sparkle) | macOS updates. [License](../ThirdParty/Sparkle-LICENSE) |
| [Apache ECharts](https://github.com/apache/echarts) · [Tom Select](https://github.com/orchidjs/tom-select) | Charts and filters for the admin console. [Assets and licenses](../Web/console-kit/vendor/) |
