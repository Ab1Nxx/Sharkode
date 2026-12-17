package cn.sharkode.mobile;

import android.os.SystemClock;
import android.view.*;
import android.widget.*;
import java.io.IOException;
import java.util.concurrent.*;
import static cn.sharkode.mobile.SkyWire.*;

/** The UI owns mode/press lifetimes; a serial worker is the sole mic-channel reader. */
final class SkyTalk {
    private final Main app;
    private final ExecutorService worker=Executors.newSingleThreadExecutor();
    private volatile int ticket;
    private peer.Link modeLink;
    private byte[] modeID;
    private View held;
    private SkyPad dock,orb;
    boolean enabled,mac,active;
    String status="";
    float power;
    SkyTalk(Main app){this.app=app;}
    boolean available(){return mac&&Main.isDisplay(app.target)&&app.watching();}
    private boolean valid(){return enabled&&available()&&!app.paused&&!app.frame.isEmpty()&&app.inputEnabled;}
    void observe(String platform){
        if(!platform.isEmpty()&&mac!="macos".equals(platform)){
            mac="macos".equals(platform);
            app.stage.requestLayout();
        }
        if(enabled&&!available()){reset();app.dock();}
        else if(held!=null&&!valid())stop();
    }
    private boolean checking;
    void toggle(View star){
        if(enabled){
            app.wave.clear();exit();app.dock();app.stage.glyphs();return;
        }
        if(!available()||app.voiceDock.recording()||app.stage.editing())return;
        int epoch=app.generation;
        if(checking||app.host==null)return;
        HostClient client=app.host;
        checking=true;
        app.network.execute(()->{
            try{
                org.json.JSONObject policy=client.post("commerce/status",Main.obj());
                app.main.post(()->{
                    checking=false;
                    if(epoch!=app.generation||client!=app.host||!star.isShown()||app.paused||!available()||enabled||app.voiceDock.recording()||app.stage.editing())return;
                    if(ProBenefits.restricted(policy,"SkydiveProOnly")){ProBenefits.show(app,policy);return;}
                    confirm(star,epoch);
                });
            }catch(Exception e){app.main.post(()->{
                checking=false;
                if(epoch==app.generation&&!app.paused)app.temporaryNote("无法检查 Skydive 权限，请稍后重试");
            });}
        });
    }
    private void confirm(View star,int epoch){
        StationSheet.confirm(app,"开启 Skydive？","按住说话，松手停麦。Mac 会临时切换输入，其他用麦应用也能听到。","开启实时传音",false,
            ()->star.postDelayed(()->{
                if(epoch!=app.generation||!star.isShown()||app.paused||!available())return;
                app.wave.star(star,()->{
                    if(epoch!=app.generation||app.paused||!available()||app.voiceDock.recording())return;
                    enabled=true;app.keyboard=false;app.dock();app.stage.glyphs();prepare();
                });
            },300),null);
    }
    void mount(LinearLayout parent){
        dock=new SkyPad(app,this,false);
        LinearLayout.LayoutParams lp=new LinearLayout.LayoutParams(-1,app.dp(app.getResources().getConfiguration().orientation==2?50:64));
        lp.setMargins(app.dp(8),app.dp(7),app.dp(8),app.dp(8));parent.addView(dock,lp);
    }
    View floating(){orb=new SkyPad(app,this,true);return orb;}
    private void update(String text,boolean live,float level){
        status=text;power=level;
        if(active!=live){active=live;app.stage.recording(live);}
        if(dock!=null)dock.refresh();
        if(orb!=null){
            boolean changed=!text.equals(orb.getContentDescription());
            orb.refresh();
            if(changed&&orb.isShown()&&!live&&!text.isEmpty())app.temporaryNote(text);
        }
    }
    void stop(){
        if(!enabled)return;
        ++ticket;
        held=null;
        update("",false,0);
    }
    void release(View pad){if(held==pad)stop();}
    void reset(){
        stop();enabled=false;mac=false;dock=orb=null;
        modeID=null;modeLink=null;
    }
    void close(){reset();worker.shutdown();}
    private void exit(){
        byte[] id=modeID;peer.Link link=modeLink;
        reset();mac=true;
        if(link!=null&&id!=null)worker.execute(()->{
            for(int n=0;n<3&&link.micReady();n++){
                try{link.sendMic(packet(EXIT,id));}catch(Exception ignored){}
                SystemClock.sleep(80);
            }
        });
    }
    private void guide(int t,int code,String label){
        app.main.post(()->{
            if(t!=ticket||app.paused||app.isDestroyed())return;
            stop();update("请检查 Mac 配置",false,0);
            StationSheet.confirm(app,"配置 Skydive",SkyWire.guide(code)+"\n\n在 Mac 打开 Sharkode → 设置 → Skydive 实时传音，按提示完成配置。\n本机识别码 · "+label,
                "重新检测",false,()->{if(enabled)prepare();},null);
        });
    }
    private void post(int t,String message,boolean live,float level){
        app.main.post(()->{if(ticket==t)update(message,live,level);});
    }
    private void prepare(){
        stop();update("正在检查 Skydive",false,0);
        start(false);
    }
    void press(View pad){
        if(held!=null||!valid()){if(enabled&&!valid())app.temporaryNote("请先连接 Mac 并允许控制输入");return;}
        if(!app.microphone()){update("允许麦克风后请重新按住",false,0);return;}
        stop();held=pad;app.haptic(pad,HapticFeedbackConstants.VIRTUAL_KEY);
        update("正在连接麦克风",false,0);
        start(true);
    }
    private void start(boolean talk){
        int t=++ticket;
        HostClient host=app.host;
        String device=host.deviceId();
        worker.execute(()->{
            try{
                peer.Link found=null;
                for(int n=0;n<30&&ticket==t;n++){
                    found=app.direct.microphone(host);
                    if(found!=null&&found.micReady())break;
                    SystemClock.sleep(60);
                }
                if(ticket!=t)return;
                if(found==null||!found.micReady())throw new IOException("请确认已直连并更新 Mac 端");
                peer.Link link=found;
                byte[] key=identity(app,device),id=random(16);
                String label=label(key);
                if(t!=ticket)return;
                if(link!=app.direct.microphone(host))throw new IOException("传音直连已切换，请重试");
                link.sendMic(packet(IDENTIFY,key));
                app.main.post(()->{if(t==ticket){modeLink=link;modeID=id;}});
                if(!talk){
                    link.sendMic(packet(PREPARE,id));
                    long until=SystemClock.elapsedRealtime()+4000;
                    while(t==ticket&&link==app.direct.microphone(host)&&SystemClock.elapsedRealtime()<until){
                        int code=reply(link.readMic(45),id);
                        if(code==READY){post(t,"按住 · Skydive",false,0);return;}
                        if(code>=4&&code<=7){guide(t,code,label);return;}
                    }
                    post(t,"未确认 Skydive 状态，按住再试",false,0);
                    return;
                }
                try(Source mic=new Microphone()){
                    stream(link,id,new Listener(){
                        public boolean current(){return ticket==t&&link==app.direct.microphone(host);}
                        public void status(String text,boolean live,float level){post(t,text,live,level);}
                        public void denied(int code){guide(t,code,label);}
                    },mic);
                }
                post(t,"传音已停止",false,0);
            }catch(Exception e){
                String text=e instanceof IOException?e.getMessage():"无法连接传音，请检查麦克风权限与 Mac 配置";
                app.main.post(()->{if(ticket==t){stop();update(text,false,0);}});
            }
        });
    }
}
