import ActivityKit
import UserNotifications
import Foundation

@MainActor enum DeliveryActivity {
    static func show(language: String, computer: String, window: String, issue:(String)->Void) async {
        guard ActivityAuthorizationInfo().areActivitiesEnabled else { issue("实时活动已关闭，可在系统设置中开启。"); return }
        for old in Activity<StationActivity>.activities where old.content.state.watchedCount == nil { await old.end(nil, dismissalPolicy: .immediate) }
        let date = Date()
        let content = ActivityContent(state: StationActivity.ContentState(delivered: date), staleDate: date.addingTimeInterval(60))
        let receipt: Activity<StationActivity>
        do { receipt = try Activity.request(attributes: StationActivity(language: language, computer: computer, window: window), content:content) } catch { issue("系统未能展示实时活动。"); return }
        issue("")
        // The lock-screen entry represents a dated receipt even if iOS suspends the app.
        try? await Task.sleep(for: .seconds(20))
        await receipt.end(content, dismissalPolicy: .after(date.addingTimeInterval(60)))
    }
}

// Keep only server-confirmed watches. A command receipt has its own short
// lifetime and must never end the longer-lived watch activity.
@MainActor enum WatchIsland {
    private struct Item:Codable, Equatable {
        let device, task, source:String
    }
    private static var owner:String?
    private static var entries:[Item]=[]
    private static var names:[String:String]=[:]
    private static var language=""
    private static var enabled=false
    private static var revision=0
    private static var rendering:Task<Void,Never>?
    private static var tokenObserver:Task<Void,Never>?
    private static var registration:Task<Void,Never>?
    private static var accountSession:CloudAccount?
    #if DEBUG
    private static var diagnostics:Task<Void,Never>?
    private static func trace(_ line:String) {
        let file=URL.cachesDirectory.appending(path:"IslandState.log")
        let prior=(try? String(contentsOf:file,encoding:.utf8)) ?? ""
        try? (String(prior.suffix(1600))+"\n"+String(Int(Date().timeIntervalSince1970))+" "+line)
            .write(to:file,atomically:true,encoding:.utf8)
    }
    #endif

    // ActivityKit tokens are per activity and can rotate while it is running.
    private static func observe(_ activity:Activity<StationActivity>) {
        tokenObserver?.cancel()
        registration?.cancel()
        #if DEBUG
        diagnostics?.cancel()
        diagnostics=Task {
            for await item in activity.contentUpdates {
                guard !Task.isCancelled else{return}
                trace("content "+(item.state.eventKind ?? "none"))
            }
        }
        #endif
        tokenObserver=Task {
            var latest: Data?
            if let token=activity.pushToken {
                latest=token
                register(activity, token)
            }
            for await token in activity.pushTokenUpdates {
                guard !Task.isCancelled else {return}
                if token != latest {
                    latest=token
                    register(activity,token)
                }
            }
        }
    }

    private static func register(_ activity:Activity<StationActivity>,_ token:Data) {
        guard let user=accountSession,enabled,!entries.isEmpty else{return}
        let snapshot=entries
        let live=token.map{String(format:"%02x",$0)}.joined()
        let start=activity.content.state.delivered.timeIntervalSinceReferenceDate
        registration?.cancel()
        registration=Task {
            var pending=snapshot
            for delay in [0,2,8,30] {
                if delay>0 {do {try await Task.sleep(for:.seconds(delay))}catch{return}}
                let alert=WatchNotifications.registration.token
                guard !alert.isEmpty else{continue}
                let island:[String:Any]=["liveToken":live,"count":snapshot.count,"started":start]
                let fields:[String:Any]=["token":alert,"environment":WatchNotifications.environment,"island":island]
                guard let data=try? JSONSerialization.data(withJSONObject:fields) else{return}
                var retry:[Item]=[]
                for item in pending {
                    guard !Task.isCancelled,activity.activityState == .active else{return}
                    do { _=try await user.post("watch/"+item.device+"/"+item.task+"/island",data:data,timeout:6) }
                    catch {retry.append(item)}
                }
                if retry.isEmpty {return}
                pending=retry
            }
            if !Task.isCancelled {NSLog("Island registration pending for %d windows",pending.count)}
        }
    }

    static func received(device:String,task:String,kind:String,id:String,source:String) async {
        guard enabled, let item=entries.first(where:{$0.device==device && $0.task==task}),
              let activity=Activity<StationActivity>.activities.first(where:{$0.content.state.watchedCount != nil && $0.activityState == .active}) else{return}
        var state=activity.content.state
        guard state.eventID != id else{return}
        state.eventKind=kind
        state.eventID=id
        state.eventSource=source.isEmpty ? item.source : source
        await activity.update(ActivityContent(state:state,staleDate:nil))
    }

