package cn.sharkode.mobile;

/** Matches VideoDeliveryClock on Apple. The host and viewer have unrelated
 * monotonic clocks. A long pause with no movement is not itself a backlog. */
final class VideoDeliveryClock {
    private long baseArrival, lateSince, nextRefresh;
    private double baseCapture, previous = Double.NaN;
    private boolean late;

    void reset() {
        previous = Double.NaN;
        late = false;
    }

    // Video worker only. Require sustained accumulation during live playback.
    // Keep the cooldown across selections on this link. Never refresh for a
    // single late picture, an idle tail or a batch arriving in one burst.
    boolean refreshBacklog(int frames,long firstUs,long lastUs,long nowUs){
        if(frames<6 || lastUs-firstUs<160_000 || nowUs-lastUs>80_000 ||
                nowUs<lastUs || nowUs<nextRefresh)return false;
        nextRefresh=nowUs+2_000_000;
        return true;
    }

    boolean behind(double capture, long arrivalUs) {
        if (!Double.isFinite(capture)) {
            reset();
            return false;
        }
        double extra = (arrivalUs-baseArrival)/1e6 - (capture-baseCapture);
        if (!(capture>previous) || arrivalUs<baseArrival || extra<=0 ||
                (late && arrivalUs-lateSince>=3_000_000) ||
                (!late && extra<0.120 && arrivalUs-baseArrival>=10_000_000)) {
            baseCapture=capture;
            baseArrival=arrivalUs;
            late=false;
        } else if (extra>=0.120) {
            if (!late) lateSince=arrivalUs;
            late=true;
        } else if (extra<0.040) {
            late=false;
        }
        previous=capture;
        return late;
    }
}
