package cn.sharkode.mobile;

import android.app.ActivityManager;
import android.app.ApplicationExitInfo;
import android.content.Context;
import android.content.SharedPreferences;
import android.os.Build;
import java.util.Date;

// Keep only one local trace. Never store exceptions' messages, request data or account identifiers.
final class ExitReport {
    private static boolean installed;
    static synchronized void install(Context context,String version){
        if(installed)return;
        Thread.UncaughtExceptionHandler previous=Thread.getDefaultUncaughtExceptionHandler();
        if(previous==null)return;
        SharedPreferences prefs=TaskAlerts.prefs(context.getApplicationContext());
        installed=true;
        Thread.setDefaultUncaughtExceptionHandler((thread,exception)->{
            try{
                StringBuilder trace=new StringBuilder(version);
                Throwable cause=exception;
                for(int n=0;n<4&&cause!=null;n++,cause=cause.getCause()){
                    trace.append("\n").append(cause.getClass().getName());
                    for(StackTraceElement e:cause.getStackTrace()){
                        String name=e.getClassName();
                        if(name.startsWith("cn.sharkode.mobile.")&&trace.length()<950)
                            trace.append("\n").append(name.substring("cn.sharkode.mobile.".length())).append(".").append(e.getMethodName()).append(":").append(e.getLineNumber());
                    }
                }
                prefs.edit().putLong("exit.time",System.currentTimeMillis()).putString("exit.stack",trace.toString()).commit();
            }finally{previous.uncaughtException(thread,exception);}
        });
    }
    static String read(Context context){
        SharedPreferences p=TaskAlerts.prefs(context);
        long at=p.getLong("exit.time",0);
        String detail=p.getString("exit.stack","");
        if(Build.VERSION.SDK_INT>=30)try{
            for(ApplicationExitInfo info:context.getSystemService(ActivityManager.class).getHistoricalProcessExitReasons(null,0,10)){
                int r=info.getReason();
                if(r!=ApplicationExitInfo.REASON_CRASH&&r!=ApplicationExitInfo.REASON_CRASH_NATIVE&&
                    r!=ApplicationExitInfo.REASON_ANR&&r!=ApplicationExitInfo.REASON_LOW_MEMORY)continue;
                if(info.getTimestamp()>at+5000){
                    at=info.getTimestamp();detail=r==ApplicationExitInfo.REASON_CRASH_NATIVE?"原生崩溃":r==ApplicationExitInfo.REASON_ANR?"应用无响应":r==ApplicationExitInfo.REASON_LOW_MEMORY?"内存不足":"应用崩溃";
                }
                break;
            }
        }catch(RuntimeException ignored){}
        if(at==0||System.currentTimeMillis()-at>7L*86400000)return "";
        return "Android "+Build.VERSION.RELEASE+" · "+Build.MODEL+" · "+new Date(at)+"\n"+detail;
    }
}