    static func record(_ account:String,_ device:String,_ task:String,_ source:String,_ active:Bool) {
        guard account==owner else{return}
        let item=Item(device:device,task:task,source:String(source.prefix(40)))
        var next=entries.filter{$0.device != device || $0.task != task}
        if active {next.append(item)}
        guard entries != next else{if active {render()};return}
        entries=next
        save()
        render()
    }

    private static func save() {
        if let owner {try? SecureStore.save(entries,"island/"+owner)}
    }

    static func sync(_ model:PhoneModel,enabled:Bool,language:String) async {
        let account=model.historyAccount
        #if DEBUG
        for a in Activity<StationActivity>.activities {
            trace("sync "+(a.content.state.eventKind ?? "none")+" count "+String(a.content.state.watchedCount ?? 0))
        }
        #endif
        if account != owner {
            owner=account
            entries=account.flatMap{SecureStore.read([Item].self,"island/"+$0)} ?? []
        }
        accountSession=model.account
        self.enabled=enabled
        self.language=language
        names=[:]
        for pc in model.computers {names[pc.id.lowercased()]=pc.displayName}
        entries.removeAll{names[$0.device]==nil}
        save()
        render()
        guard enabled,let user=model.account else{return}
        // An alert can arrive while the system throttles the separate live
        // update. Recover only notifications for a currently watched task.
        let delivered=await UNUserNotificationCenter.current().deliveredNotifications()
        guard !Task.isCancelled,owner==account else{return}
        if let activity=Activity<StationActivity>.activities.first(where:{$0.content.state.watchedCount != nil}),
           activity.content.state.eventID == nil {
            for notice in delivered.sorted(by:{$0.date>$1.date}) where notice.date >= activity.content.state.delivered {
                let info=notice.request.content.userInfo
                guard let device=info["device"] as? String,let task=info["task"] as? String,
                      let kind=info["kind"] as? String,let id=info["eventID"] as? String,
                      entries.contains(where:{$0.device==device && $0.task==task}) else{continue}
                await received(device:device,task:task,kind:kind,id:id,source:info["source"] as? String ?? "")
                break
            }
        }
        while !Task.isCancelled {
            let start=revision
            var inactive:[Item]=[]
            for item in entries {
                guard !Task.isCancelled,owner==account,start==revision else{break}
                if let data=try? await user.post("watch/"+item.device+"/"+item.task+"/status",data:Data("{}".utf8)),
                   let flags=try? JSONDecoder().decode([String:Bool].self,from:data),flags["active"]==false {
                    inactive.append(item)
                }
            }
            guard !Task.isCancelled,owner==account else{return}
            if start==revision && !inactive.isEmpty {
                entries.removeAll{inactive.contains($0)}
                save()
                render()
            }
            do {try await Task.sleep(for:.seconds(90))} catch {return}
        }
    }

    private static func render() {
        revision += 1
        rendering?.cancel()
        registration?.cancel()
        tokenObserver?.cancel()
        rendering=Task {
            let watches=Activity<StationActivity>.activities.filter{$0.content.state.watchedCount != nil}
            let visible=enabled && !entries.isEmpty && ActivityAuthorizationInfo().areActivitiesEnabled
            let current=watches.first{ $0.attributes.supportsUpdates == true && $0.attributes.language==language && $0.activityState == .active }
            for old in watches where !visible || old.id != current?.id {
                await old.end(nil,dismissalPolicy:.immediate)
            }
            guard visible,!Task.isCancelled else{return}
            var apps:[String]=[], devices:[String]=[]
            for item in entries.reversed() {
                if !item.source.isEmpty,!apps.contains(item.source) {apps.append(item.source)}
                if let name=names[item.device],!devices.contains(name) {devices.append(name)}
            }
            let previous=current?.content.state
            let keepEvent=previous?.watchedCount==entries.count && previous?.eventID != nil
            let state=StationActivity.ContentState(delivered:previous?.delivered ?? Date(),
                watchedCount:entries.count,sources:apps.prefix(3).joined(separator:" · "),
                devices:String(devices.joined(separator:" · ").prefix(64)), polished:previous?.polished,
                eventKind:keepEvent ? previous?.eventKind : nil,eventID:keepEvent ? previous?.eventID : nil,
                eventSource:keepEvent ? previous?.eventSource : nil)
            let content=ActivityContent(state:state,staleDate:nil)
            if let current {
                if current.content.state != state {await current.update(content)}
                if !Task.isCancelled {observe(current)}
            } else {
                do {
                    let activity=try Activity.request(attributes:StationActivity(supportsUpdates:true,language:language,computer:"",window:""),content:content,pushType:.token)
                    observe(activity)
                }
                catch { NSLog("Watch activity unavailable: %@",error.localizedDescription) }
            }
        }
    }
}
