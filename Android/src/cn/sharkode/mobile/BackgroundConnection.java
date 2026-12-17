package cn.sharkode.mobile;

import android.content.SharedPreferences;

enum BackgroundConnection {
    NOW(0,"立即断开"), HALF(30,"30 秒后"), MINUTE(60,"1 分钟后"),
    THREE(180,"3 分钟后"), FIVE(300,"5 分钟后");

    static final String KEY="backgroundConnectionSeconds";
    final int seconds;
    final String title;
    BackgroundConnection(int seconds,String title){this.seconds=seconds;this.title=title;}
    static BackgroundConnection selected(SharedPreferences prefs){
        int value=prefs.getInt(KEY,MINUTE.seconds);
        for(BackgroundConnection choice:values())if(choice.seconds==value)return choice;
        return MINUTE;
    }
}
