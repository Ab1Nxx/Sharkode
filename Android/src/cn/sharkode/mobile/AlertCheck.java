package cn.sharkode.mobile;

import android.app.*;
import android.content.*;
import android.net.Uri;
import android.os.*;
import android.provider.Settings;
import android.widget.*;
import java.util.Locale;

final class AlertCheck {
    private static final int TEST=7108;
    static boolean channelEnabled(Context c){
        NotificationChannel channel=c.getSystemService(NotificationManager.class).getNotificationChannel(TaskAlerts.CHANNEL);
        return channel==null||channel.getImportance()!=NotificationManager.IMPORTANCE_NONE;
    }
    private static String tip(){
        String brand=(Build.MANUFACTURER+" "+Build.BRAND).toLowerCase(Locale.ROOT);
        if(brand.matches(".*(xiaomi|redmi|poco).*"))return "小米 / Redmi 可在自启动管理中允许 Sharkode 后台自启动，并检查应用省电策略。";
        if(brand.matches(".*(huawei|honor).*"))return "华为 / 荣耀可在应用启动管理中找到 Sharkode，改为手动管理，允许自启动和后台活动。";
        if(brand.matches(".*(oppo|realme|oneplus).*"))return "OPPO / 一加 / realme 可在应用耗电管理中允许后台活动，并检查自启动管理。";
        if(brand.matches(".*(vivo|iqoo).*"))return "vivo / iQOO 可在后台耗电管理中允许后台运行，并检查自启动权限。";
        if(brand.contains("samsung"))return "三星可在后台使用限制中确认 Sharkode 未被设为深度休眠应用。";
        return "如提醒延迟，请在应用信息的电池设置中检查后台用量限制和自启动选项。";
    }
    private static void open(Main app,Intent intent){
        try{app.startActivity(intent);}
        catch(RuntimeException ex){
            try{app.startActivity(new Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS,Uri.parse("package:"+app.getPackageName())));}
            catch(RuntimeException e){Toast.makeText(app,"请在系统设置中查找 Sharkode",Toast.LENGTH_LONG).show();}
        }
    }
    static void show(Main app){
        NotificationManager nm=app.getSystemService(NotificationManager.class);
        TaskAlerts.channels(nm);
        StationSheet sheet=new StationSheet(app,"锁屏与任务提醒");
        LinearLayout group=sheet.group();
        String pkg=app.getPackageName();
        TextView permission=sheet.action(group,"通知权限",0xff171719,()->open(app,new Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).putExtra(Settings.EXTRA_APP_PACKAGE,pkg)));
        TextView channel=sheet.action(group,"AI 任务提醒",0xff171719,()->open(app,new Intent(Settings.ACTION_CHANNEL_NOTIFICATION_SETTINGS).putExtra(Settings.EXTRA_APP_PACKAGE,pkg).putExtra(Settings.EXTRA_CHANNEL_ID,TaskAlerts.CHANNEL)));
        TextView background=sheet.action(group,"后台运行",0xff171719,()->open(app,new Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS,Uri.parse("package:"+pkg))));
        TextView power=sheet.action(group,"电池优化",0xff171719,()->open(app,new Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS)));
        Switch awake=sheet.toggle(group,"锁屏加强接收（最长 1 小时，更耗电）",TaskAlerts.prefs(app).getBoolean("watch.awake",false));
        awake.setOnCheckedChangeListener((v,on)->{
            TaskAlerts.prefs(app).edit().putBoolean("watch.awake",on).apply();
            TaskAlerts.resume(app);
        });
        TextView sync=app.text("",14);
        sheet.body.addView(sync);
        Switch privacy=sheet.toggle(group,"隐藏新通知中的任务名称",TaskAlerts.prefs(app).getBoolean("watch.private",false));
        privacy.setOnCheckedChangeListener((v,checked)->TaskAlerts.prefs(app).edit().putBoolean("watch.private",checked).apply());
        TextView lock=sheet.action(group,"锁屏显示",0xff171719,()->open(app,new Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).putExtra(Settings.EXTRA_APP_PACKAGE,pkg)));
        TextView hint=app.text("请在系统通知设置中允许锁屏显示。"+tip()+"\n\n在支持的 AI 窗口点铃铛开启任务提醒。强行停止应用后，请重新打开。",14);
        hint.setGravity(android.view.Gravity.START);hint.setPadding(app.dp(12),0,app.dp(12),app.dp(14));sheet.body.addView(hint);
        TextView test=sheet.action(sheet.group(),"发送测试通知（10 秒后）",0xff1476d9,()->{});
        TextView status=app.text("点击后请锁屏。测试只检查本机通知显示，不验证电脑连接。",14);
        sheet.body.addView(status);
        long[] scheduled={0};
        Runnable refresh=()->{
            SharedPreferences prefs=TaskAlerts.prefs(app);
            java.util.Set<String> devices=prefs.getStringSet(TaskAlerts.ACTIVE,java.util.Collections.emptySet());
            long oldest=Long.MAX_VALUE;
            for(String id:devices)oldest=Math.min(oldest,prefs.getLong("watch.sync."+id,0));
            sync.setText(devices.isEmpty()?"暂无关注中的电脑":oldest==0?"正在等待服务器响应":"后台接收 · 各电脑上次成功同步距今最长 "+Math.max(0,(System.currentTimeMillis()-oldest)/1000)+" 秒");
            boolean allowed=TaskAlerts.permission(app),enabled=channelEnabled(app);
            NotificationChannel task=nm.getNotificationChannel(TaskAlerts.CHANNEL);
            int level=task==null?NotificationManager.IMPORTANCE_NONE:task.getImportance();
            boolean secret=task!=null&&task.getLockscreenVisibility()==Notification.VISIBILITY_SECRET;
            lock.setText("锁屏显示    "+(secret?"通道已隐藏":!allowed||!enabled?"通知未开启":"由系统设置决定"));
            permission.setText("通知权限    "+(allowed?"已开启":"未开启，点此设置"));
            channel.setText("AI 任务提醒    "+(!enabled?"已关闭":level<NotificationManager.IMPORTANCE_DEFAULT?"静默":"已开启"));
            background.setText("后台运行    "+(app.getSystemService(ActivityManager.class).isBackgroundRestricted()?"受限，点此设置":"系统未限制"));
            power.setText("电池优化    "+(app.getSystemService(PowerManager.class).isIgnoringBatteryOptimizations(pkg)?"已豁免":"由系统管理"));
            test.setEnabled(allowed&&enabled&&scheduled[0]<=SystemClock.uptimeMillis());test.setAlpha(allowed&&enabled?1f:.45f);
        };
        test.setOnClickListener(v->{
            status.setText("请现在锁屏，10 秒后发送本机测试通知。");
            Handler h=new Handler(Looper.getMainLooper());
            scheduled[0]=SystemClock.uptimeMillis()+10000;
            // Keep the CPU awake only during the explicitly requested test, never the display.
            PowerManager.WakeLock lease=app.getSystemService(PowerManager.class)
                .newWakeLock(PowerManager.PARTIAL_WAKE_LOCK,"Sharkode:NotificationTest");
            lease.setReferenceCounted(false);
            try{lease.acquire(12000);}catch(SecurityException ignored){}
            h.postAtTime(()->{
                try{
                if(app.isDestroyed()||app.email.isEmpty())return;
                if(!TaskAlerts.permission(app)||!channelEnabled(app)){
                    status.setText("测试未发送，请开启通知权限和 AI 任务提醒通道。");
                    refresh.run();return;
                }
                PendingIntent click=PendingIntent.getActivity(app,TEST,new Intent(app,Main.class).addFlags(Intent.FLAG_ACTIVITY_CLEAR_TOP|Intent.FLAG_ACTIVITY_SINGLE_TOP),PendingIntent.FLAG_IMMUTABLE);
                nm.notify("test",TEST,TaskAlerts.alert(app,TaskAlerts.CHANNEL,"Sharkode 测试通知","这是本机发送的 AI 任务提醒测试",click)
                    .setCategory(Notification.CATEGORY_EVENT).setAutoCancel(true).setTimeoutAfter(120000).build());
                status.setText("已请求系统显示通知。如未看到，请检查勿扰模式和锁屏显示设置。");
                }finally{if(lease.isHeld())lease.release();}
            },sheet,scheduled[0]);
            test.setEnabled(false);test.postDelayed(refresh,10050);
        });
        app.refreshAlertCheck=refresh;
        sheet.setOnDismissListener(d->{if(app.refreshAlertCheck==refresh)app.refreshAlertCheck=null;});
        refresh.run();sheet.show();
    }
}
