package cn.sharkode.mobile;

import android.animation.ValueAnimator;
import android.graphics.*;
import android.view.*;
import android.webkit.*;
import android.widget.FrameLayout;

/** Render the same bundled, offline scene as SharkWater. */
final class OceanPane extends FrameLayout {
    private final WebView web;
    private boolean ready,paused,disposed,videoPriority;
    private final Paint fade=new Paint();
    private final boolean fishOnly;
    OceanPane(Main app){
        super(app);
        fishOnly=app.watching();
        setImportantForAccessibility(IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS);
        web=new WebView(app);
        web.setBackgroundColor(fishOnly?Color.TRANSPARENT:0xfff8f7f3);
        web.setFocusable(false);
        web.setVerticalScrollBarEnabled(false);
        web.setHorizontalScrollBarEnabled(false);
        WebSettings settings=web.getSettings();
        settings.setAllowFileAccess(false);
        settings.setAllowContentAccess(false);
        settings.setBlockNetworkLoads(true);
        settings.setJavaScriptEnabled(true);
        addView(web,-1,-1);
        web.setWebViewClient(new WebViewClient(){
            @Override public boolean shouldOverrideUrlLoading(WebView w,WebResourceRequest request){return true;}
            @Override public void onPageFinished(WebView w,String url){ready=true;sync();}
        });
        web.loadUrl("file:///android_asset/ocean.html?adaptive"+(fishOnly?"#fish-only":""));
    }
    private void sync(){
        if(disposed||!ready)return;
        boolean run=!paused&&!videoPriority&&isShown();
        if(run)web.onResume();
        web.evaluateJavascript("window.oceanState && window.oceanState("+run+","+ValueAnimator.areAnimatorsEnabled()+",'')",null);
        if(!run)web.onPause();
    }
    @Override public void onVisibilityAggregated(boolean visible){super.onVisibilityAggregated(visible);sync();}
    @Override public boolean dispatchTouchEvent(MotionEvent e){return false;}
    void prioritizeVideo(boolean enabled){
        if(videoPriority==enabled)return;
        videoPriority=enabled;sync();
    }
    void onPause(){paused=true;sync();}
    void onResume(){paused=false;sync();}
    void setFrosted(boolean value){setAlpha(value?.42f:1f);}
    @Override protected void onSizeChanged(int w,int h,int oldW,int oldH){
        if(fishOnly||w<1||h<1)return;
        int[] colors={0xfff8f7f3,0x00f8f7f3,0x00f8f7f3,0xfff8f7f3};
        float side=Math.min(.1f,32*getResources().getDisplayMetrics().density/w);
        fade.setShader(new ComposeShader(
            new LinearGradient(0,0,0,h,colors,new float[]{0,.07f,.82f,1},Shader.TileMode.CLAMP),
            new LinearGradient(0,0,w,0,colors,new float[]{0,side,1-side,1},Shader.TileMode.CLAMP),PorterDuff.Mode.SRC_OVER));
    }
    @Override protected void dispatchDraw(Canvas canvas){
        super.dispatchDraw(canvas);
        if(!fishOnly)canvas.drawRect(0,0,getWidth(),getHeight(),fade);
    }
    @Override protected void onDetachedFromWindow(){
        super.onDetachedFromWindow();
        disposed=true;removeView(web);web.destroy();
    }
}
