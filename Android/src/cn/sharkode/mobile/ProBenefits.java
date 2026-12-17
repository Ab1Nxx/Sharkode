package cn.sharkode.mobile;

import android.graphics.Typeface;
import android.view.*;
import android.widget.*;
import org.json.JSONObject;

/** The server remains authoritative; this sheet explains the same policy before an action. */
final class ProBenefits {
    static final String[] TASKS={"input","approval","completed","failure"};
    static boolean active(JSONObject s){return s.optLong("Until")>System.currentTimeMillis()/1000;}
    static boolean restricted(JSONObject s,String key){
        return !active(s)&&s.optBoolean(key,!"PrivacyProOnly".equals(key)&&!"SkydiveProOnly".equals(key)&&s.optBoolean("Enforced"));
    }
    static String uploadSummary(JSONObject s){
        if(restricted(s,"FileUploadProOnly"))return "Pro 专享";
        int daily=s.optInt("FileUploadDaily",-1);
        return daily>0?"今日剩余 "+s.optInt("FileUploadRemaining",daily)+"/"+daily+" 次":"不限次数";
    }
    static boolean allTasksLocked(JSONObject s){
        if(active(s))return false;
        JSONObject caps=s.optJSONObject("TaskDaily");
        if(caps==null)return restricted(s,"TaskRemindersProOnly");
        for(String key:TASKS)if(caps.optInt(key,-1)!=0)return false;
        return true;
    }
    static String taskSummary(JSONObject s){
        if(active(s))return "不限窗口";
        JSONObject daily=s.optJSONObject("TaskDaily");
        if(daily==null)return restricted(s,"TaskRemindersProOnly")?"Pro 专享":"不限窗口";
        int free=0,unlimited=0;
        for(String key:TASKS){
            int cap=daily.optInt(key,-1);
            if(cap!=0)free++;
            if(cap<0)unlimited++;
        }
        return free==0?"Pro 专享":unlimited==TASKS.length?"不限窗口":free<TASKS.length?"部分可用":"每日限次";
    }
    static void show(Main app,JSONObject status){
        StationSheet sheet=new StationSheet(app,"Pro 会员");
        sheet.hideHeader();
        sheet.body.setPadding(app.dp(6),app.dp(31),app.dp(6),app.dp(14));
        row(app,sheet,"bell","AI 任务提醒","关注不限数量的窗口，在锁屏查看提问、审批和回复完成提醒。");
        if(status.optBoolean("FullscreenProOnly"))row(app,sheet,"expand_view","全屏查看","放大远程画面，用触摸板和悬浮键盘操作。");
        if(status.optBoolean("SkydiveProOnly"))row(app,sheet,"sky_sparkles","Skydive 实时传音","按住说话，将手机麦克风的声音实时传到 Mac。");
        row(app,sheet,"paperclip","文件上传","把手机里的文件发到电脑上的对话，不限次数。");
        row(app,sheet,"voice_wave","语音指令","按住说话，确认后发送，不限每日次数。");
        row(app,sheet,"monitor","绑定设备","连接多台 Mac 或 Windows 电脑，不限绑定数量。");
        boolean group=status.optBoolean("GroupAvailable"),support=status.optBoolean("SupportAvailable",true);
        if(group&&support)row(app,sheet,"support","会员服务","普通 Pro 可加入会员群，永久 Pro 可联系专属客服。");
        else if(group)row(app,sheet,"support","Pro 会员群","普通 Pro 可在会员页查看入群方式。");
        else if(support)row(app,sheet,"support","永久 Pro 专属客服","仅永久 Pro 可在会员页查看专属客服联系方式。");
        TextView button=app.button(sheet.body,"查看 Pro 会员",()->{sheet.dismiss();MembershipCard.open(app);});
        LinearLayout.LayoutParams lp=new LinearLayout.LayoutParams(-1,-2);lp.topMargin=app.dp(6);
        button.setLayoutParams(lp);button.setMinHeight(app.dp(52));button.setTypeface(Typeface.DEFAULT_BOLD);
        button.setTextColor(-1);button.setBackground(StationSheet.chip(app,0xff101010,28));
        sheet.show();
    }
    private static void row(Main app,StationSheet sheet,String icon,String title,String detail){
        LinearLayout line=app.row(sheet.body);
        line.setGravity(Gravity.CENTER_VERTICAL);line.setPadding(0,0,0,app.dp(18));
        ImageView mark=new ImageView(app);mark.setImageResource(app.drawableId(icon));mark.setColorFilter(0xff161616);
        line.addView(mark,app.dp(24),app.dp(24));
        LinearLayout copy=app.column();copy.setPadding(app.dp(18),0,0,0);
        line.addView(copy,new LinearLayout.LayoutParams(0,-2,1));
        TextView name=app.text(title,15);name.setTypeface(Typeface.DEFAULT_BOLD);name.setGravity(Gravity.START);copy.addView(name);
        TextView hint=app.text(detail,13);hint.setTextColor(0xff616164);hint.setGravity(Gravity.START);
        hint.setPadding(0,app.dp(3),0,0);copy.addView(hint);
    }
}
