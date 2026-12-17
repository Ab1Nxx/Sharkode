import AVFoundation
import SwiftUI
import Accelerate

/// Converts each microphone buffer for live transmission without storing a recording.
private final class PhraseAudio: @unchecked Sendable {
    private let lock = NSLock()

    let push:(Data)->Void

    private let output = AVAudioFormat(commonFormat:.pcmFormatInt16, sampleRate:16000, channels:1, interleaved:false)!
    private let converter: AVAudioConverter?
    init(input:AVAudioFormat,push:@escaping(Data)->Void) { self.push=push; converter = AVAudioConverter(from:input,to:output) }
    func append(_ input: AVAudioPCMBuffer) -> Float {
        var rms:Float = 0
        if let channel=input.floatChannelData?.pointee { vDSP_rmsqv(channel,1,&rms,vDSP_Length(input.frameLength)) }
        let capacity = AVAudioFrameCount(ceil(Double(input.frameLength)*16000/input.format.sampleRate))+32
        if let converter, let buffer=AVAudioPCMBuffer(pcmFormat:output,frameCapacity:capacity) {
            var fed=false
            var error:NSError?
            let status=converter.convert(to:buffer,error:&error) { _, flag in
                if fed { flag.pointee = .noDataNow; return nil }
                fed=true; flag.pointee = .haveData; return input
            }
            if status != .error, let pcm=buffer.int16ChannelData?.pointee {
                lock.lock()
                let length=Int(buffer.frameLength)*2
                if length>0 {push(Data(bytes:pcm,count:length))}
                lock.unlock()
            }
        }
        return min(1,max(0,(20*log10(max(rms,0.0001))+57)/47))
    }

}

