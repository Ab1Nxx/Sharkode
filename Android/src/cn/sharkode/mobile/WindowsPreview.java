package cn.sharkode.mobile;

/** Windows supports pushed video on the peer, but request/reply uses screen or window. */
final class WindowsPreview {
    private boolean windows,peer,stillOnly;
    void observe(String platform,boolean supportsPeer){
        if(platform.isEmpty())return;
        windows="windows".equals(platform);
        peer=supportsPeer;
    }
    boolean windows(){return windows;}
    boolean canConnect(){return windows&&peer;}
    boolean usePush(boolean advertised){return advertised&&!stillOnly;}
    boolean retryStill(boolean wasPushing){
        if(!canConnect()||!wasPushing||stillOnly)return false;
        stillOnly=true;
        return true;
    }
    static boolean mainDisplay(String target){
        return "desktop".equals(target)||"$main-display".equals(target);
    }
    boolean missingTarget(String target,String reason){
        if(!windows||mainDisplay(target)||reason==null)return false;
        return reason.contains("目标窗口已关闭或最小化")||reason.contains("显示器已断开")||
               reason.equals("无效窗口")||reason.equals("窗口标识无效。");
    }
}
