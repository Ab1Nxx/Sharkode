package cn.sharkode.mobile;

import android.content.*;
import android.content.pm.*;
import android.net.Uri;
import android.provider.Settings;
import java.io.*;
import java.net.*;
import java.util.Arrays;
import java.util.function.Consumer;

final class ApkUpdate {
    private static void verify(Context app,File apk,int target)throws IOException,PackageManager.NameNotFoundException{
        PackageManager pm=app.getPackageManager();
        PackageInfo current=pm.getPackageInfo(app.getPackageName(),PackageManager.GET_SIGNING_CERTIFICATES);
        PackageInfo next=pm.getPackageArchiveInfo(apk.getAbsolutePath(),PackageManager.GET_SIGNING_CERTIFICATES);
        if(next==null||!current.packageName.equals(next.packageName)||next.getLongVersionCode()!=target
                ||target<=current.getLongVersionCode()||next.signingInfo==null||current.signingInfo==null
                ||!Arrays.equals(current.signingInfo.getApkContentsSigners(),next.signingInfo.getApkContentsSigners()))
            throw new IOException("安装包校验失败");
    }
    static synchronized void prepare(Context app,String url,int local,int target,Consumer<String> status)throws Exception{
        File ready=UpdateProvider.file(app,target);
        File[] previous=app.getCacheDir().listFiles((dir,name)->name.matches("update-[0-9]{1,8}\\.apk"));
        if(previous!=null)for(File file:previous)if(!file.equals(ready))file.delete();
        if(ready.exists()){
            try{verify(app,ready,target);return;}catch(Exception invalid){ready.delete();}
        }
        File temp=File.createTempFile("patch-",".apk",app.getCacheDir());
        try{
            try{
                status.accept("正在下载增量包…");
                fetch(app,url+".from-"+local+".delta",temp,true);
                status.accept("正在校验更新…");
                verify(app,temp,target);
            }catch(Exception unavailable){
                if(Thread.currentThread().isInterrupted())throw unavailable;
                status.accept("正在下载完整安装包…");
                fetch(app,url,temp,false);
                status.accept("正在校验更新…");
                verify(app,temp,target);
            }
            if(!temp.renameTo(ready))throw new IOException();
        }finally{temp.delete();}
    }
    private static void fetch(Context app,String url,File temp,boolean patch)throws Exception{
        HttpURLConnection c=(HttpURLConnection)new URL(url).openConnection();
        try{
            c.setInstanceFollowRedirects(false);c.setConnectTimeout(8000);c.setReadTimeout(20000);
            if(c.getResponseCode()!=200||c.getContentLengthLong()>ApkDelta.LIMIT)throw new IOException();
            try(InputStream in=c.getInputStream()){
                if(patch){ApkDelta.apply(new File(app.getApplicationInfo().sourceDir),in,temp);return;}
                try(OutputStream out=new FileOutputStream(temp)){
                    byte[] buf=new byte[65536];int size=0;
                    for(int n;(n=in.read(buf))!=-1;){
                        if(Thread.currentThread().isInterrupted()||(size+=n)>ApkDelta.LIMIT)throw new IOException();
                        out.write(buf,0,n);
                    }
                }
            }
        }finally{c.disconnect();}
    }
    static void install(Main app,int target){
        app.startActivity(new Intent(Intent.ACTION_VIEW).setDataAndType(UpdateProvider.uri(target),
            "application/vnd.android.package-archive").addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION));
    }
    static void authorize(Main app){
        app.startActivity(new Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,Uri.parse("package:"+app.getPackageName())));
    }
}