@MainActor final class Voice:ObservableObject {
    @Published var recording=false
    @Published var preparing=false
    @Published var finalizing=false
    @Published private(set) var completedPhrases = 0
    @Published var note=""
    @Published var levels=[Float](repeating:0,count:7)
    private let engine=AVAudioEngine()
    private var tapped=false
    private var generation=UUID()
    private var socket:URLSessionWebSocketTask?
    private var chunks:AsyncThrowingStream<Data,Error>.Continuation?
    private var sender:Task<Void,Never>?, receiver:Task<Void,Never>?, timeout:Task<Void,Never>?
    private var lastMeter=Date.distantPast
    func start(account:CloudAccount?,update:@escaping(String)->Void) async {
        if finalizing {stop()}
        guard !recording && !preparing, let account,UserDefaults.standard.bool(forKey:CloudVoiceConsent.key(account)) else{return}
        let id=generation
        preparing=true;note=""
        let mic=AVAudioApplication.shared.recordPermission == .granted ? true : await AVAudioApplication.requestRecordPermission()
        guard id==generation,!Task.isCancelled else{return}
        guard mic else{stop();note="请在系统设置中允许麦克风。";return}
        do{
            var parts=URLComponents();parts.scheme="wss";parts.host=account.serviceHost;parts.port=Int(account.port);parts.path="/v1/speech/live"
            guard let url=parts.url else{throw LinkError("服务器地址无效。")}
            var request=URLRequest(url:url);request.setValue("Bearer "+account.token,forHTTPHeaderField:"Authorization")
            let session=AVAudioSession.sharedInstance()
            try session.setCategory(.playAndRecord,mode:.measurement,options:[.mixWithOthers,.defaultToSpeaker]);try session.setActive(true)
            let node=engine.inputNode,format=node.outputFormat(forBus:0)
            guard format.sampleRate>0,format.channelCount>0 else{throw LinkError("当前没有可用麦克风。")}
            let (audio,pipe)=AsyncThrowingStream<Data,Error>.makeStream(bufferingPolicy:.bufferingOldest(200))
            chunks=pipe
            let convert=PhraseAudio(input:format){ b in if case .dropped=pipe.yield(b){pipe.finish(throwing:LinkError("网络连接较慢，请重试。"))} }
            let ws=CloudAccount.client.webSocketTask(with:request);socket=ws;ws.resume()
            node.installTap(onBus:0,bufferSize:1024,format:format){buffer,_ in
                let power=convert.append(buffer)
                Task{@MainActor in guard self.generation==id,self.recording,Date().timeIntervalSince(self.lastMeter)>0.065 else{return};self.lastMeter=Date();self.levels=Array(self.levels.dropFirst())+[power]}
            }
            tapped=true;try engine.start();preparing=false;recording=true
            sender=Task{
                do{var batch=Data();for try await piece in audio {try Task.checkCancellation();batch.append(piece)
                    while batch.count>=3200 {try await ws.send(.data(Data(batch.prefix(3200))));batch.removeFirst(3200)}}
                    try Task.checkCancellation();if !batch.isEmpty {try await ws.send(.data(batch))};try await ws.send(.string("finish"))
                }catch{failed(id)}
            }
            receiver=Task{
                struct Result:Decodable{let text:String;let done:Bool;let error:String?}
                do{while !Task.isCancelled{
                    let m=try await ws.receive();guard generation==id else{return}
                    guard case let .string(s)=m else{throw LinkError("语音服务响应异常。")}
                    let r=try JSONDecoder().decode(Result.self,from:Data(s.utf8))
                    if let error=r.error {stop();note=error;return}
                    if !r.text.isEmpty {update(r.text)}
                    if r.done{let completed = finalizing && !r.text.isEmpty;stop();if completed { completedPhrases += 1 };if r.text.isEmpty{note="未识别到语音，请再试一次。"};return}
                }}catch{failed(id)}
            }
            timeout=Task{do{try await Task.sleep(for:.seconds(89));if generation==id{finishPhrase()}}catch{}}
        }catch{failed(id)}
    }
    func finishPhrase(){
        guard recording else{return};endMic();recording=false;preparing=true;finalizing=true;chunks?.finish()
        let id=generation;timeout?.cancel();timeout=Task{do{try await Task.sleep(for:.seconds(10));failed(id)}catch{}}
    }
    private func failed(_ id:UUID){guard generation==id else{return};stop();note="实时语音识别未完成，已保留现有文字。"}
    private func endMic(){if engine.isRunning{engine.stop()};if tapped{engine.inputNode.removeTap(onBus:0);tapped=false};try? AVAudioSession.sharedInstance().setActive(false,options:.notifyOthersOnDeactivation)}
    func stop(){generation=UUID();endMic();sender?.cancel();receiver?.cancel();timeout?.cancel();chunks?.finish();socket?.cancel(with:.goingAway,reason:nil);socket=nil;chunks=nil;sender=nil;receiver=nil;timeout=nil;preparing=false;recording=false;finalizing=false;levels=Array(repeating:0,count:7)}
}

#if canImport(SharkPeer)
import SharkPeer
import CryptoKit
// Audio belongs to the negotiated peer, independently of the input channel.
// A retiring peer must never clear its replacement during a network handoff.
@MainActor final class SkyRoute {
    private static var routes=[UUID:SkyRoute]()
    static var relay=[UUID:UUID]()
    private let device:UUID
    let link:PeerLink
    private let supported:Bool
    private var opened=false
    init(_ device:UUID,link:PeerLink,supported:Bool) {
        self.device=device;self.link=link;self.supported=supported
        Self.routes[device]=self
        open()
    }
    private func open() {
        guard supported,!opened else {return}
        do {try link.openMic();opened=true} catch { /* Retry once on user demand. */ }
    }
    func detach() {
        if Self.routes[device] === self {Self.routes[device]=nil}
    }
    static func current(_ device:UUID, _ link:PeerLink)->Bool {
        routes[device]?.link === link && link.micReady()
    }

