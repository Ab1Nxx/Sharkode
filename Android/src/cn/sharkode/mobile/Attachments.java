package cn.sharkode.mobile;

import android.app.Dialog;
import android.content.Intent;
import android.net.Uri;
import android.view.*;
import android.widget.*;
import java.util.ArrayList;

final class Attachments {
    final Main app;
    final ArrayList<FileTransfer> entries=new ArrayList<>();
    StationSheet sheet;
    LinearLayout body;
    int remaining=-1;
    int uploading;
    FileTransfer picking;
    Attachments(Main app){this.app=app;}
    void open(){
        if(app.frame.isEmpty()){app.note("请先打开电脑端的允许远程连接，等窗口出现后再添加附件。");return;}
        sheet=new StationSheet(app,"添加附件");
        body=sheet.body;
        sheet.show();render();
    }
    private void render(){
        if(sheet==null||!sheet.isShowing())return;
        body.removeAllViews();
        
        TextView target=app.text(app.targetName()+(remaining<0?"":" · 今日还可上传 "+remaining+" 个文件"),14);target.setGravity(Gravity.START);target.setTextColor(0xff66666a);target.setPadding(app.dp(13),0,0,app.dp(9));body.addView(target);
        LinearLayout choices=sheet.group();
        if(remaining==0)sheet.action(choices,"今日额度已用完 · 查看 Pro 会员",0xff1476d9,()->{sheet.dismiss();MembershipCard.open(app);});
        else {
        app.rowIcon(sheet.action(choices,"从文件选取",0xff1476d9,()->pick("*/*")),"folder",0xff1476d9);
        app.rowIcon(sheet.action(choices,"从照片选取",0xff1476d9,()->pick("image/*")),"photo",0xff1476d9);
        }
        for(FileTransfer item:entries){
            if(!item.belongs(app.instance,app.target))continue;
            LinearLayout entry=sheet.group();entry.setPadding(app.dp(12),0,app.dp(12),app.dp(8));
            TextView file=app.text(item.name==null?"正在读取文件":item.name,16);
            file.setGravity(Gravity.START);file.setPadding(0,app.dp(12),0,0);entry.addView(file);
            entry.addView(app.text(item.status,13));
            if(!item.saved)continue;
            LinearLayout row=app.row(entry);
            if(item.attached)action(row,"移除",item,"detach");
            action(row,"复制到剪贴板",item,"copyFile");
            action(row,"查看文件夹",item,"show");
        }
    }
    private void action(LinearLayout row,String label,FileTransfer item,String op){
        TextView button=app.button(row,label,()->{
            app.network.execute(()->{
                String result;
                try{result=item.send(op,0,null,0);}catch(Exception ex){result=ex.getMessage();}
                final String outcome=result;
                app.main.post(()->{
                    if("removed".equals(outcome))entries.remove(item);
                    else item.status="copied".equals(outcome)?"已复制到电脑剪贴板":"shown".equals(outcome)?"电脑已打开文件夹":"manual".equals(outcome)?"请在原窗口中移除附件":outcome;
                    render();
                });
            });
        });
        button.setTextSize(13);button.setLayoutParams(new LinearLayout.LayoutParams(0,app.dp(42),1));
    }
    void pick(String type){
        String windowTitle=app.targetName();
        for(int i=0;i<app.windows.length();i++){
            org.json.JSONObject w=app.windows.optJSONObject(i);
            if(w!=null && app.target.equals(w.optString("id")))windowTitle=w.optString("title",windowTitle);
        }
        try{
            HostClient destination=new HostClient();
            destination.restore(app.host.session(app.email,app.computer,app.target));
            picking=new FileTransfer(destination,app.instance,app.target,windowTitle);
            app.startActivityForResult(new Intent(Intent.ACTION_OPEN_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType(type),4);
        }catch(Exception ex){app.note(ex.getMessage());}
    }
    void picked(Uri uri){
        FileTransfer item=picking;picking=null;
        if(item==null||uri==null)return;
        entries.add(item);uploading++;app.stage.glyphs();render();
        app.network.execute(()->{
            String result;
            try{result=item.upload(app.getContentResolver(),uri);}catch(Exception ex){result=ex.getMessage();}
            final String status=result;
            app.main.post(()->{uploading--;if(item.saved&&remaining>0)remaining--;if(app.stage!=null)app.stage.glyphs();item.status=status;render();});
        });
    }
}
