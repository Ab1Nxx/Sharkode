package cn.sharkode.mobile;

/** Pixel geometry based on available window space, including split screen. */
final class StageSizing {
    static int sheetWidth(int width,float density,boolean compact){
        int cap=Math.round((compact?480:600)*density);
        return width>=Math.round(600*density)?Math.min(cap,width-Math.round(48*density)):-1;
    }
    static int deckWidth(int width,int height,float density,boolean keys,boolean watching){
        if(!keys)return Math.min(width,Math.round((watching?640:480)*density));
        if(width<Math.round(540*density)||width<=height*1.25f)return width;
        int preferred=Math.round(width*.40f);
        return Math.min(Math.round(width*.48f),Math.min(Math.round(480*density),Math.max(Math.round(320*density),preferred)));
    }
}