    // Only interrupt the delay between attempts. Keep any live video, ICE
    // negotiation and the server's relay policy intact.
    private static var backoff=[UUID:Task<Void,Never>]()
    static func pause(_ device:UUID,for delay:Duration) async throws {
        let timer=Task {try? await Task.sleep(for:delay);return ()}
        backoff[device]=timer
        await withTaskCancellationHandler {await timer.value} onCancel:{timer.cancel()}
        if backoff[device]==timer {backoff[device]=nil}
        try Task.checkCancellation()
    }

    static func wait(_ device:UUID,timeout:Duration = .seconds(13),status:(String)->Void) async throws -> PeerLink {
        let deadline=ContinuousClock.now.advanced(by:timeout)
        var retried:SkyRoute?
        var nudged=false
        var last=""
        while true {
            try Task.checkCancellation()
            let message:String
            if let route=routes[device] {
                guard route.supported else {throw LinkError("Mac 未提供传音功能，请更新 Mac 端")}
                if !route.opened, retried !== route {retried=route;route.open()}
                if route.link.micReady() {return route.link}
                if ContinuousClock.now>=deadline {throw LinkError("传音通道未就绪，请重新连接 Mac")}
                message="已直连，正在连接传音通道"
            } else {
                if !nudged,let timer=backoff[device] {nudged=true;timer.cancel()}
                let relayed=relay[device] != nil
                if ContinuousClock.now>=deadline {
                    throw LinkError(relayed ? "画面正在中转，传音需直连，请切换网络" : "未能直连 Mac，请检查网络后重试")
                }
                message=relayed ? "画面正在中转，正在尝试直连" : "正在直连 Mac"
            }
            if last != message {status(message);last=message}
            try await Task.sleep(for:.milliseconds(80))
        }
    }
}

// A tap can deliver several 20 ms frames at once. Pace bursts without building
// an unbounded backlog. A busy data channel may drop sound, never the whole call.
@MainActor private struct SkySender {
    private var next=ContinuousClock.now
    mutating func send(_ packet:Data, on link:PeerLink) async throws -> Bool {
        if next > .now {try await Task.sleep(until:next,clock:.continuous)}
        try Task.checkCancellation()
        guard link.micReady() else {throw LinkError("音频直连已断开")}
        next=ContinuousClock.now.advanced(by:.milliseconds(14))
        do {
            try link.sendMic(packet)
            return true
        } catch {
            // Only the remote acknowledgement watchdog can infer a stalled
            // stream. Drop stale PCM and resume with fresh sound at real time.
            guard link.micReady() else {throw LinkError("音频直连已断开")}
            next=ContinuousClock.now.advanced(by:.milliseconds(20))
            return false
        }
    }
}

private struct SkyReceipt {
    var last=ContinuousClock.now
    var granted=false
    var heard=false
    var interruption:String {
        if heard {return "传音中断，Mac 已收到部分语音，请核对结果"}
        return granted ? "未收到音频回执，请先核对结果":"Mac 未响应传音请求"
    }
    mutating func confirm(audio:Bool,at now:ContinuousClock.Instant = .now) {
        last=now
        granted=true
        heard = heard || audio
    }
    func expired(at now:ContinuousClock.Instant = .now)->Bool {
        last.duration(to:now) > (granted ? .milliseconds(850):.seconds(2))
    }
}

