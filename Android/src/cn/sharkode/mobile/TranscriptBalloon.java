package cn.sharkode.mobile;

import android.graphics.*;
import android.view.*;
import android.widget.*;

/** Sizing and outline mirror TranscriptBalloon in RadioControl.swift. */
final class TranscriptBalloon extends FrameLayout {
    private final Main app;
    private final TextView text;
    private final ScrollView scroll;
    private final ImageButton clear;
    private final Paint paint=new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Path outline=new Path();
    private int gutter;
    TranscriptBalloon(Main app,Runnable edit,Runnable discard){
        super(app);this.app=app;
        setWillNotDraw(false);setVisibility(GONE);setTransitionName("voice.transcript");
        text=app.text("",16);text.setGravity(Gravity.START);text.setLineSpacing(app.dp(2),1);
        text.setOnClickListener(v->edit.run());
        scroll=new ScrollView(app);scroll.setVerticalScrollBarEnabled(false);scroll.addView(text,-1,-2);addView(scroll);
        clear=new ImageButton(app);clear.setImageResource(app.drawableId("clear_small"));
        clear.setScaleType(ImageView.ScaleType.FIT_CENTER);clear.setPadding(app.dp(14),app.dp(14),app.dp(14),app.dp(14));
        clear.setContentDescription("清除草稿");clear.setBackground(StationSheet.chip(app,0,22));
        clear.setOnClickListener(v->discard.run());addView(clear,app.dp(44),app.dp(44));
        setOnClickListener(v->edit.run());
    }
    void show(String value,boolean canClear){
        if(value.isEmpty()){setVisibility(GONE);return;}
        clear.setVisibility(canClear?VISIBLE:GONE);
        gutter=app.dp(canClear?44:17);
        text.setText(value);
        if(getVisibility()!=VISIBLE){
            setVisibility(VISIBLE);
            if(android.animation.ValueAnimator.areAnimatorsEnabled()){
                setScaleX(.72f);setScaleY(.72f);setTranslationY(app.dp(14));setAlpha(0);
                animate().scaleX(1).scaleY(1).translationY(0).alpha(1).setDuration(300)
                    .setInterpolator(new android.view.animation.OvershootInterpolator(.7f)).start();
            }
        }
        requestLayout();invalidate();
    }
    @Override protected void onMeasure(int ws,int hs){
        int max=Math.min(app.dp(360),Math.max(app.dp(80),MeasureSpec.getSize(ws)-app.dp(32)));
        int width=Math.min(max,Math.max(app.dp(108),(int)Math.ceil(android.text.Layout.getDesiredWidth(text.getText(),text.getPaint()))+app.dp(18)+gutter));
        int limit=Math.min(app.dp(getResources().getConfiguration().orientation==2?70:155),Math.max(app.dp(20),MeasureSpec.getSize(hs)-app.dp(33)));
        scroll.measure(MeasureSpec.makeMeasureSpec(Math.max(1,width-app.dp(18)-gutter),MeasureSpec.EXACTLY),MeasureSpec.makeMeasureSpec(limit,MeasureSpec.AT_MOST));
        int size=MeasureSpec.makeMeasureSpec(app.dp(44),MeasureSpec.EXACTLY);
        clear.measure(size,size);
        setMeasuredDimension(width,Math.max(app.dp(51),scroll.getMeasuredHeight()+app.dp(33)));
    }
    @Override protected void onLayout(boolean changed,int l,int t,int r,int b){
        int w=r-l,h=b-t,x=app.dp(18),y=app.dp(13),n=app.dp(44);
        scroll.layout(x,y,w-gutter,y+scroll.getMeasuredHeight());
        scroll.scrollTo(0,Math.max(0,text.getHeight()-scroll.getHeight()));
        clear.layout(w-n,0,w,n);
        setPivotX(w*.45f);setPivotY(h);
        float dp=getResources().getDisplayMetrics().density;
        float a=w/dp-1,z=h/dp-8,m=a*.45f,k=Math.min(21,z/2);
        outline.rewind();outline.moveTo(k,0);outline.lineTo(a-k,0);outline.quadTo(a,0,a,k);
        outline.lineTo(a,z-k);outline.quadTo(a,z,a-k,z);outline.lineTo(m+11,z);
        outline.cubicTo(m+5,z,m+1,z+7,m-2,z+7);outline.cubicTo(m-6,z+7,m-5,z,m-12,z);
        outline.lineTo(k,z);outline.quadTo(0,z,0,z-k);outline.lineTo(0,k);outline.quadTo(0,0,k,0);
        outline.close();Matrix matrix=new Matrix();matrix.setScale(dp,dp);matrix.postTranslate(dp*.5f,dp*.5f);outline.transform(matrix);
    }
    @Override protected void onDraw(Canvas c){
        paint.setStyle(Paint.Style.FILL);paint.setColor(0xf5f8f7f3);
        paint.setShadowLayer(app.dp(7),0,app.dp(3),0x19171717);c.drawPath(outline,paint);paint.clearShadowLayer();
        paint.setStyle(Paint.Style.STROKE);paint.setStrokeWidth(.7f*getResources().getDisplayMetrics().density);
        paint.setColor(0x38181818);c.drawPath(outline,paint);
        if(clear.getVisibility()==VISIBLE){
            float x=getWidth()-app.dp(22),y=app.dp(22),r=app.dp(11.5f);
            paint.setColor(0x26181818);c.drawCircle(x,y,r,paint);
            paint.setStyle(Paint.Style.FILL);paint.setColor(0x10181818);c.drawCircle(x,y,r,paint);
        }
    }
}
