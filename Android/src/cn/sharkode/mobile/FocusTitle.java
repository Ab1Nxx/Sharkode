package cn.sharkode.mobile;

import android.animation.ValueAnimator;
import android.graphics.*;
import android.os.Build;
import android.view.Gravity;
import android.view.View;
import android.widget.*;

/** Native rendering of the moving focus brackets in HomeFocusTitle. */
final class FocusTitle extends LinearLayout {
    private final ImageView[] words=new ImageView[6];
    private final RectF focus=new RectF(),from=new RectF(),to=new RectF();
    private final Paint ink=new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Main app;
    private int current;
    private ValueAnimator move;
    private final Runnable advance=this::advance;

    FocusTitle(Main app){
        super(app);this.app=app;setOrientation(VERTICAL);setClipChildren(false);setClipToPadding(false);
        String[][] lines={{"ai","keep"},{"working"},{"you","keep","moving"}};
        int index=0;
        for(String[] line:lines){
            LinearLayout row=new LinearLayout(app);row.setGravity(Gravity.START);row.setClipChildren(false);addView(row);
            for(String word:line){
                ImageView label=new ImageView(app);
                label.setImageResource(app.drawableId("focus_"+word));label.setScaleType(ImageView.ScaleType.FIT_XY);
                label.setImportantForAccessibility(IMPORTANT_FOR_ACCESSIBILITY_NO);row.addView(label);words[index++]=label;
            }
        }
        setImportantForAccessibility(IMPORTANT_FOR_ACCESSIBILITY_YES);setContentDescription("AI keep working, you keep moving.");
        ink.setColor(0xff78876b);ink.setStrokeWidth(Math.max(1,app.dp(1)));
    }
    @Override protected void onMeasure(int w,int h){
        int available=MeasureSpec.getSize(w);
        float scale=Math.min(48f/43,app.getResources().getConfiguration().fontScale);
        int last=words[3].getDrawable().getIntrinsicWidth()+words[4].getDrawable().getIntrinsicWidth()+words[5].getDrawable().getIntrinsicWidth()+app.dp(14);
        if(available>0)scale=Math.min(scale,available/(float)last);
        for(int i=0;i<words.length;i++){
            LinearLayout.LayoutParams lp=(LinearLayout.LayoutParams)words[i].getLayoutParams();
            lp.width=Math.round(words[i].getDrawable().getIntrinsicWidth()*scale);lp.height=Math.round(app.dp(50)*scale);
            lp.rightMargin=i==0||i==3||i==4?Math.round(app.dp(7)*scale):0;
        }
        super.onMeasure(w,h);
    }
    void bounds(int i,RectF out){
        View v=words[i];android.graphics.Rect box=new android.graphics.Rect(0,0,v.getWidth(),v.getHeight());
        offsetDescendantRectToMyCoords(v,box);out.set(box);out.inset(-app.dp(2),app.dp(2));
    }
    private void highlight(int i,float clarity){
        words[i].setAlpha(.7f+.3f*clarity);
        if(Build.VERSION.SDK_INT>=31){
            float radius=1.8f*getResources().getDisplayMetrics().density*(1-clarity);
            words[i].setRenderEffect(radius<.1f?null:RenderEffect.createBlurEffect(radius,radius,Shader.TileMode.CLAMP));
        }
    }
    protected void onLayout(boolean changed,int l,int t,int r,int b){
        super.onLayout(changed,l,t,r,b);if(move==null)bounds(current,focus);
    }
    @Override protected void onAttachedToWindow(){
        super.onAttachedToWindow();if(!ValueAnimator.areAnimatorsEnabled())return;
        for(int i=0;i<words.length;i++)highlight(i,i==current?1:0);
        postDelayed(advance,2000);
    }
    private void advance(){
        if(!isShown()||!hasWindowFocus()){postDelayed(advance,350);return;}
        int prior=current;current=(current+1)%words.length;from.set(focus);bounds(current,to);
        move=ValueAnimator.ofFloat(0,1);move.setDuration(460);
        move.addUpdateListener(a->{float k=(Float)a.getAnimatedValue();
            focus.set(from.left+(to.left-from.left)*k,from.top+(to.top-from.top)*k,from.right+(to.right-from.right)*k,from.bottom+(to.bottom-from.bottom)*k);
            highlight(prior,1-k);highlight(current,k);invalidate();
        });move.start();postDelayed(advance,2000);
    }
    @Override protected void dispatchDraw(Canvas c){super.dispatchDraw(c);if(!ValueAnimator.areAnimatorsEnabled())return;
        float n=app.dp(5);for(int x:new int[]{-1,1})for(int y:new int[]{-1,1}){
            float a=x<0?focus.left:focus.right,b=y<0?focus.top:focus.bottom;
            c.drawLine(a,b,a-x*n,b,ink);c.drawLine(a,b,a,b-y*n,ink);
        }
    }
    @Override protected void onDetachedFromWindow(){removeCallbacks(advance);if(move!=null){move.cancel();move=null;}super.onDetachedFromWindow();}
}
