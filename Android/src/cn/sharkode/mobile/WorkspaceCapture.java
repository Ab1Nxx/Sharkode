package cn.sharkode.mobile;

import android.graphics.*;
import android.view.*;

/** The decoder has its own layer. Fill just the transparent video hole in a sheet or wave snapshot. */
final class WorkspaceCapture {
    static void copy(Main app,Rect region,Bitmap dest,PixelCopy.OnPixelCopyFinishedListener done){
        Surface source=app.surface;
        RemoteViewport viewport=app.display;
        int epoch=app.generation;
        PixelCopy.request(app.getWindow(),new Rect(region),dest,result->{
            if(result!=PixelCopy.SUCCESS||source==null||source!=app.surface||!source.isValid()
                    ||viewport!=app.display||epoch!=app.generation||!viewport.isShown()
                    ||app.still.getVisibility()==View.VISIBLE||viewport.image.isEmpty()){
                done.onPixelCopyFinished(result);return;
            }
            int[] xy=new int[2];viewport.getLocationInWindow(xy);
            RectF video=new RectF(viewport.image);
            video.offset(xy[0]-region.left,xy[1]-region.top);
            float sx=dest.getWidth()/(float)region.width(),sy=dest.getHeight()/(float)region.height();
            video.set(video.left*sx,video.top*sy,video.right*sx,video.bottom*sy);
            Bitmap sample=Bitmap.createBitmap(Math.max(1,Math.min(dest.getWidth(),Math.round(video.width()))),
                    Math.max(1,Math.min(dest.getHeight(),Math.round(video.height()))),Bitmap.Config.ARGB_8888);
            try{
                PixelCopy.request(source,sample,code->{
                    if(code==PixelCopy.SUCCESS&&source==app.surface&&epoch==app.generation){
                        Paint paint=new Paint(Paint.FILTER_BITMAP_FLAG);
                        paint.setXfermode(new PorterDuffXfermode(PorterDuff.Mode.DST_OVER));
                        new Canvas(dest).drawBitmap(sample,null,video,paint);
                    }else code=PixelCopy.ERROR_SOURCE_NO_DATA;
                    sample.recycle();
                    done.onPixelCopyFinished(code);
                },app.main);
            }catch(IllegalArgumentException e){done.onPixelCopyFinished(PixelCopy.ERROR_SOURCE_INVALID);}
        },app.main);
    }
}
