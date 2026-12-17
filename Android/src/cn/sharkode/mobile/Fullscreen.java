package cn.sharkode.mobile;

import android.graphics.Color;
import android.os.Build;
import android.view.*;
import android.widget.*;

/** Keep the Surface and the current peer attached while changing the workspace geometry. */
final class Fullscreen {
    private final Main app;
    private FrameLayout overlay;
    private InputDeck keys;
    private View keyboardButton;
    boolean available(){return WindowsPreview.mainDisplay(app.target);}
    private boolean canControl(){return app.inputEnabled&&app.pointerPad&&!app.frame.isEmpty();}
    void updateControls(){
        if(!active())return;
        boolean enabled=canControl();
        keyboardButton.setVisibility(enabled?View.VISIBLE:View.GONE);
        if(!enabled&&keys!=null)toggleKeys();
    }
    private boolean checking;
    private int previousUi;
    Fullscreen(Main app){this.app=app;}
    boolean active(){return overlay!=null;}
    private boolean ready(){
        return available()&&app.watching()&&!app.paused&&!app.frame.isEmpty()&&!app.stage.editing()&&!app.voiceDock.recording();
    }
    void request(){
        if(checking||active())return;
        if(!ready()){Toast.makeText(app,"请等待画面连接，并结束录音或输入",Toast.LENGTH_SHORT).show();return;}
        int run=app.generation;
        HostClient client=app.host;
        checking=true;
        app.network.execute(()->{
            try{
                org.json.JSONObject status=client.post("commerce/status",Main.obj());
                app.main.post(()->{
                    checking=false;
                    if(run!=app.generation||client!=app.host||!ready()||active())return;
                    if(ProBenefits.restricted(status,"FullscreenProOnly")){ProBenefits.show(app,status);return;}
                    enter();
                });
            }catch(Exception e){app.main.post(()->{
                checking=false;
                if(run==app.generation&&!app.paused)app.temporaryNote("无法检查全屏权限，请稍后重试");
            });}
        });
    }
    private void enter(){
        app.sky.stop();app.releaseCommand();
        app.wave.clear();
        overlay=new FrameLayout(app);
        // A single transparent trackpad spans video and letterboxing, including
        // the space around the floating keyboard. Never fall through to absolute taps.
        overlay.addView(new InputDeck.Pad(app,app.windowsHost,(kind,args)->{
            if(canControl())app.gesture(kind,args);
        },true),-1,-1);
        LinearLayout buttons=new LinearLayout(app);
        buttons.setBackground(app.rounded(0xeef9f8f6,24));
        if(app.sky.enabled)buttons.addView(app.sky.floating(),new LinearLayout.LayoutParams(app.dp(48),app.dp(48)));
        keyboardButton=app.iconButton(buttons,"keys","虚拟键盘",this::toggleKeys);
        app.iconButton(buttons,"collapse_view","退出全屏",this::exit);
        FrameLayout.LayoutParams anchor=new FrameLayout.LayoutParams(-2,app.dp(48),Gravity.END|Gravity.BOTTOM);
        anchor.setMargins(app.dp(12),0,app.dp(12),app.dp(12));overlay.addView(buttons,anchor);
        updateControls();
        app.stage.fullscreen(overlay);
        for(int i=0;i<app.root.getChildCount();i++){
            View child=app.root.getChildAt(i);
            if(child!=app.stage)child.setVisibility(View.GONE);
        }
        app.root.setBackgroundColor(Color.BLACK);
        app.display.fullscreen(true);
        Window window=app.getWindow();
        previousUi=window.getDecorView().getSystemUiVisibility();
        if(Build.VERSION.SDK_INT>=30){
            WindowInsetsController bars=window.getInsetsController();
            if(bars!=null){
                bars.setSystemBarsBehavior(WindowInsetsController.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE);
                bars.hide(WindowInsets.Type.systemBars());
            }
        }else window.getDecorView().setSystemUiVisibility(View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY|
            View.SYSTEM_UI_FLAG_FULLSCREEN|View.SYSTEM_UI_FLAG_HIDE_NAVIGATION|
            View.SYSTEM_UI_FLAG_LAYOUT_STABLE|View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN|View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION);
        app.root.requestApplyInsets();
        if(canControl())app.temporaryNote("滑动移动鼠标，轻点左键，双指轻点右键");
    }
    private void toggleKeys(){
        if(keys!=null){app.releaseCommand();overlay.removeView(keys);keys=null;return;}
        if(!canControl())return;
        keys=new InputDeck(app,app.windowsHost,(kind,args)->{if(canControl())app.gesture(kind,args);},false);
        keys.setBackground(app.rounded(0xf2f6f5f2,22));keys.setClickable(true);
        int width=Math.min(overlay.getWidth()-app.dp(16),app.dp(460));
        FrameLayout.LayoutParams params=new FrameLayout.LayoutParams(Math.max(1,width),ViewGroup.LayoutParams.WRAP_CONTENT,Gravity.BOTTOM|Gravity.END);
        params.setMargins(app.dp(8),0,app.dp(8),app.dp(66));overlay.addView(keys,params);
    }
    boolean back(){
        if(!active())return false;
        if(keys!=null)toggleKeys();else exit();
        return true;
    }
    void exit(){
        if(!active())return;
        if(keys!=null)toggleKeys();
        app.stage.fullscreen(null);overlay=null;keyboardButton=null;
        for(int i=0;i<app.root.getChildCount();i++)app.root.getChildAt(i).setVisibility(View.VISIBLE);
        app.root.setBackgroundColor(0xfff8f7f3);
        app.display.fullscreen(false);
        Window window=app.getWindow();
        if(Build.VERSION.SDK_INT>=30){
            WindowInsetsController bars=window.getInsetsController();
            if(bars!=null){
                bars.setSystemBarsBehavior(WindowInsetsController.BEHAVIOR_DEFAULT);
                bars.show(WindowInsets.Type.systemBars());
            }
        }else window.getDecorView().setSystemUiVisibility(previousUi);
        app.root.requestApplyInsets();
    }
}
