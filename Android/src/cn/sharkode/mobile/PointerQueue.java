package cn.sharkode.mobile;

import java.util.ArrayDeque;

/** UI producer and serial input worker. Never hold the monitor during I/O. */
final class PointerQueue {
    static final class Entry {
        final String kind;
        final Object[] args;
        Entry(String kind,Object[] args){this.kind=kind;this.args=args;}
    }
    // Clearing a queue invalidates receipts too, even if a retry keeps the same host and instance.
    private volatile long revision;
    long revision(){return revision;}
    private final ArrayDeque<Entry> pending=new ArrayDeque<>();
    synchronized void add(String kind,Object[] args){
        Entry last=pending.peekLast();
        if(("scrollPixels".equals(kind)||"scroll".equals(kind)) && last!=null && kind.equals(last.kind)
            && args[0].equals(last.args[0]) && args[1].equals(last.args[1])){
            int delta=(Integer)args[2],previous=(Integer)last.args[2];
            int cap=kind.equals("scrollPixels")?12000:10;
            if(Integer.signum(previous)==Integer.signum(delta))delta+=previous;
            last.args[2]=Math.max(-cap,Math.min(cap,delta));
            return;
        }
        if("padRelative".equals(kind) && args.length==3 && last!=null && kind.equals(last.kind)
            && args[0].equals(last.args[0]) && ("move".equals(args[0]) || "dragMove".equals(args[0]) || "wheel".equals(args[0]))) {
            for(int i=1;i<3;i++) last.args[i]=Math.max(-2048,Math.min(2048,((Number)args[i]).doubleValue()+((Number)last.args[i]).doubleValue()));
        }else pending.addLast(new Entry(kind,args));
    }
    synchronized Entry take(){return pending.pollFirst();}
    synchronized void removeLease(String id){
        pending.removeIf(e->"manualKey".equals(e.kind)&&("command.down."+id).equals(e.args[0]) ||
            "manualKey".equals(e.kind)&&("command.keep."+id).equals(e.args[0]));
    }
    synchronized void clear(){revision++;pending.clear();}
}
