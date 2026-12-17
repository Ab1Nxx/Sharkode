package cn.sharkode.mobile;

import android.os.SystemClock;
import android.text.SpannableString;
import android.text.Spanned;
import android.text.style.ForegroundColorSpan;
import android.text.style.RelativeSizeSpan;
import java.util.UUID;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import org.json.JSONObject;

/** The host owns authorization, local exit and a nine-second expiry. */
final class PrivacyScreen {
    private final Main app;
    private final ExecutorService lane=Executors.newSingleThreadExecutor();
    private String lease;
    private long lastFrame;
    private boolean busy;
    PrivacyScreen(Main app){this.app=app;}
    void frame(){lastFrame=SystemClock.elapsedRealtime();}
    void stop(){lease=null;lastFrame=0;}
    void close(){stop();lane.shutdownNow();}

    private static String exitKey(JSONObject state){
        String key=state.optString("privacyExitKey","");
        return key.matches("Shift[+]Esc|Ctrl[+]Shift[+][A-Z]")?key:"Esc";
    }

    void add(StationSheet dialog,android.widget.LinearLayout group,JSONObject snapshot){
        if(!app.watching()||!snapshot.has("privacyAllowed"))return;
        boolean enabled=snapshot.optBoolean("privacyActive");
        String instance=snapshot.optString("instance");
        HostClient host=app.host;
        android.widget.TextView row=dialog.action(group,enabled?"关闭隐私屏":"开启隐私屏",0xff181818,()->{
            dialog.dismiss();
            if(busy||host!=app.host)return;
            if(!enabled&&(!instance.equalsIgnoreCase(app.instance)||!live())){
                app.temporaryNote("请先打开电脑画面。");return;
            }
            if(enabled){
                lease=null;
                send(host,instance,UUID.randomUUID().toString(),"off");
                return;
            }
            app.task(()->host.post("commerce/status",Main.obj()),status->{
                if(host!=app.host||busy||!live()||!instance.equalsIgnoreCase(app.instance))return;
                if(ProBenefits.restricted(status,"PrivacyProOnly")){ProBenefits.show(app,status);return;}
                lease=UUID.randomUUID().toString();
                send(host,instance,lease,"on");
            });
        });
        String title=row.getText().toString();
        SpannableString text=new SpannableString(title+"    退出键 "+exitKey(snapshot));
        text.setSpan(new ForegroundColorSpan(0xff64646a),title.length(),text.length(),Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
        text.setSpan(new RelativeSizeSpan(0.84f),title.length(),text.length(),Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
        row.setText(text);
        app.rowIcon(row,enabled?"eye":"eye_off",0xff181818);
    }
    private boolean live(){
        return !app.paused&&!app.frame.isEmpty()&&SystemClock.elapsedRealtime()-lastFrame<6000;
    }
    private void send(HostClient host,String instance,String key,String mode){
        boolean off="off".equals(mode);
        busy=!"renew".equals(mode);
        lane.execute(()->{
            String issue=null,shortcut="Esc";
            try{
                JSONObject result=host.handle("remote",Main.obj("privacyScreen",Main.obj("_0",instance,"_1",key,"_2",mode)));
                shortcut=exitKey(result);
                if(!instance.equalsIgnoreCase(result.optString("instance")))issue="电脑共享已变化";
            }catch(Exception e){issue=e.getMessage()==null?"连接中断":e.getMessage();}
            String error=issue,exit=shortcut;
            app.main.post(()->{
                if(!"renew".equals(mode))busy=false;
                if(app.isDestroyed()||host!=app.host||app.paused||(!off&&!key.equals(lease)))return;
                if(error!=null){lease=null;app.temporaryNote("请检查电脑隐私屏状态 · "+error);return;}
                if(off){app.temporaryNote("隐私屏已关闭");return;}
                if("on".equals(mode))app.temporaryNote("隐私屏已开启，电脑端可按 "+exit+" 退出");
                app.main.postDelayed(()->{
                    if(!key.equals(lease))return;
                    if(app.host!=host||!instance.equalsIgnoreCase(app.instance)||!live()){
                        lease=null;
                        if(!app.paused&&app.host==host)app.temporaryNote("隐私屏已停止续期，请确认电脑屏幕状态。");
                        return;
                    }
                    send(host,instance,key,"renew");
                },3000);
            });
        });
    }
}
