package cn.sharkode.mobile;

import android.app.AlertDialog;
import android.content.Intent;
import android.net.Uri;
import android.widget.Toast;
import org.json.JSONArray;
import org.json.JSONObject;

// Never persist a hosted checkout URL or infer success from a return to the app.
final class NowPay {
    static final String LIFE="ONE_TIME", TERM="ONE_TIME_DURATION";
    static boolean production(Main app){return "cn.sharkode.mobile".equals(app.getPackageName());}
    static JSONObject refresh(Main app,HostClient host,JSONObject initial)throws Exception{
        if(!initial.optBoolean("NowPay")||!production(app))return initial;
        try{
            JSONObject result=host.post("commerce/nowpay",new JSONObject());
            JSONObject verified=host.post("commerce/status",new JSONObject());
            if(verified.optBoolean("NowPay"))verified.put("NowResult",result);
            return verified;
        }catch(Exception offline){return initial;}
    }
    static Intent intent(String url){
        Uri uri=Uri.parse(url);
        if(!"alipays".equals(uri.getScheme())||!"platformapi".equals(uri.getEncodedAuthority())
            ||!"/startapp".equals(uri.getEncodedPath())||uri.getFragment()!=null
            ||uri.getQueryParameter("appId")==null||uri.getQueryParameter("page")==null)
            throw new IllegalArgumentException();
        return new Intent(Intent.ACTION_VIEW,uri).setPackage("com.eg.android.AlipayGphone");
    }
    private final Main app;
    private final HostClient host;
    private final MembershipCard card;
    private final String account;
    private boolean busy;
    private int remaining;
    void pending(boolean waiting){
        card.removeCallbacks(retry);
        if(!waiting){remaining=0;return;}
        if(remaining>0){remaining--;card.postDelayed(retry,3500);}
    }
    private final Runnable retry=this::refresh;
    private void refresh(){
        if(current()&&app.refreshMembership!=null)app.refreshMembership.run();
    }
    NowPay(Main app,MembershipCard card){this.app=app;this.card=card;host=app.host;account=app.email;}
    private boolean current(){return app.host==host&&java.util.Objects.equals(account,app.email)&&card.isAttachedToWindow()&&!app.paused&&!app.isDestroyed();}
    void confirm(String mode,JSONArray options){
        if(!production(app)||busy||!current())return;
        boolean life=LIFE.equals(mode);
        new AlertDialog.Builder(app).setTitle(life?"永久 Pro":"选择 Pro 时长")
            .setMessage(life?"一次买断，不会自动取消其他平台的续费。请在支付宝核对金额后付款。":"在支付宝选择月卡、季卡或年卡。到期不自动续费，请核对可选档位及金额。")
            .setNegativeButton("取消",null)
            .setPositiveButton("前往支付宝",(d,w)->open(mode,options,"")).show();
    }
    void resumePayment(String mode,JSONArray options,String token){
        if(!production(app)||busy||!current()||token.isEmpty())return;
        card.removeCallbacks(retry);
        new AlertDialog.Builder(app).setTitle("确认还未付款？")
            .setMessage("如果支付宝已扣款或支付处理中，请先查询到账状态，避免重复付款。")
            .setNegativeButton("查询到账状态",(d,w)->refresh())
            .setPositiveButton("未付款，继续",(d,w)->open(mode,options,token)).show();
    }
    private void open(String mode,JSONArray options,String token){
        if(!current()||busy)return;
        try{app.getPackageManager().getPackageInfo("com.eg.android.AlipayGphone",0);}
        catch(android.content.pm.PackageManager.NameNotFoundException ex){
            Toast.makeText(app,"请先安装支付宝，再继续购买。",Toast.LENGTH_LONG).show();return;
        }
        card.removeCallbacks(retry);
        busy=true;
        app.network.execute(()->{
            Intent payment=null;
            try{
                JSONObject request=new JSONObject().put("Buy",mode).put("Options",options);
                if(!token.isEmpty())request.put("Resume",token);
                JSONObject reply=host.post("commerce/nowpay",request);
                payment=intent(reply.getString("URL"));
            }catch(Exception ignored){}
            final Intent verified=payment;
            app.main.post(()->{
                busy=false;
                if(!current())return;
                if(verified!=null)try{
                    remaining=2;
                    app.startActivity(verified);
                    return;
                }catch(RuntimeException e){
                    Toast.makeText(app,"请确认已安装支付宝。未能打开收银台，请稍后刷新。",Toast.LENGTH_LONG).show();
                }else Toast.makeText(app,"无法确认商品或权益，正在刷新，请勿重复付款。",Toast.LENGTH_LONG).show();
                if(app.refreshMembership!=null)app.refreshMembership.run();
            });
        });
    }
}