@MainActor final class SkyTalk:ObservableObject {
    @Published var setup:String?
    static func identity(_ device:UUID)->Data? {
        let name="sky.phone.v1."+device.uuidString
        if let stored=SecureStore.read(Data.self,name),stored.count==32 {return stored}
        let data=SymmetricKey(size:.bits256).withUnsafeBytes{Data($0)}
        do {try SecureStore.save(data,name);return data} catch {return nil}
    }
    func guide(_ reason:String,_ device:UUID?) {
        let number=device.flatMap{Self.identity($0)}.map{SHA256.hash(data:$0).prefix(4).map{String(format:"%02X",$0)}.joined()}
        stop("请检查 Mac 配置")
        setup=reason+"\n\n在 Mac 打开 Sharkode → 设置 → Skydive 实时传音，按提示完成配置。"+(number.map{"\n本机识别码 · "+$0} ?? "")
    }
    @Published var enabled=false
    @Published var status=""
    @Published var active=false
    @Published var power:Float=0
    private var session:Task<Void,Never>?
    private var engine:AVAudioEngine?
    private var token=Data()
    private var peer:PeerLink?
    var connecting:Bool { session != nil && !active }
    private var ownsSession=false
    private var preparation:Task<Void,Never>?
    private var modeID:Data?
    private weak var modeLink:PeerLink?
    func exitMode(){
        stop()
        enabled=false
        guard let id=modeID, let link=modeLink else {return}
        modeID=nil;modeLink=nil
        // The audio channel is short-lived and partly reliable. Repeat the
        // idempotent exit request, never replay audio or target another session.
        Task {
            for _ in 0..<3 where link.micReady() {
                try? link.sendMic(Data([12])+id)
                try? await Task.sleep(for:.milliseconds(80))
            }
        }
    }
    func prepare(_ device:UUID?) {
        stop()
        enabled=true
        modeID=nil;modeLink=nil
        guard let device else {status="请先连接 Mac";return}
        status="正在检查 Skydive"
        var uuid=UUID().uuid
        let id=withUnsafeBytes(of:&uuid){Data($0)}
        preparation=Task {
            do {
                let p=try await SkyRoute.wait(device){status=$0}
                try Task.checkCancellation()
                guard enabled,SkyRoute.current(device,p) else {throw LinkError("直连已切换，请按住重试")}
                status="正在检查 Skydive"
                if let key=Self.identity(device){try? p.sendMic(Data([13])+key)}
                try p.sendMic(Data([10])+id)
                modeID=id;modeLink=p
                let limit=ContinuousClock.now.advanced(by:.seconds(4))
                while ContinuousClock.now<limit {
                    let reply=try await Task.detached {try p.readMic(50)}.value
                    guard !Task.isCancelled,enabled else {return}
                    guard SkyRoute.current(device,p) else {throw LinkError("直连已切换，请按住重试")}
                    guard reply.count==17, Data(reply.dropFirst())==id else {continue}
                    switch reply.first {
                    case 11: status="按住 · Skydive"
                    case 4: guide("这台 iPhone 尚未获得传音授权。",device)
                    case 6: guide("请先在 Mac 的 ChatGPT 中启用 Skydive。",device)
                    case 7: guide("请检查实时音频组件、48 kHz 格式及扬声器。",device)
                    default: continue
                    }
                    return
                }
            } catch let error as LinkError {
                if !Task.isCancelled {status=error.message}
                return
            } catch {}
            if !Task.isCancelled {status="未确认 Skydive 状态，按住再试"}
        }
    }
    func stop(_ message:String=""){
        preparation?.cancel()
        session?.cancel();session=nil
        if let peer {try? peer.sendMic(Data([3])+token)}
        peer=nil;token.removeAll()
        if let engine {engine.inputNode.removeTap(onBus:0);engine.stop();self.engine=nil}
        if ownsSession {try? AVAudioSession.sharedInstance().setActive(false,options:.notifyOthersOnDeactivation);ownsSession=false}
        active=false;status=message;power=0
    }
    func begin(_ device:UUID?){
        guard session==nil,enabled else{return}
        let checking=preparation
        checking?.cancel()
        guard let device else {status="请先连接 Mac";return}
        var uuid=UUID().uuid
        let id=withUnsafeBytes(of:&uuid){Data($0)}
        token=id;status="正在连接麦克风"
        session=Task {
            var receipt=SkyReceipt()
            var stage="麦克风初始化失败"
            do {
                await checking?.value
                let p=try await SkyRoute.wait(device){status=$0}
                try Task.checkCancellation()
                guard token==id,enabled,SkyRoute.current(device,p) else {throw LinkError("直连已切换，请重新按住")}
                status="正在连接麦克风"
                let ok=AVAudioApplication.shared.recordPermission == .granted ? true : await AVAudioApplication.requestRecordPermission()
                try Task.checkCancellation()
                guard ok else {throw LinkError("请允许麦克风权限")}
                guard SkyRoute.current(device,p) else {throw LinkError("直连已切换，请重新按住")}
                let audio=AVAudioSession.sharedInstance()
                try audio.setCategory(.playAndRecord,mode:.measurement,options:[.mixWithOthers,.defaultToSpeaker])
                stage="无法启用手机麦克风"
                try audio.setActive(true);ownsSession=true
                let recorder=AVAudioEngine(), input=recorder.inputNode, fmt=input.outputFormat(forBus:0)
                guard fmt.sampleRate>0,fmt.channelCount>0 else {throw LinkError("麦克风不可用")}
                let (stream,sink)=AsyncStream<Data>.makeStream(bufferingPolicy:.bufferingNewest(4))
                let convert=PhraseAudio(input:fmt){bytes in sink.yield(bytes)}
                input.installTap(onBus:0,bufferSize:960,format:fmt){buffer,_ in _=convert.append(buffer)}
                engine=recorder
                stage="手机录音启动失败"
                try recorder.start()
                try Task.checkCancellation()
                stage="传音请求发送失败"
                peer=p
                if let key=Self.identity(device){try? p.sendMic(Data([13])+key)}
                try p.sendMic(Data([1])+id)
                modeID=id;modeLink=p
                status="等待 Mac 确认"
                receipt=SkyReceipt()
                let listener=Task { @MainActor in
                    while !Task.isCancelled {
                        let packet=try? await Task.detached(operation:{try p.readMic(45)}).value
                        guard !Task.isCancelled,self.token==id else{return}
                        guard let msg=packet else {self.stop(receipt.granted ? receipt.interruption:"直连已断开");return}
                        if msg.count==17,Data(msg.dropFirst())==id {
                            switch msg.first {
                            case 2: receipt.confirm(audio:false);self.status="传音已连接"
                            case 9: receipt.confirm(audio:true);if !self.active { self.active=true;self.status="正在传音" }
                            case 5:self.guide("请检查 Mac 虚拟声卡和扬声器。",device);return
                            case 6:self.guide("请先在 Mac 的 ChatGPT 中启用 Skydive。",device);return
                            case 7:self.guide("请检查音频组件是否为 48 kHz。",device);return
                            default:self.guide("这台 iPhone 尚未获得传音授权。",device);return
                            }
                        }
                        if receipt.expired() || !SkyRoute.current(device,p) {
                            self.stop(receipt.interruption);return
                        }
                    }
                }
                defer {listener.cancel();sink.finish()}
                var pending=Data(),tick=0,sender=SkySender()
                for await b in stream {
                    try Task.checkCancellation()
                    guard SkyRoute.current(device,p) else {throw LinkError("直连已断开")}
                    pending.append(b)
                    if !receipt.granted {pending=Data(pending.suffix(2560));continue}
                    if pending.count>6400 { pending=Data(pending.suffix(6400)) }
                    while pending.count>=640 {
                        let bytes=Data(pending.prefix(640));pending.removeFirst(640)
                        guard try await sender.send(Data([8])+id+bytes,on:p) else {continue}
                        tick+=1
                        if tick%3==0 {power=bytes.withUnsafeBytes{raw in min(1,Float(raw.bindMemory(to:Int16.self).map{abs(Int($0))}.max() ?? 0)/10000)}}
                    }
                }
            } catch {if token==id {stop(receipt.granted ? receipt.interruption : (error as? LinkError)?.message ?? "\(stage)（\((error as NSError).code)）")}}
        }
    }
}
#endif
