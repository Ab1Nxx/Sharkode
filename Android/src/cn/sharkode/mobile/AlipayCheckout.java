package cn.sharkode.mobile;

import android.app.AlertDialog;
import android.widget.Toast;
import android.content.SharedPreferences;
import org.json.JSONObject;
import com.alipay.sdk.app.PayTask;

// Only verified server status can unlock a purchase. Keep the order ID across process death.
final class AlipayCheckout {
    private final Main app;
    private final HostClient session;
    private final String account;
    private final SharedPreferences prefs;
    private boolean busy;
    Runnable onChange;
    private void setBusy(boolean value){
        busy=value;
        if(onChange!=null)onChange.run();
    }
    String statusText(){
        if(busy)return "正在核对支付宝订单…";
        if(prefs.getString(account,"").isEmpty())return "";
        return "订单尚未确认，已付款请勿重复支付。点此查询到账状态";
    }

    AlipayCheckout(Main app){
        this.app=app;
        session=app.host;
        account=app.email;
        prefs=app.getSharedPreferences("pending-alipay",0);
    }
    boolean current(){
        return !app.isFinishing()&&!app.isDestroyed()&&app.host==session&&account.equals(app.email);
    }
    private void message(String text){
        if(current())Toast.makeText(app,text,Toast.LENGTH_LONG).show();
    }
    void confirm(String sku,String price){
        if(!current())return;
        if(busy){message("正在核对订单，请稍候");return;}
        if(!prefs.getString(account,"").isEmpty()){
            new AlertDialog.Builder(app).setTitle("有一笔待确认订单")
                .setMessage("已付款请先查询到账状态。若上次未付款，可继续支付同一笔有效订单。")
                .setNegativeButton("取消",null)
                .setNeutralButton("查询订单",(dialog,which)->resume())
                .setPositiveButton("未付款，继续",(dialog,which)->confirmPrice(sku,price)).show();
            return;
        }
        confirmPrice(sku,price);
    }
    private void confirmPrice(String sku,String price){
        if(!current()||busy)return;
        new AlertDialog.Builder(app).setTitle("永久 Pro  ·  ¥"+price)
            .setMessage("一次付费，永久使用。继续将调用支付宝 SDK 支付，已有订阅请另行管理续费。")
            .setNegativeButton("取消",null)
            .setPositiveButton("支付宝付款",(dialog,which)->order(sku,price)).show();
    }
    private void order(String sku,String price){
        if(busy||!current()||!"cn.sharkode.mobile".equals(app.getPackageName()))return;
        setBusy(true);
        app.network.execute(()->{
            try{
                JSONObject row=session.post("commerce/android-order",new JSONObject().put("SKU",sku));
                String id=row.getString("ID"),signed=row.getString("Order");
                if(!sku.equals(row.getString("SKU"))||!(price+".00").equals(row.getString("Amount"))
                        ||!id.matches("[a-f0-9]{32}")||signed.isEmpty()
                        ||!prefs.edit().putString(account,id).commit())throw new IllegalStateException();
                app.main.post(()->{
                    if(!current())return;
                    new Thread(()->{
                        String result="";
                        try{result=new PayTask(app).payV2(signed,true).get("resultStatus");}
                        catch(Exception ignored){}
                        boolean cancelled="6001".equals(result);
                        app.main.post(()->check(id,cancelled?0:3,cancelled));
                    },"Sharkode-Alipay").start();
                });
            }catch(Exception e){
                app.main.post(()->{setBusy(false);message("暂时无法下单，请刷新会员状态后重试。");});
            }
        });
    }
    void recover(String id){
        if(!current()||busy||!id.matches("[a-f0-9]{32}"))return;
        prefs.edit().putString(account,id).apply();
        resume();
    }
    void resume(){
        String id=prefs.getString(account,"");
        if(!busy&&current()&&!id.isEmpty()){setBusy(true);check(id,0,false);}
    }
    private void check(String id,int retries,boolean cancelled){
        if(!current())return;
        app.network.execute(()->{
            String result="";
            try{result=session.post("commerce/android-query",new JSONObject().put("ID",id)).getString("State");}
            catch(Exception ignored){}
            boolean paid=result.equals("paid"),closed=result.equals("closed")||result.equals("expired");

            app.main.post(()->{
                if(!current())return;
                if((paid||closed)&&id.equals(prefs.getString(account,"")))prefs.edit().remove(account).apply();
                if(!paid&&!closed&&retries>0){
                    app.main.postDelayed(()->check(id,retries-1,false),2000);return;
                }
                setBusy(false);
                if(paid){
                    message("永久 Pro 已开通");
                    if(app.refreshMembership!=null)app.refreshMembership.run();
                }else if(closed)message("订单已关闭，可重新发起购买");
                else if(cancelled)message("已退出支付宝。若已扣款，请刷新会员状态核对订单。");
                else message("正在等待支付确认，请勿重复付款。稍后可刷新会员状态。");
            });
        });
    }
}
