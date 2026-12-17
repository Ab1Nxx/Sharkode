import Foundation
import IOKit
import IOKit.pwr_mgt
import IOKit.ps

enum WakeMode: String, CaseIterable, Identifiable {
    case system, ac, always
    var id: Self { self }
    var label: String {
        switch self { case .system: "按系统设置"; case .ac: "仅接电源"; case .always: "始终" }
    }
}

@MainActor final class WakePolicy: ObservableObject {
    @Published var mode: WakeMode {
        didSet { UserDefaults.standard.set(mode.rawValue, forKey: "wakePolicy"); update() }
    }
    @Published private(set) var note = ""
    @Published private(set) var lidStatus: String?
    private func readLidStatus() -> String? {
        let root = IOServiceGetMatchingService(kIOMainPortDefault, IOServiceMatching("IOPMrootDomain"))
        guard root != 0 else { return nil }
        defer { IOObjectRelease(root) }
        func flag(_ name: String) -> Bool? {
            IORegistryEntryCreateCFProperty(root, name as CFString, kCFAllocatorDefault, 0)?.takeRetainedValue() as? Bool
        }
        guard flag(kAppleClamshellStateKey) != nil else { return nil }
        if flag("SleepDisabled") == true { return "当前系统已禁用睡眠" }
        switch flag(kAppleClamshellCausesSleepKey) {
        case true: return "当前系统设置会在合盖时睡眠"
        case false: return "当前系统报告合盖不会触发睡眠"
        case nil: return "系统未提供合盖策略"
        }
    }
    private var assertion: IOPMAssertionID = 0
    private var timer: Timer?
    init() {
        mode = WakeMode(rawValue: UserDefaults.standard.string(forKey: "wakePolicy") ?? "") ?? .system
        update()
        timer = Timer.scheduledTimer(withTimeInterval: 4, repeats: true) { [weak self] _ in
            Task { @MainActor in self?.update() }
        }
    }
    func update() {
        let lid = readLidStatus()
        if lid != lidStatus { lidStatus = lid }
        var plugged = false
        if mode == .ac, let info = IOPSCopyPowerSourcesInfo()?.takeRetainedValue() {
            plugged = (IOPSGetProvidingPowerSourceType(info)?.takeUnretainedValue() as String?) == "AC Power"
        }
        let requested = mode == .always || (mode == .ac && plugged)
        if requested, assertion == 0 {
            let result = IOPMAssertionCreateWithName(kIOPMAssertionTypePreventUserIdleDisplaySleep as CFString,
                                                      IOPMAssertionLevel(kIOPMAssertionLevelOn),
                                                      "Sharkode 远程连接保持唤醒" as CFString, &assertion)
            if result != kIOReturnSuccess { assertion = 0 }
        } else if !requested, assertion != 0 {
            IOPMAssertionRelease(assertion); assertion = 0
        }
        let state = requested ? (assertion != 0 ? "正在防止空闲息屏" : "系统未接受唤醒请求") : (mode == .ac ? "使用电池，遵循系统设置" : "遵循系统息屏设置")
        if note != state { note = state }
    }
    deinit {
        timer?.invalidate()
        if assertion != 0 { IOPMAssertionRelease(assertion) }
    }
}

@MainActor final class DisplayWakeOnView {
    private var lastView = -Double.infinity
    private var activity: IOPMAssertionID = 0
    func viewing() {
        let now = ProcessInfo.processInfo.systemUptime
        defer { lastView = now }
        guard now - lastView > 3 else { return }
        IOPMAssertionDeclareUserActivity("Sharkode remote view" as CFString,
                                         kIOPMUserActiveLocal, &activity)
    }
}
