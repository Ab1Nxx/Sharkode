package cn.sharkode.mobile;

import android.graphics.Canvas;
import android.graphics.Paint;
import android.graphics.Typeface;
import android.graphics.drawable.GradientDrawable;
import android.os.SystemClock;
import android.text.*;
import android.util.Patterns;
import android.view.Gravity;
import android.view.View;
import android.view.inputmethod.EditorInfo;
import android.widget.*;
import java.nio.charset.StandardCharsets;
import java.util.Locale;
import org.json.JSONObject;

/** All three email flows share a single sheet and keep the address when switching modes. */
final class EmailCredentials {
    private enum Mode { LOGIN, REGISTER, RESET }
    private final Main app;
    private final StationSheet sheet;
    private final EditText address,password;
    private final CodeField code;
    private final TextView title,status,help,primary,resend;
    private final LinearLayout verification,links;
    private Mode mode=Mode.LOGIN;
    private boolean busy,sendingCode,tight;
    private static final EmailFlow codes=new EmailFlow();
    private final Runnable clock=this::refresh;

    EmailCredentials(Main app){
        this.app=app;sheet=new StationSheet(app,"邮箱登录",true);
        LinearLayout form=sheet.body;form.setGravity(Gravity.CENTER_HORIZONTAL);
        title=app.text("",17);title.setTypeface(null,Typeface.BOLD);form.addView(title,-1,app.dp(36));
        address=input(form,33);address.setHint("邮箱地址");address.setImeOptions(EditorInfo.IME_ACTION_NEXT);
        password=input(form,129);help=app.text("密码长度为 8–256 字节。",13);help.setTextColor(0xff66666c);form.addView(help);
        verification=app.row(form);verification.setPadding(0,app.dp(8),0,0);
        code=new CodeField(app);verification.addView(code,new LinearLayout.LayoutParams(0,app.dp(44),1));
        resend=app.text("获取验证码",14);resend.setBackground(StationSheet.chip(app,0x14787880,22));resend.setOnClickListener(v->request(false));
        LinearLayout.LayoutParams right=new LinearLayout.LayoutParams(app.dp(90),app.dp(44));right.leftMargin=app.dp(8);verification.addView(resend,right);
        status=app.text("",13);status.setPadding(0,app.dp(6),0,0);form.addView(status);
        primary=app.text("",17);primary.setTypeface(Typeface.create("sans-serif-medium",0));primary.setTextColor(-1);
        primary.setBackground(StationSheet.chip(app,0xff1b1b1b,26));primary.setOnClickListener(v->request(true));
        LinearLayout.LayoutParams key=new LinearLayout.LayoutParams(-1,app.dp(50));key.topMargin=app.dp(10);form.addView(primary,key);
        links=app.row(form);links.setGravity(Gravity.CENTER);
        sheet.fitKeyboard=small->{
            if(tight==small)return;
            tight=small;
            form.setPadding(0,app.dp(small?1:6),0,app.dp(small?0:12));
            title.getLayoutParams().height=app.dp(small?26:36);
            key.topMargin=app.dp(small?6:10);
            key.height=app.dp(small?44:50);
            verification.setPadding(0,app.dp(small?4:8),0,0);
            form.requestLayout();
        };
        TextWatcher watcher=new TextWatcher(){
            public void beforeTextChanged(CharSequence s,int st,int count,int after){}
            public void onTextChanged(CharSequence s,int st,int before,int count){refresh();}
            public void afterTextChanged(Editable e){}
        };
        for(EditText field:new EditText[]{address,password,code})field.addTextChangedListener(watcher);
        code.setImeOptions(EditorInfo.IME_ACTION_DONE);
        code.setOnEditorActionListener((v,id,event)->{
            if(id!=EditorInfo.IME_ACTION_DONE)return false;
            if(primary.isEnabled())request(true);
            else if(!busy)note(code.length()!=6?"请输入六位验证码":"请检查邮箱和密码长度");
            return true;
        });
        password.setOnEditorActionListener((v,id,event)->{if(mode==Mode.LOGIN&&id==EditorInfo.IME_ACTION_GO){request(true);return true;}return false;});
        sheet.setOnDismissListener(d->app.main.removeCallbacks(clock));select(Mode.LOGIN);
    }
    private EditText input(LinearLayout form,int type){
        EditText field=app.field(form,"",type);field.setGravity(Gravity.CENTER);field.setMinHeight(0);
        GradientDrawable bg=app.rounded(0xb9ffffff,24);bg.setStroke(1,0x5077777c);field.setBackground(bg);
        LinearLayout.LayoutParams lp=(LinearLayout.LayoutParams)field.getLayoutParams();lp.height=app.dp(44);lp.topMargin=app.dp(8);lp.bottomMargin=0;
        field.setLayoutParams(lp);return field;
    }
    void show(){sheet.show();refresh();}
    void showRegister(){select(Mode.REGISTER);show();}
    private void select(Mode next){
        mode=next;boolean login=mode==Mode.LOGIN;
        title.setText(login?"邮箱登录":mode==Mode.REGISTER?"使用邮箱注册":"找回密码");
        password.setText("");password.setHint(login?"密码":"新密码");password.setImeOptions(login?EditorInfo.IME_ACTION_GO:EditorInfo.IME_ACTION_NEXT);
        code.setText("");help.setVisibility(login?View.GONE:View.VISIBLE);verification.setVisibility(login?View.GONE:View.VISIBLE);
        links.removeAllViews();if(login){link("找回密码",Mode.RESET);link("使用邮箱注册",Mode.REGISTER);}else link("返回登录",Mode.LOGIN);
        note("");refresh();
    }
    private void link(String name,Mode next){
        TextView text=app.text(name,15);text.setTextColor(0xff007aff);text.setPadding(app.dp(12),0,app.dp(12),0);
        links.addView(text,-2,app.dp(42));text.setOnClickListener(v->{if(!busy)select(next);});
    }
    private String email(){return address.getText().toString().trim().toLowerCase(Locale.ROOT);}
    private void note(String text){status.setText(text);status.setVisibility(text.isEmpty()?View.GONE:View.VISIBLE);}
    private void refresh(){
        boolean valid=Patterns.EMAIL_ADDRESS.matcher(email()).matches();int length=password.length()==0?0:password.getText().toString().getBytes(StandardCharsets.UTF_8).length;
        boolean submit=valid&&length>0&&(mode==Mode.LOGIN||length>=8&&length<=256&&code.length()==6);
        primary.setText(busy&&!sendingCode?"正在提交…":mode==Mode.LOGIN?"登录":mode==Mode.REGISTER?"注册并继续":"重设密码");
        primary.setEnabled(!busy&&submit);primary.setTextColor(primary.isEnabled()?0xffffffff:0xffa5a5ab);
        long left=mode==Mode.LOGIN?0:codes.remaining(mode+"/"+email(),SystemClock.elapsedRealtime());
        resend.setText(busy&&sendingCode?"发送中…":left>0?left+" 秒":"获取验证码");resend.setEnabled(!busy&&valid&&left==0);resend.setAlpha(resend.isEnabled()?1:.55f);
        app.main.removeCallbacks(clock);if(left>0&&sheet.isShowing())app.main.postDelayed(clock,1000);
    }
    private void request(boolean finish){
        if(busy||!(finish?primary:resend).isEnabled())return;
        String email=email(),secret=password.getText().toString(),pin=code.getText().toString();Mode current=mode;
        sendingCode=!finish;busy=true;for(EditText f:new EditText[]{address,password,code})f.setEnabled(false);note("");refresh();
        app.network.execute(()->{
            HostClient client=new HostClient();String account=email;String error=null;boolean invalid=false;
            try{
                if(current==Mode.LOGIN)client.handle("login",Main.obj("username",email,"password",secret));
                else{
                    JSONObject data=Main.obj("email",email,"purpose",current==Mode.REGISTER?"register":"reset","language","zh-Hans");
                    if(finish){data.put("password",secret);data.put("code",pin);}
                    JSONObject result=client.post(finish?"email/finish":"email/code",data);
                    if(!finish)codes.sent(current+"/"+email,SystemClock.elapsedRealtime());
                    if(finish&&current==Mode.REGISTER){if(result.optString("token").isEmpty())throw new IllegalStateException("请重新登录");client.restore(result);account=result.getString("username");}
                }
            }catch(java.net.SocketTimeoutException e){error="连接超时，请稍后重试";}
            catch(java.net.UnknownHostException|java.net.ConnectException e){error="无法连接服务器，请检查网络";}
            catch(Exception e){invalid=e instanceof HostClient.InvalidCode;error=e.getMessage()==null?"操作未完成，请重试":e.getMessage();}
            final boolean resetCode=invalid;final String problem=error,user=account;
            app.main.post(()->{
                if(app.isDestroyed()||!sheet.isShowing())return;
                busy=false;for(EditText f:new EditText[]{address,password,code})f.setEnabled(true);
                if(problem!=null){if(resetCode){code.setText("");code.requestFocus();}note(problem);}
                else if(!finish){code.setText("");code.requestFocus();note(current==Mode.REGISTER?"请查收验证码，10 分钟内有效。已注册的邮箱请直接登录。":"请查收验证码，10 分钟内有效。请使用已注册的邮箱。");}
                else if(current==Mode.RESET){select(Mode.LOGIN);note("密码已重设，请重新登录。");}
                else{sheet.dismiss();app.wave.change(true,()->{app.host=client;app.email=user;app.save();app.layout();});return;}
                refresh();
            });
        });
    }
    private static final class CodeField extends EditText{
        private final Main app;private final Paint ink=new Paint(Paint.ANTI_ALIAS_FLAG);
        CodeField(Main app){super(app);this.app=app;setSingleLine();setInputType(2);setFilters(new InputFilter[]{new InputFilter.LengthFilter(6)});
            setContentDescription("六位验证码");setTextColor(0);setBackgroundColor(0);setCursorVisible(false);setAutofillHints("emailOTPCode");}
        protected void onDraw(Canvas c){super.onDraw(c);float gap=app.dp(4),width=(getWidth()-5*gap)/6f;String value=getText().toString();
            for(int i=0;i<6;i++){float x=i*(width+gap);ink.setStyle(Paint.Style.FILL);ink.setColor(0xbbffffff);c.drawRoundRect(x+1,1,x+width-1,getHeight()-1,app.dp(9),app.dp(9),ink);
                ink.setStyle(Paint.Style.STROKE);ink.setStrokeWidth(1);ink.setColor(hasFocus()&&i==Math.min(5,value.length())?0xc2333333:0x48777777);c.drawRoundRect(x+1,1,x+width-1,getHeight()-1,app.dp(9),app.dp(9),ink);
                if(i<value.length()){ink.setStyle(Paint.Style.FILL);ink.setColor(0xff222222);ink.setTextSize(app.dp(20));ink.setTextAlign(Paint.Align.CENTER);c.drawText(value.substring(i,i+1),x+width/2,(getHeight()-ink.ascent()-ink.descent())/2,ink);}
            }
        }
    }
}
