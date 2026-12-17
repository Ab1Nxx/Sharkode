package cn.sharkode.mobile;

import java.io.*;
import java.security.MessageDigest;

/** SKD1: old/new SHA-256, target size, then literal (+) and source-copy (-) records. */
final class ApkDelta {
    static final int LIMIT=96*1024*1024;
    static void apply(File source,InputStream patch,File target)throws Exception{
        DataInputStream in=new DataInputStream(new BufferedInputStream(patch));
        if(in.readInt()!=0x534b4431)throw new IOException("patch format");
        byte[] before=new byte[32],after=new byte[32],buf=new byte[65536];
        in.readFully(before);in.readFully(after);
        int remaining=in.readInt();
        if(remaining<1||remaining>LIMIT)throw new IOException("patch size");
        MessageDigest sha=MessageDigest.getInstance("SHA-256");
        try(RandomAccessFile old=new RandomAccessFile(source,"r")){
            for(int n;(n=old.read(buf))!=-1;)sha.update(buf,0,n);
            if(!MessageDigest.isEqual(before,sha.digest()))throw new IOException("base digest");
            try(OutputStream out=new BufferedOutputStream(new FileOutputStream(target))){
                int records=0;
                while(remaining>0){
                    int op=in.readInt();
                    if(op==0||op>remaining||op< -remaining||++records>65536)throw new IOException("record size");
                    if(op<0)old.seek(in.readInt());
                    int count=Math.abs(op);
                    remaining-=count;
                    while(count>0){
                        int n=Math.min(count,buf.length);
                        if(op<0)old.readFully(buf,0,n);else in.readFully(buf,0,n);
                        sha.update(buf,0,n);out.write(buf,0,n);count-=n;
                    }
                }
                if(in.read()!=-1||!MessageDigest.isEqual(after,sha.digest()))throw new IOException("target digest");
            }
        }
    }
}
