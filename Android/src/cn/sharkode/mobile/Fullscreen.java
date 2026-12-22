package cn.sharkode.mobile;

import android.graphics.Color;
import android.os.Build;
import android.view.*;
import android.widget.*;

/** Keep the Surface and the current peer attached while changing the workspace geometry. */
final class Fullscreen {
    private final Main app;
    private FrameLayout overlay;
    private InputDeck keys;
    private View keyboardButton;
    boolean available(){return app.target!=null&&!app.target.isEmpty();}
    private boolean canControl(){return app.inputEnabled&&app.pointerPad&&!app.frame.isEmpty();}
    private LinearLayout buttons,bubble,actions;
    private View microphone;
    private TextView more;
    private PopupMenu menu;
    void speakerChanged(){
        if(more!=null)more.setTextColor(!app.speaker.enabled()?0xff191919:app.speaker.ready()?0xff5856d6:0xffb46f10);
    }
    private void showMore(){
        if(!active()||app.voiceDock.recording()||app.sky.active)return;
        menu=new PopupMenu(app,more);
        Menu items=menu.getMenu();
        items.add(0,1,0,"文件传输");
        items.add(0,2,1,"手机输入法").setEnabled(canControl());
        if(app.sky.available())items.add(0,3,2,app.sky.title()).setEnabled(canControl());
        items.add(0,4,3,app.speaker.enabled()?"关闭电脑声音":"收听电脑声音");
        menu.setOnMenuItemClickListener(item->{
            if(!active())return true;
            if(item.getItemId()==3||item.getItemId()==4)app.haptic(more,HapticFeedbackConstants.CLOCK_TICK);
            switch(item.getItemId()){
                case 1:app.files();break;
                case 2:if(keys!=null)closeKeys();app.stage.editOnPhone();voiceChanged();break;
                case 3:app.sky.toggle(more);break;
                case 4:app.speaker.toggle();break;
            }
            return true;
        });
        menu.setOnDismissListener(popup->menu=null);
        menu.show();
    }
    private TextView preview,hint,send;
    private ScrollView scroll;
    private float dockX,dockY;
    private boolean skyMode;
    private PointerLayer pointer;
    private int homePadWidth,homePadHeight;
    void rememberPad(int width,int height){homePadWidth=width;homePadHeight=height;}
    void fitPointer(){if(pointer!=null)pointer.position();}
    void updateControls(){
        if(!active())return;
        if(skyMode!=app.sky.enabled)mountMic();
        if(pointer!=null)pointer.controlsChanged();
        boolean enabled=canControl();
        int visibility=enabled?View.VISIBLE:View.GONE;
        if(keyboardButton.getVisibility()!=visibility){
            keyboardButton.setVisibility(visibility);
            microphone.setVisibility(visibility);
            if(!enabled){
                if(keys!=null)toggleKeys();
                app.voiceDock.cancelRecording();
                app.sky.stop();
            }
            voiceChanged();
        }
    }
    private android.graphics.drawable.GradientDrawable glass(int radius){
        android.graphics.drawable.GradientDrawable surface=new android.graphics.drawable.GradientDrawable(
            android.graphics.drawable.GradientDrawable.Orientation.TL_BR,new int[]{0xf4ffffff,0xd7edf2f8,0xf2fafaf9});
        surface.setCornerRadius(app.dp(radius));
        surface.setStroke(app.dp(1),0xd0ffffff);
        return surface;
    }
    private View handle(){
        View grip=new View(app){
            final android.graphics.Paint dots=new android.graphics.Paint(android.graphics.Paint.ANTI_ALIAS_FLAG);
            protected void onDraw(android.graphics.Canvas c){
                dots.setColor(0xaa17191a);
                for(int i=-1;i<=1;i++)for(int j:new int[]{-1,1})
                    c.drawCircle(getWidth()*.5f+j*app.dp(4),getHeight()*.5f+i*app.dp(7),app.dp(2),dots);
            }
        };
        grip.setContentDescription("移动工具栏");
        grip.setOnTouchListener(new View.OnTouchListener(){
            float offsetX,offsetY,originalX,originalY;
            public boolean onTouch(View v,MotionEvent e){
                if(!active())return false;
                switch(e.getActionMasked()){
                    case MotionEvent.ACTION_DOWN:
                        offsetX=e.getRawX()-buttons.getX();offsetY=e.getRawY()-buttons.getY();
                        originalX=dockX;originalY=dockY;return true;
                    case MotionEvent.ACTION_CANCEL:
                        dockX=originalX;dockY=originalY;place();return true;
                    case MotionEvent.ACTION_MOVE:
                    case MotionEvent.ACTION_UP:
                        dockX=FloatingPlacement.fraction(e.getRawX()-offsetX,overlay.getWidth(),buttons.getWidth(),app.dp(10));
                        dockY=FloatingPlacement.fraction(e.getRawY()-offsetY,overlay.getHeight(),buttons.getHeight(),app.dp(10));
                        place();
                        if(e.getActionMasked()==MotionEvent.ACTION_UP)
                            app.getPreferences(0).edit().putFloat("fullscreen.dock.x",dockX).putFloat("fullscreen.dock.y",dockY).apply();
                }
                return true;
            }
        });
        return grip;
    }
    private final class PointerLayer extends ViewGroup {
        private final SidePad pad;
        private final int referenceWidth,referenceHeight;
        private final TextView left,right;
        private boolean offered;
        private int epoch=-1;
        PointerLayer(){
            super(app);
            setMotionEventSplittingEnabled(false);
            int shortEdge=Math.min(app.root.getWidth(),app.root.getHeight());
            referenceWidth=homePadWidth>0?homePadWidth:Math.max(app.dp(160),shortEdge-app.dp(44));
            referenceHeight=Math.max(app.dp(160),homePadHeight);
            pad=new SidePad();
            addView(pad);
            left=key("左键","click");right=key("右键","secondary");
            controlsChanged();
        }
        private boolean allowed(){
            return app.paired&&canControl()&&keys==null&&bubble.getVisibility()!=View.VISIBLE
                    &&!app.paused&&!app.stage.editing();
        }
        void controlsChanged(){
            boolean next=allowed();
            if(offered==next&&epoch==app.generation)return;
            stop();
            left.cancelPendingInputEvents();right.cancelPendingInputEvents();
            left.setPressed(false);right.setPressed(false);
            epoch=app.generation;offered=next;position();
        }
        // The host already implements a complete double click. Never send a
        // single before it, even if two packets would arrive far apart.
        private boolean pending;
        private final Runnable single=this::flushSingle;
        void cancelSingle(){removeCallbacks(single);pending=false;}
        void flushSingle(){
            if(!pending)return;
            cancelSingle();
            if(epoch==app.generation&&allowed()&&isShown()&&hasWindowFocus())
                app.gesture("padRelative","click",0d,0d);
        }
        void stop(){cancelSingle();pad.stop();}
        @Override protected void onDetachedFromWindow(){stop();super.onDetachedFromWindow();}
        private TextView key(String title,String command){
            TextView view=app.text(title,14);
            view.setGravity(Gravity.CENTER);view.setSingleLine(true);
            view.setAutoSizeTextTypeUniformWithConfiguration(11,14,1,android.util.TypedValue.COMPLEX_UNIT_DIP);
            view.setTextColor(0xfff7f6f2);
            android.graphics.drawable.GradientDrawable shape=app.rounded(0xff252527,23);
            shape.setStroke(app.dp(1),0x40ffffff);
            view.setBackground(new android.graphics.drawable.RippleDrawable(
                    android.content.res.ColorStateList.valueOf(0x66ffffff),shape,null));
            view.setContentDescription("鼠标"+title);
            view.setOnClickListener(v->{
                if(!allowed()||epoch!=app.generation||pad.state.active()||getVisibility()!=VISIBLE)return;
                app.haptic(v,HapticFeedbackConstants.VIRTUAL_KEY);
                if("click".equals(command)){
                    if(pending){
                        cancelSingle();
                        app.gesture("padRelative","double",0d,0d);
                    }else{
                        pending=true;
                        postDelayed(single,ViewConfiguration.getDoubleTapTimeout());
                    }
                }else{
                    flushSingle();
                    app.gesture("padRelative",command,0d,0d);
                }
            });
            addView(view);
            return view;
        }
        @Override protected void onMeasure(int w,int h){
            setMeasuredDimension(MeasureSpec.getSize(w),MeasureSpec.getSize(h));
        }
        @Override protected void onLayout(boolean changed,int l,int t,int r,int b){position();}
        private void slot(View item,int x,int y,int w,int h){
            if(item.getWidth()!=w||item.getHeight()!=h){
                item.measure(MeasureSpec.makeMeasureSpec(w,MeasureSpec.EXACTLY),MeasureSpec.makeMeasureSpec(h,MeasureSpec.EXACTLY));
            }
            item.layout(x,y,x+w,y+h);
        }
        void position(){
            int w=getWidth(),h=getHeight();
            if(w<=0||h<=0||app.display==null||buttons==null)return;
            android.graphics.RectF img=app.display.image;
            float density=getResources().getDisplayMetrics().density;
            int padWidth=LandscapePointer.width(img.left,120,density);
            int width=LandscapePointer.width(w-img.right,96,density);
            if(!allowed()||app.display.zoomed()||w<=h||img.left>=img.right||h<app.dp(160)||padWidth==0||width==0){
                stop();setVisibility(INVISIBLE);return;
            }
            int inset=app.dp(8),gap=app.dp(10),keyHeight=app.dp(64);
            int height=Math.min(app.dp(176),h-2*inset);
            int padX=Math.round((img.left-padWidth)/2),keyX=Math.round((w+img.right-width)/2);
            int dl=Math.round(buttons.getX()),dt=Math.round(buttons.getY());
            int dr=dl+buttons.getWidth(),db=dt+buttons.getHeight();
            int sy=LandscapePointer.top(padX,padWidth,height,h,inset,dl,dt,dr,db);
            int ky=LandscapePointer.top(keyX,width,keyHeight*2+gap,h,inset,dl,dt,dr,db);
            if(sy<0){
                height=app.dp(108);
                sy=LandscapePointer.top(padX,padWidth,height,h,inset,dl,dt,dr,db);
            }
            if(ky<0){
                keyHeight=app.dp(48);
                ky=LandscapePointer.top(keyX,width,keyHeight*2+gap,h,inset,dl,dt,dr,db);
            }
            if(sy<app.dp(60)||ky<app.dp(60)){stop();setVisibility(INVISIBLE);return;}
            if(pad.getWidth()!=padWidth||pad.getHeight()!=height||pad.getLeft()!=padX||pad.getTop()!=sy)stop();
            slot(pad,padX,sy,padWidth,height);
            slot(left,keyX,ky,width,keyHeight);
            slot(right,keyX,ky+keyHeight+gap,width,keyHeight);
            setVisibility(VISIBLE);
        }
        private boolean leftBounds(MotionEvent e){
            return e.getX()>=left.getLeft()&&e.getX()<left.getRight()
                &&e.getY()>=left.getTop()&&e.getY()<left.getBottom();
        }
        @Override public boolean dispatchTouchEvent(MotionEvent e){
            // Once the pad or a button owns this gesture, a second finger cancels it.
            if(e.getActionMasked()==MotionEvent.ACTION_DOWN&&!leftBounds(e))flushSingle();
            if(e.getActionMasked()==MotionEvent.ACTION_POINTER_DOWN){
                cancelSingle();
                MotionEvent cancel=MotionEvent.obtain(e);
                cancel.setAction(MotionEvent.ACTION_CANCEL);
                super.dispatchTouchEvent(cancel);cancel.recycle();
                return true;
            }
            return super.dispatchTouchEvent(e);
        }
        @Override public void onWindowFocusChanged(boolean focused){
            if(!focused)stop();
            super.onWindowFocusChanged(focused);
        }
        private final class SidePad extends View implements Runnable {
            final LandscapePointer state=new LandscapePointer((kind,x,y)->{
                if(epoch==app.generation)app.gesture("padRelative",kind,x,y);
            });
            final android.graphics.Paint ink=new android.graphics.Paint(android.graphics.Paint.ANTI_ALIAS_FLAG);
            final android.graphics.drawable.Drawable hand=app.getDrawable(app.drawableId("hand_draw")).mutate();
            final int slop=ViewConfiguration.get(app).getScaledTouchSlop();
            SidePad(){
                super(app);
                setContentDescription("鼠标触控板，滑动移动，长按后滑动拖拽，松手释放");
                hand.setTint(0xffe3e2de);
                ink.setTextAlign(android.graphics.Paint.Align.CENTER);
                ink.setTextSize(app.dp(11));
            }
            void stop(){
                removeCallbacks(this);
                if(state.active()){state.cancel();invalidate();}
            }
            @Override protected void onDetachedFromWindow(){stop();super.onDetachedFromWindow();}
            @Override public boolean onTouchEvent(MotionEvent e){
                if(!allowed()||epoch!=app.generation||!hasWindowFocus()){stop();return true;}
                int action=e.getActionMasked();
                if(action==MotionEvent.ACTION_DOWN){
                    stop();
                    requestUnbufferedDispatch(e);
                    state.down(e.getX(),e.getY(),referenceWidth,referenceHeight,slop,
                        app.getPreferences(0).getInt("pointerGain",55)/100f,e.getEventTime());
                    postDelayed(this,LandscapePointer.HOLD);
                    invalidate();
                }else if(action==MotionEvent.ACTION_MOVE&&e.getPointerCount()==1){
                    state.move(e.getX(),e.getY(),e.getEventTime());
                    postInvalidateOnAnimation();
                }else stop();
                return true;
            }
            @Override public void run(){
                if(!state.active())return;
                if(!allowed()||!isShown()||epoch!=app.generation||!hasWindowFocus()){stop();return;}
                boolean held=state.dragging();
                int next=state.tick(android.os.SystemClock.uptimeMillis());
                if(!held&&state.dragging()){app.haptic(this,HapticFeedbackConstants.LONG_PRESS);invalidate();}
                if(next>0)postDelayed(this,next);
            }
            @Override protected void onDraw(android.graphics.Canvas canvas){
                int w=getWidth(),h=getHeight(),radius=Math.min(w/2,app.dp(22));
                ink.setStyle(android.graphics.Paint.Style.FILL);
                ink.setColor(0xff1b1b1d);
                canvas.drawRoundRect(0,0,w,h,radius,radius,ink);
                ink.setStyle(android.graphics.Paint.Style.STROKE);
                ink.setStrokeWidth(app.dp(1));
                ink.setColor(state.dragging()?0xfff8f7f3:0x55ffffff);
                float b=app.dp(1);
                canvas.drawRoundRect(b,b,w-b,h-b,radius,radius,ink);
                ink.setStyle(android.graphics.Paint.Style.FILL);
                if(!state.active()){
                    int half=app.dp(13),cy=h/2-app.dp(10);
                    hand.setBounds(w/2-half,cy-half,w/2+half,cy+half);hand.draw(canvas);
                    ink.setColor(0xffc3c2bf);
                    canvas.drawText("长按拖动",w*.5f,cy+app.dp(32),ink);
                }else{
                    int r=app.dp(10);
                    ink.setColor(state.dragging()?0xfff8f7f3:0x80f8f7f3);
                    canvas.drawCircle(Math.max(r,Math.min(w-r,state.x)),Math.max(r,Math.min(h-r,state.y)),r,ink);
                }
            }
        }
    }
    private void mountMic(){
        if(microphone!=null)buttons.removeView(microphone);
        skyMode=app.sky.enabled;
        if(skyMode)microphone=app.sky.floating();
        else{
            ImageButton mic=new ImageButton(app);
            mic.setImageResource(app.drawableId("voice_wave"));mic.setContentDescription("按住说话");
            mic.setBackground(app.rounded(0xff161618,24));mic.setPadding(0,0,0,0);
            mic.setScaleType(ImageView.ScaleType.CENTER_INSIDE);
            app.voiceDock.bindMic(mic);microphone=mic;
        }
        buttons.addView(microphone,1,new LinearLayout.LayoutParams(app.dp(48),app.dp(48)));
        microphone.setVisibility(canControl()?View.VISIBLE:View.GONE);
        voiceChanged();
    }
    private TextView action(String label,Runnable handler){
        TextView button=app.text(label,15);button.setOnClickListener(v->handler.run());
        actions.addView(button,new LinearLayout.LayoutParams(0,app.dp(42),1));
        return button;
    }
    private void mountReview(){
        bubble=new LinearLayout(app);bubble.setOrientation(LinearLayout.VERTICAL);bubble.setClickable(true);
        bubble.setBackground(glass(20));bubble.setElevation(app.dp(5));
        int inset=app.dp(12);bubble.setPadding(inset,inset,inset,inset);
        hint=app.text("",13);hint.setGravity(Gravity.START);hint.setTextColor(0xff5e6064);
        bubble.addView(hint,-1,app.dp(24));
        scroll=new ScrollView(app);preview=app.text("",16);preview.setGravity(Gravity.START);
        scroll.addView(preview,-1,-2);bubble.addView(scroll,new LinearLayout.LayoutParams(-1,0,1));
        actions=new LinearLayout(app);bubble.addView(actions,-1,-2);
        action("不发送",app.voiceDock::discard);action("编辑",app.voiceDock::edit);
        send=action("发送",app.voiceDock::send);send.setBackground(app.rounded(0xff171717,22));send.setTextColor(Color.WHITE);
        overlay.addView(bubble,new FrameLayout.LayoutParams(-2,-2,Gravity.LEFT|Gravity.TOP));
    }
    void voiceChanged(){
        if(!active())return;
        VoiceDock voice=app.voiceDock;
        boolean busy=voice.recording();
        if(busy&&keys!=null)closeKeys();
        keyboardButton.setEnabled(!busy);more.setEnabled(!busy);
        String text=voice.preview();
        boolean visible=canControl()&&!skyMode&&keys==null&&(busy||!text.isEmpty());
        bubble.setVisibility(visible?View.VISIBLE:View.GONE);
        if(!skyMode){
            microphone.setBackgroundTintList(android.content.res.ColorStateList.valueOf(busy?0xffc73436:0xff161618));
            microphone.setEnabled(!voice.sending());
        }
        if(!visible)return;
        hint.setVisibility(busy?View.VISIBLE:View.GONE);
        if(busy)hint.setText(voice.hint());
        actions.setVisibility(busy?View.GONE:View.VISIBLE);
        for(int i=0;i<actions.getChildCount();i++)actions.getChildAt(i).setEnabled(!voice.sending());
        send.setText(voice.sending()?"发送中":"发送");
        if(!text.contentEquals(preview.getText())){
            preview.setText(text);
            ScrollView current=scroll;
            current.post(()->current.fullScroll(View.FOCUS_DOWN));
        }
    }
    private void place(){
        int w=overlay.getWidth(),h=overlay.getHeight(),dw=buttons.getWidth(),dh=buttons.getHeight();
        FloatingPlacement dock=FloatingPlacement.dock(dockX,dockY,w,h,dw,dh,app.dp(10));
        buttons.setX(dock.x);buttons.setY(dock.y);
        fitPointer();
        View panel=keys!=null?keys:bubble;
        if(panel.getVisibility()!=View.VISIBLE||panel.getWidth()==0||panel.getHeight()==0)return;
        FloatingPlacement p=dock.panel(w,h,dw,dh,panel.getWidth(),panel.getHeight(),app.dp(8));
        panel.setPivotX(0);panel.setPivotY(0);panel.setScaleX(p.scale);panel.setScaleY(p.scale);
        panel.setX(p.x);panel.setY(p.y);
    }
    private final class ToolsLayer extends FrameLayout {
        ToolsLayer(){super(app);}
        @Override protected void onMeasure(int width,int height){
            super.onMeasure(width,height);
            int available=Math.max(1,getMeasuredWidth()-app.dp(16));
            if(keys!=null)keys.measure(MeasureSpec.makeMeasureSpec(Math.min(available,app.dp(460)),MeasureSpec.EXACTLY),
                MeasureSpec.makeMeasureSpec(0,MeasureSpec.UNSPECIFIED));
            if(bubble.getVisibility()==VISIBLE)bubble.measure(MeasureSpec.makeMeasureSpec(Math.min(available,app.dp(340)),MeasureSpec.EXACTLY),
                MeasureSpec.makeMeasureSpec(app.dp(app.voiceDock.recording()?94:146),MeasureSpec.EXACTLY));
        }
        @Override protected void onLayout(boolean changed,int l,int t,int r,int b){
            super.onLayout(changed,l,t,r,b);
            if(this==overlay)place();
        }
    }
    private boolean checking;
    private int previousUi;
    private Integer previousOrientation;
    Fullscreen(Main app){this.app=app;}
    boolean active(){return overlay!=null;}
    private boolean ready(){
        return available()&&app.watching()&&!app.paused&&!app.frame.isEmpty()&&!app.stage.editing()&&!app.voiceDock.recording();
    }
    void request(){
        if(checking||active())return;
        if(!ready()){Toast.makeText(app,"请等待画面连接，并结束录音或输入",Toast.LENGTH_SHORT).show();return;}
        int run=app.generation;
        HostClient client=app.host;
        checking=true;
        app.network.execute(()->{
            try{
                org.json.JSONObject status=client.post("commerce/status",Main.obj());
                app.main.post(()->{
                    checking=false;
                    if(run!=app.generation||client!=app.host||!ready()||active())return;
                    if(ProBenefits.restricted(status,"FullscreenProOnly")){ProBenefits.show(app,status);return;}
                    enter();
                });
            }catch(Exception e){app.main.post(()->{
                checking=false;
                if(run==app.generation&&!app.paused)app.temporaryNote("无法检查全屏权限，请稍后重试");
            });}
        });
    }
    private void enter(){
        app.sky.stop();app.releaseCommand();
        app.wave.clear();
        app.voiceDock.restore();
        dockX=app.getPreferences(0).getFloat("fullscreen.dock.x",1);
        dockY=app.getPreferences(0).getFloat("fullscreen.dock.y",1);
        overlay=new ToolsLayer();
        // A single transparent trackpad spans video and letterboxing, including
        // the space around the floating keyboard. Never fall through to absolute taps.
        overlay.addView(new InputDeck.Pad(app,app.windowsHost,(kind,args)->{
            if(canControl())app.gesture(kind,args);
        },true),-1,-1);
        mountReview();
        overlay.setMotionEventSplittingEnabled(false);
        pointer=new PointerLayer();
        overlay.addView(pointer,1,new FrameLayout.LayoutParams(-1,-1));
        buttons=new LinearLayout(app);buttons.setGravity(Gravity.CENTER_VERTICAL);buttons.setClickable(true);
        buttons.setBackground(glass(29));buttons.setElevation(app.dp(6));
        int inset=app.dp(5);buttons.setPadding(inset,inset,inset,inset);
        buttons.addView(handle(),app.dp(36),app.dp(48));
        keyboardButton=app.iconButton(buttons,"keys","虚拟键盘",this::toggleKeys);
        app.iconButton(buttons,"collapse_view","退出全屏",this::exit);
        more=app.text("•••",16);more.setContentDescription("更多操作");
        more.setOnClickListener(v->showMore());buttons.addView(more,app.dp(42),app.dp(48));speakerChanged();
        overlay.addView(buttons,new FrameLayout.LayoutParams(-2,app.dp(58),Gravity.LEFT|Gravity.TOP));
        mountMic();
        updateControls();
        app.stage.fullscreen(overlay);
        if(app.getPreferences(0).getBoolean("fullscreenLandscape",true) && !app.isInMultiWindowMode()){
            previousOrientation=app.getRequestedOrientation();
            app.setRequestedOrientation(android.content.pm.ActivityInfo.SCREEN_ORIENTATION_SENSOR_LANDSCAPE);
        }
        for(int i=0;i<app.root.getChildCount();i++){
            View child=app.root.getChildAt(i);
            if(child!=app.stage)child.setVisibility(View.GONE);
        }
        app.root.setBackgroundColor(Color.BLACK);
        app.display.fullscreen(true);
        Window window=app.getWindow();
        previousUi=window.getDecorView().getSystemUiVisibility();
        if(Build.VERSION.SDK_INT>=30){
            WindowInsetsController bars=window.getInsetsController();
            if(bars!=null){
                bars.setSystemBarsBehavior(WindowInsetsController.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE);
                bars.hide(WindowInsets.Type.systemBars());
            }
        }else window.getDecorView().setSystemUiVisibility(View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY|
            View.SYSTEM_UI_FLAG_FULLSCREEN|View.SYSTEM_UI_FLAG_HIDE_NAVIGATION|
            View.SYSTEM_UI_FLAG_LAYOUT_STABLE|View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN|View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION);
        app.root.requestApplyInsets();
        if(canControl())app.temporaryNote("拖动点阵移动工具栏，三指左右滑切换桌面");
    }
    private void closeKeys(){
        app.releaseCommand();overlay.removeView(keys);keys=null;
    }
    private void toggleKeys(){
        if(keys!=null){closeKeys();voiceChanged();return;}
        if(!canControl()||app.voiceDock.recording())return;
        keys=new InputDeck(app,app.windowsHost,(kind,args)->{if(canControl())app.gesture(kind,args);},false);
        keys.setBackground(glass(22));keys.setClickable(true);
        overlay.addView(keys,new FrameLayout.LayoutParams(-2,-2,Gravity.LEFT|Gravity.TOP));
        voiceChanged();
    }
    boolean back(){
        if(!active())return false;
        if(app.stage.editing())app.stage.dismissPhone();else if(keys!=null)toggleKeys();else exit();
        return true;
    }
    void exit(){
        if(!active())return;
        if(menu!=null)menu.dismiss();
        if(app.stage.editing())app.stage.dismissPhone();
        if(pointer!=null){pointer.stop();pointer=null;}
        app.speaker.stop();
        if(keys!=null)closeKeys();
        if(app.voiceDock.recording())app.voiceDock.cancelRecording();
        app.sky.stop();
        app.stage.fullscreen(null);overlay=null;keyboardButton=null;microphone=null;
        buttons=bubble=actions=null;more=preview=hint=send=null;scroll=null;
        if(app.watching()&&!app.sky.enabled&&!app.keyboard)app.dock();
        for(int i=0;i<app.root.getChildCount();i++)app.root.getChildAt(i).setVisibility(View.VISIBLE);
        app.root.setBackgroundColor(0xfff8f7f3);
        app.display.fullscreen(false);
        if(previousOrientation!=null){
            app.setRequestedOrientation(previousOrientation);
            previousOrientation=null;
        }
        Window window=app.getWindow();
        if(Build.VERSION.SDK_INT>=30){
            WindowInsetsController bars=window.getInsetsController();
            if(bars!=null){
                bars.setSystemBarsBehavior(WindowInsetsController.BEHAVIOR_DEFAULT);
                bars.show(WindowInsets.Type.systemBars());
            }
        }else window.getDecorView().setSystemUiVisibility(previousUi);
        app.root.requestApplyInsets();
    }
}
