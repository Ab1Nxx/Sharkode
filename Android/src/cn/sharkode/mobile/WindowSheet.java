package cn.sharkode.mobile;

import android.graphics.*;
import android.util.Base64;
import android.view.*;
import android.widget.*;
import org.json.*;
import java.util.Locale;
import java.util.function.Consumer;

final class WindowSheet {
    private final Main app;
    private final HostClient host;
    private final StationSheet sheet;
    private final LinearLayout displays,results;
    private final TextView status;
    private String selected,query="";
    DirectPreview.Capabilities capabilities;
    private Consumer<String> choose;
    private boolean loading,opening;
    private final int epoch;
    private JSONArray items=new JSONArray();

    WindowSheet(Main app){
        this.app=app;host=app.host;epoch=app.generation;
        sheet=new StationSheet(app,"选择窗口");
        sheet.startHalfHeight();
        sheet.search("搜索窗口或应用",text->{query=text;filter();});
        displays=sheet.group();
        results=sheet.group();
        status=app.text("",14);status.setTextColor(0xff656565);
        status.setPadding(0,app.dp(8),0,app.dp(24));
        sheet.body.addView(status);
    }
    void show(String selected,Consumer<String> choose){
        this.selected=selected;this.choose=choose;
        sheet.show();refresh();
    }
    private boolean current(){return !app.isDestroyed()&&host==app.host&&epoch==app.generation&&sheet.isShowing();}
    private void open(String id){
        if(opening||!current())return;
        sheet.dismiss();choose.accept(id);
    }
    private void select(JSONObject item){
        if(opening||loading||!current())return;
        String id=item.optString("id");
        if(!item.optBoolean("minimized")&&!item.optBoolean("outsideCurrentSpace")){open(id);return;}
        opening=true;
        status.setVisibility(View.VISIBLE);status.setText("正在恢复窗口…");
        app.network.execute(()->{
            try{
                host.handle("remote",Main.obj("revealWindow",Main.obj("_0",id)));
                app.main.post(()->{
                    opening=false;
                    if(current()&&!app.paused)open(id);
                });
            }catch(Exception e){
                app.main.post(()->{
                    opening=false;
                    if(!current())return;
                    Toast.makeText(app,"无法恢复窗口，请在电脑上还原后刷新列表",Toast.LENGTH_LONG).show();
                    refresh();
                });
            }
        });
    }
    private void shortcut(String title,String icon,Runnable action){
        app.rowIcon(sheet.action(displays,title,0xff171717,action),icon,0xff171717);
    }
    private void controls(JSONObject state){
        displays.removeAllViews();
        shortcut("查看主屏幕","monitor",()->open("desktop"));
        if(state!=null)app.privacyScreen.add(sheet,displays,state);
        for(int i=0;i<items.length();i++){
            JSONObject item=items.optJSONObject(i);
            if(item==null)continue;
            String id=item.optString("id");
            if(!id.startsWith("$display-"))continue;
            String title=item.optString("title");
            shortcut(item.optString("app","显示器")+(title.isEmpty()?"":" · "+title),"monitor",()->open(id));
        }
        shortcut("返回主页","home",()->open(""));
        shortcut(loading?"正在读取电脑窗口…":"刷新窗口列表","reload",this::refresh);
    }
    private void refresh(){
        if(opening||loading||!current())return;
        loading=true;capabilities=null;controls(null);filter();
        long path=app.routeRevision,started=android.os.SystemClock.elapsedRealtime();
        app.network.execute(()->{
            try{
                JSONObject state=host.handle("remote",Main.obj("windows",Main.obj()));
                JSONArray windows=state.getJSONArray("windows");
                DirectPreview.Capabilities caps=new DirectPreview.Capabilities(host,path,started,state);
                app.main.post(()->{
                    if(!current())return;
                    capabilities=caps;app.windows=items=windows;loading=false;
                    controls(state);results.removeAllViews();
                    for(int i=0;i<items.length();i++){
                        JSONObject item=items.optJSONObject(i);
                        if(item==null||Main.isDisplay(item.optString("id"))||item.optString("id").isEmpty())continue;
                        add(item);
                    }
                    filter();
                });
            }catch(Exception e){
                app.main.post(()->{if(!current())return;loading=false;controls(null);filter();
                    status.setText("读取失败，轻点重试");status.setVisibility(View.VISIBLE);status.setOnClickListener(v->refresh());});
            }
        });
    }
    private void filter(){
        displays.setVisibility(query.isEmpty()?View.VISIBLE:View.GONE);
        int count=0;
        for(int i=0;i<results.getChildCount();i++){
            View row=results.getChildAt(i);
            boolean match=row.getTag().toString().contains(query);
            row.setVisibility(match?View.VISIBLE:View.GONE);
            ((ViewGroup)row).getChildAt(0).setVisibility(match&&count>0?View.VISIBLE:View.GONE);
            if(match)count++;
        }
        results.setVisibility(count==0?View.GONE:View.VISIBLE);
        status.setOnClickListener(null);
        status.setVisibility(count==0?View.VISIBLE:View.GONE);
        status.setText(loading?"正在读取电脑窗口…":query.isEmpty()?"没有可用的应用窗口":"没有找到匹配的窗口");
    }
    private void add(JSONObject item){
        String id=item.optString("id"),name=item.optString("app"),title=item.optString("title");
        LinearLayout card=app.column();results.addView(card,-1,-2);sheet.divide(card);
        card.setTag((name+" "+title).toLowerCase(Locale.ROOT));
        LinearLayout row=app.row(card);row.setMinimumHeight(app.dp(60));
        row.setPadding(app.dp(15),app.dp(10),app.dp(16),app.dp(10));
        ImageView icon=new ImageView(app);
        icon.setImageResource(app.drawableId("monitor"));
        String encoded=item.optString("icon");
        if(!encoded.isEmpty())app.network.execute(()->{
            try{
                byte[] data=Base64.decode(encoded,0);
                Bitmap bitmap=BitmapFactory.decodeByteArray(data,0,data.length);
                if(bitmap!=null)app.main.post(()->{if(current()&&icon.isAttachedToWindow())icon.setImageBitmap(bitmap);});
            }catch(IllegalArgumentException ignored){}
        });
        row.addView(icon,app.dp(30),app.dp(30));
        LinearLayout labels=app.column();labels.setPadding(app.dp(14),0,app.dp(6),0);
        row.addView(labels,new LinearLayout.LayoutParams(0,-2,1));
        label(labels,title.isEmpty()?name:title,16);
        if(!title.isEmpty()&&!title.equals(name))label(labels,name,13);
        if(item.optBoolean("minimized"))row.addView(app.text("已最小化",12));
        if(id.equals(selected))row.addView(app.text("✓",17));
        row.setBackground(StationSheet.chip(app,0,0));row.setOnClickListener(v->select(item));
    }
    private void label(LinearLayout labels,String text,int size){
        TextView v=app.text(text,size);v.setGravity(Gravity.START);v.setMaxLines(size==16?2:1);
        if(size==13){v.setTextColor(0xff6d6d70);v.setPadding(0,app.dp(3),0,0);}
        v.setEllipsize(android.text.TextUtils.TruncateAt.END);labels.addView(v);
    }
}
