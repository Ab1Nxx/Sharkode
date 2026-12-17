package cn.sharkode.mobile;

import android.view.*;
import android.widget.*;
import android.graphics.*;
import android.graphics.drawable.Drawable;
import android.os.SystemClock;
import java.io.InputStream;

// The system splash and this transition share the same 128 dp fin silhouette.
final class BrandArrival extends View {
    private final Drawable fin;
    private final Bitmap word;
    private final Paint ink=new Paint(Paint.ANTI_ALIAS_FLAG|Paint.FILTER_BITMAP_FLAG);
    private final Path wake=new Path();
    private final RectF dest=new RectF();
    private final View header;
    private final float dp;
    private long start;
    private BrandArrival(Main app,Bitmap image){
        super(app);
        fin=app.getDrawable(app.drawableId("brand_fin"));
        word=image;
        header=((ViewGroup)app.root.getChildAt(0)).getChildAt(0);
        dp=getResources().getDisplayMetrics().density;
        setImportantForAccessibility(IMPORTANT_FOR_ACCESSIBILITY_NO);
        setClickable(true);
        setOnClickListener(v->finish());
    }
    static void show(Main app){
        if(app.isFinishing()||app.isDestroyed())return;
        try(InputStream stream=app.getAssets().open("wordmark.png")){
            Bitmap word=BitmapFactory.decodeStream(stream);
            if(word!=null)app.addContentView(new BrandArrival(app,word),new FrameLayout.LayoutParams(-1,-1));
        }catch(java.io.IOException ignored){}
    }
    private void finish(){if(getParent() instanceof ViewGroup)((ViewGroup)getParent()).removeView(this);}
    private static float smooth(float x){
        x=Math.max(0,Math.min(1,x));return x*x*(3-2*x);
    }
    private final int[] loc=new int[2];
    @Override protected void onDraw(Canvas c){
        long now=SystemClock.uptimeMillis();
        if(start==0)start=now;
        float t=(now-start)/1000f;
        if(t>=.94f||!header.isAttachedToWindow()){post(this::finish);return;}
        float reveal=smooth(t/.41f),travel=smooth((t-.38f)/.54f);
        int w=getWidth(),h=getHeight();
        c.drawColor(Color.argb(Math.round(255*(1-smooth((t-.52f)/.4f))),248,247,243));
        header.getLocationInWindow(loc);
        float scale=Math.min(1,w/(330*dp));
        float size=128+(48*scale-128)*reveal;
        float x=w*.5f-94*scale*dp*reveal;
        x+=(loc[0]+header.getWidth()/2f-x)*travel;
        float y=h*.5f+(loc[1]+header.getHeight()/2f-h*.5f)*travel;
        size+=(29-size)*travel;
        ink.setStyle(Paint.Style.STROKE);
        ink.setStrokeWidth(.7f*dp);
        for(int j=0;j<5;j++){
            float phase=smooth((t-j*.034f)/.76f);
            float base=h*.5f+(20+phase*48+j*5)*dp;
            float span=w*(.07f+.57f*phase);
            ink.setColor(Color.argb((int)(45*Math.sin(Math.PI*phase)),40,77,91));
            wake.reset();wake.moveTo(w*.5f-span,base);
            wake.cubicTo(w*.5f,base+span*.18f,w*.5f,base-span*.18f,w*.5f+span,base);
            c.drawPath(wake,ink);
        }
        float alpha=1-smooth((t-.77f)/.16f);
        c.save(); c.translate(x,y);c.scale(dp,dp);
        c.save();c.scale(size/128,size/128);fin.setBounds(-64,-64,64,64);fin.setAlpha((int)(255*alpha));fin.draw(c);c.restore();
        View wordmark=((ViewGroup)header.getParent()).getChildAt(2);
        float width=169*scale+(wordmark.getWidth()/dp-169*scale)*travel;
        float left=size/2+6;
        float height=width*word.getHeight()/word.getWidth();
        dest.set(left,-height/2,left+width,height/2);
        ink.setStyle(Paint.Style.FILL);ink.setAlpha((int)(255*alpha*smooth((t-.14f)/.27f)));
        c.drawBitmap(word,null,dest,ink);c.restore();
        postInvalidateOnAnimation();
    }
}
