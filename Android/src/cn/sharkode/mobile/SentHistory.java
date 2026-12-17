package cn.sharkode.mobile;

import android.view.Gravity;
import android.view.View;
import android.widget.*;
import org.json.*;

final class SentHistory {
    static void append(Main app,String owner,String id,String body,String device,String window)throws Exception{
        String slot="history/"+owner;
        JSONObject data=Session.read(app,slot);
        if(data==null)data=new JSONObject();
        if(!data.has(id))data.put(id,Main.obj("text",body,"computer",device,"window",window,"time",System.currentTimeMillis()));
        Session.save(app,slot,data);
    }
    static void show(Main app){
        StationSheet sheet=new StationSheet(app,"发送记录");LinearLayout list=sheet.body;int pad=app.dp(16);
        try{
            JSONObject data=Session.read(app,"history/"+app.email);
            java.util.ArrayList<JSONObject> entries=new java.util.ArrayList<>();
            if(data!=null)for(java.util.Iterator<String> keys=data.keys();keys.hasNext();)entries.add(data.getJSONObject(keys.next()));
            entries.sort((a,b)->Long.compare(b.optLong("time"),a.optLong("time")));
            if(entries.isEmpty()){TextView empty=app.text("还没有指令记录",16);empty.setPadding(0,pad*2,0,pad*2);list.addView(empty);}
            TextView none=app.text("没有找到匹配的指令",15);none.setVisibility(View.GONE);none.setPadding(0,pad,0,pad);
            list.addView(none);
            java.util.ArrayList<View> rows=new java.util.ArrayList<>();
            if(!entries.isEmpty())sheet.search("搜索指令记录",query->{
                int matches=0;
                for(View row:rows){
                    boolean show=row.getTag().toString().contains(query);
                    row.setVisibility(show?View.VISIBLE:View.GONE);if(show)matches++;
                }
                none.setVisibility(matches==0?View.VISIBLE:View.GONE);
            });
            for(JSONObject entry:entries){
                LinearLayout card=app.column();card.setPadding(pad,pad,pad,pad);card.setBackground(StationSheet.chip(app,0xdfffffff,18));
                LinearLayout.LayoutParams lp=new LinearLayout.LayoutParams(-1,-2);lp.topMargin=app.dp(10);list.addView(card,lp);
                String text=entry.getString("text");
                TextView command=app.text(text,16);command.setGravity(Gravity.START);command.setMaxLines(4);card.addView(command);
                TextView caption=app.text(entry.optString("computer")+" · "+entry.optString("window"),12);caption.setGravity(Gravity.START);caption.setTextColor(0xff636360);card.addView(caption);
                card.setTag((text+" "+caption.getText()).toLowerCase(java.util.Locale.ROOT));rows.add(card);
                if(app.watching())card.setOnClickListener(v->StationSheet.confirm(app,"放入当前窗口草稿？",text,"使用",false,()->{sheet.dismiss();app.voiceDock.use(text);},null));
            }
        }catch(Exception e){app.note("无法读取发送记录");return;}
        sheet.show();
    }
}
