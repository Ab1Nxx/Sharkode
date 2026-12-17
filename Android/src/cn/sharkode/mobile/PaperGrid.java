package cn.sharkode.mobile;

import android.graphics.*;
import android.view.View;

/** One physical pixel per line, with the same 3.5-point spacing and fade as PreviewGrid. */
final class PaperGrid extends View {
    private final Paint ink=new Paint();
    private final Path lines=new Path();
    PaperGrid(Main app){super(app);setImportantForAccessibility(IMPORTANT_FOR_ACCESSIBILITY_NO);ink.setStyle(Paint.Style.STROKE);ink.setStrokeWidth(1);}
    @Override protected void onSizeChanged(int w,int h,int oldW,int oldH){
        super.onSizeChanged(w,h,oldW,oldH);if(w<1||h<1)return;
        float density=getResources().getDisplayMetrics().density,step=3.5f*density,margin=0;
        lines.rewind();
        for(float x=margin+step/2;x<w-margin;x+=step){float col=(int)x+.5f;lines.moveTo(col,0);lines.lineTo(col,h);}
        for(float y=step/2;y<h;y+=step){float row=(int)y+.5f;lines.moveTo(margin,row);lines.lineTo(w-margin,row);}
        ink.setShader(new LinearGradient(0,0,0,76*density,new int[]{0,0x04000000,0x0b000000},new float[]{0,.25f,1},Shader.TileMode.CLAMP));
    }
    @Override protected void onDraw(Canvas c){c.drawPath(lines,ink);}
}
