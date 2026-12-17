package cn.sharkode.mobile;

import android.graphics.*;
import android.graphics.drawable.BitmapDrawable;
import android.view.*;
import android.widget.FrameLayout;
import android.widget.ImageView;

/** Stable video surface. The frame, touch mapping and edge wash share this rectangle. */
final class RemoteViewport extends FrameLayout {
    private final Main app;
    private static final java.util.concurrent.Executor edgeSampler=java.util.concurrent.Executors.newSingleThreadExecutor();
    final RectF image=new RectF();
    private final Matrix matrix=new Matrix();
    private final Paint light=new Paint(Paint.FILTER_BITMAP_FLAG);
    private final Paint veil=new Paint();
    private final RectF bounds=new RectF();
    private float zoom=1, cx=.5f, cy=.5f;
    private boolean manual, copying,full;
    void fullscreen(boolean enabled){
        full=enabled;setClipToOutline(!enabled);
        setBackground(enabled?new android.graphics.drawable.ColorDrawable(Color.BLACK):app.rounded(0xffe8e7e4,10));
        reset();
    }
    private int revision;
    private long sampled;
    private Bitmap sample;
    private final SurfaceView video;
    private final ImageView still;

    RemoteViewport(Main app,SurfaceView video,ImageView still){
        super(app);this.app=app;this.video=video;this.still=still;
        setWillNotDraw(false);setClipToOutline(true);setBackground(app.rounded(0xffe8e7e4,10));
        still.setScaleType(ImageView.ScaleType.FIT_XY);
        for(View v:new View[]{video,still}){
            v.setPivotX(0);v.setPivotY(0);addView(v);
        }
        setOnTouchListener(new ScreenTouch(app));
    }
    void reset(){
        revision++;sample=null;sampled=0;zoom=1;cx=cy=.5f;manual=false;
        light.setShader(null);requestLayout();invalidate();
    }
    void resizing(boolean enabled){manual=enabled;}
    void panZoom(float fromX,float fromY,float x,float y,float ratio){
        if(image.isEmpty())return;
        float current=zoom;
        zoom=Math.min(4,Math.max(1,zoom*ratio));
        cx=(fromX-image.left)/image.width()-(x-getWidth()/2f)/(image.width()*zoom/current);
        cy=(fromY-image.top)/image.height()-(y-getHeight()/2f)/(image.height()*zoom/current);
        fit();
    }
    @Override protected void onMeasure(int ws,int hs){
        int w=MeasureSpec.getSize(ws),h=MeasureSpec.getSize(hs);
        setMeasuredDimension(w,h);
        // A changing viewport must not reallocate the decoder's buffer on each drag event.
        int base=Math.max(1,Math.min(w*2,Math.round(w*(float)app.h/Math.max(1,app.w))));
        int width=MeasureSpec.makeMeasureSpec(w,MeasureSpec.EXACTLY),height=MeasureSpec.makeMeasureSpec(base,MeasureSpec.EXACTLY);
        video.measure(width,height);still.measure(width,height);
    }
    @Override protected void onLayout(boolean changed,int l,int t,int r,int b){
        video.layout(0,0,video.getMeasuredWidth(),video.getMeasuredHeight());
        still.layout(0,0,still.getMeasuredWidth(),still.getMeasuredHeight());
        fit();
    }
    private static float position(float extent,float viewport,float center){
        return extent<=viewport?(viewport-extent)/2:Math.max(viewport-extent,Math.min(0,viewport/2-extent*center));
    }
    void fit(){
        int w=getWidth(),h=getHeight();
        if(w<=0||h<=0||app.w<=0||app.h<=0||video.getWidth()==0)return;
        float scale=(manual?h/(float)app.h:Math.min(w/(float)app.w,h/(float)app.h))*zoom;
        float iw=app.w*scale,ih=app.h*scale;
        float x=position(iw,w,cx),y=position(ih,h,cy);
        cx=(w*.5f-x)/iw;cy=(h*.5f-y)/ih;
        image.set(x,y,x+iw,y+ih);
        for(View v:new View[]{video,still}){
            v.setScaleX(iw/v.getWidth());v.setScaleY(ih/v.getHeight());
            v.setTranslationX(x);v.setTranslationY(y);
        }
        // Crop the separate video layer in its local coordinate system while zooming.
        if(x<0||y<0){
            float sx=video.getWidth()/iw,sy=video.getHeight()/ih;
            video.setClipBounds(new Rect(Math.max(0,Math.round(-x*sx)),Math.max(0,Math.round(-y*sy)),
                    Math.min(video.getWidth(),Math.round((w-x)*sx)),Math.min(video.getHeight(),Math.round((h-y)*sy))));
        }else video.setClipBounds(null);
        float gap=Math.max(x,y);
        if(gap>1){
            boolean side=x>y;
            float span=side?w:h,edge=Math.min(.49f,gap/span);
            veil.setShader(new LinearGradient(0,0,side?w:0,side?0:h,
                new int[]{0xdaf8f7f3,0x35f8f7f3,0x35f8f7f3,0xdaf8f7f3},
                new float[]{0,edge,1-edge,1},Shader.TileMode.CLAMP));
            refresh();
        }
        invalidate();
    }
    void refresh(){
        if(full||image.isEmpty()||Math.max(image.left,image.top)<=1||copying||!isAttachedToWindow())return;
        long now=android.os.SystemClock.uptimeMillis();
        if(sample!=null&&now-sampled<220)return;
        sampled=now;
        if(still.getVisibility()==VISIBLE&&still.getDrawable() instanceof BitmapDrawable){
            Bitmap original=((BitmapDrawable)still.getDrawable()).getBitmap();
            if(original!=null&&!original.isRecycled())use(Bitmap.createScaledBitmap(original,18,12,true));
            return;
        }
        Surface source=app.surface;
        if(source==null||!source.isValid())return;
        int epoch=revision;
        copying=true;
        // Surface readback can wait for a GPU fence. Never stall UI input for the edge tint.
        edgeSampler.execute(()->{
            Bitmap dst=Bitmap.createBitmap(24,16,Bitmap.Config.ARGB_8888);
            try{
                PixelCopy.request(source,dst,result->{
                    copying=false;
                    if(result==PixelCopy.SUCCESS&&revision==epoch&&isAttachedToWindow()&&app.surface==source)use(dst);
                },app.main);
            }catch(IllegalArgumentException ignored){app.main.post(()->copying=false);}
        });
    }
    private void use(Bitmap b){
        // A small separable blur keeps the extension independent of screen resolution.
        int w=b.getWidth(),h=b.getHeight();int[] pixels=new int[w*h],out=new int[w*h];
        b.getPixels(pixels,0,w,0,0,w,h);
        for(int pass=0;pass<4;pass++){
            int step=pass%2==0?1:w;
            for(int i=0;i<pixels.length;i++){
                int pos=step==1?i%w:i/w;
                int a=pixels[pos==0?i:i-step],m=pixels[i],z=pixels[pos==(step==1?w:h)-1?i:i+step];
                out[i]=0xff000000|(((a&0xff00ff)+(z&0xff00ff)+2*(m&0xff00ff))>>2&0xff00ff)
                    |(((a&0xff00)+(z&0xff00)+2*(m&0xff00))>>2&0xff00);
            }
            int[] tmp=pixels;pixels=out;out=tmp;
        }
        sample=Bitmap.createBitmap(pixels,w,h,Bitmap.Config.ARGB_8888);
        light.setShader(new BitmapShader(sample,Shader.TileMode.CLAMP,Shader.TileMode.CLAMP));
        invalidate();
    }
    @Override protected void onDraw(Canvas c){
        super.onDraw(c);
        if(full||sample==null||Math.max(image.left,image.top)<=1)return;
        bounds.set(0,0,sample.getWidth(),sample.getHeight());
        matrix.setRectToRect(bounds,image,Matrix.ScaleToFit.FILL);
        light.getShader().setLocalMatrix(matrix);
        c.drawPaint(light);c.drawPaint(veil);
    }
}
