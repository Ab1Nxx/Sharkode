package cn.sharkode.mobile;

import java.util.HashMap;
import java.util.Map;

/** Mirror the server's per-purpose code interval, without storing addresses on disk. */
final class EmailFlow {
    private final Map<String,Long> expires=new HashMap<>();
    synchronized void sent(String key,long now){
        expires.values().removeIf(end->end<=now);
        expires.put(key,now+60000);
    }
    synchronized long remaining(String key,long now){
        long end=expires.getOrDefault(key,0L);
        if(end<=now){expires.remove(key);return 0;}
        return (end-now+999)/1000;
    }
    static String error(int status,String reason,boolean requestCode){
        if(status==429)return requestCode?"验证码请求过于频繁，请稍后再试":"尝试次数过多，请稍后再试";
        if(status==409)return "该邮箱已注册，请返回登录或找回密码";
        if(status==422)return "无法验证该邮箱，请检查邮箱地址和操作类型";
        if(status==403)return "当前账号无法使用此功能，请联系支持";
        if(status==400)return requestCode?"请检查邮箱地址":"请检查邮箱、密码和六位验证码";
        if("email_login_disabled".equals(reason))return "邮箱注册暂未开放，请稍后再试";
        if("mail_unavailable".equals(reason))return "邮件服务暂时不可用，请稍后再试";
        return "暂时无法完成操作，请稍后重试";
    }
}
