package cn.sharkode.mobile;

import android.animation.ValueAnimator;
import android.graphics.*;
import android.os.SystemClock;
import android.view.View;

/** Same three elliptical colour bands as RecordingGlow in Phone/RadioControl.swift. */
final class RecordingHalo extends View {
    private final Main app;
    private final Paint paint=new Paint(Paint.ANTI_ALIAS_FLAG);
    private final RadialGradient[] bands=new RadialGradient[3];
    private static final float[] ORIGIN={.12f,.55f,.89f},DELAY={.8f,1.7f,3.6f},HEIGHT={.80f,.67f,.93f};
    private long start;
    private boolean lit;
    private final Paint edge=new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Path contour=new Path();
    @Override protected void onSizeChanged(int w,int h,int oldW,int oldH){
        contour.rewind();
        if(w<=0||h<=0)return;
        float inset=app.dp(1),r=Math.min(app.dp(34),Math.min(w,h)*.24f);
        contour.moveTo(inset,0);contour.lineTo(inset,h-r);
        contour.quadTo(inset,h-inset,r,h-inset);contour.lineTo(w-r,h-inset);
        contour.quadTo(w-inset,h-inset,w-inset,h-r);contour.lineTo(w-inset,0);
        edge.setStyle(Paint.Style.STROKE);edge.setStrokeWidth(app.dp(2));
        edge.setShader(new LinearGradient(0,0,0,h,new int[]{0x005856d6,0x515856d6,0xa332ade6,0xcdaf52de},
            new float[]{0,.45f,.82f,1},Shader.TileMode.CLAMP));
    }
    RecordingHalo(Main app){
        super(app);this.app=app;int[] tint={0x5856d6,0x32ade6,0xaf52de};
        for(int i=0;i<3;i++)bands[i]=new RadialGradient(0,0,1,new int[]{0x78000000|tint[i],0x33000000|tint[i],tint[i]},new float[]{0,.43f,1},Shader.TileMode.CLAMP);
        setImportantForAccessibility(IMPORTANT_FOR_ACCESSIBILITY_NO);setVisibility(INVISIBLE);
    }
    void active(boolean active){
        boolean enabled=active&&app.getPreferences(0).getBoolean("voiceLight",true);
        if(enabled==lit)return;
        lit=enabled;
        animate().cancel();
        if(!enabled){
            if(getVisibility()==VISIBLE)animate().alpha(0f).setDuration(260).withEndAction(()->{if(!lit)setVisibility(INVISIBLE);}).start();
            return;
        }
        start=SystemClock.uptimeMillis();setAlpha(0f);setVisibility(VISIBLE);
        animate().alpha(1f).setDuration(190).start();invalidate();
    }
    @Override protected void onDraw(Canvas c){
        float t=ValueAnimator.areAnimatorsEnabled()?(SystemClock.uptimeMillis()-start)*.001f:0;
        for(int i=0;i<bands.length;i++){
            float breath=(float)Math.cos(t*1.45+DELAY[i]);
            c.save();c.translate(getWidth()*(ORIGIN[i]+.12f*(float)Math.sin(t*.88+DELAY[i])),getHeight()*(.99f+.05f*breath));
            c.scale(getWidth()*.87f,getHeight()*Math.min(.91f,HEIGHT[i]+breath*.09f+.13f*(app.sky.active?app.sky.power:app.voiceDock.level())));
            paint.setShader(bands[i]);c.drawCircle(0,0,1,paint);c.restore();
        }
        edge.setAlpha((int)Math.min(255,115+40*Math.sin(t*2)+96*(app.sky.active?app.sky.power:app.voiceDock.level())));
        c.drawPath(contour,edge);
        if(ValueAnimator.areAnimatorsEnabled())postInvalidateDelayed(33);
    }
}
