package cn.sharkode.mobile;

import java.io.InterruptedIOException;
import java.net.HttpURLConnection;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.CompletionException;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.Executor;

/** One video run. Only a read-only fallback frame may race a pending peer. */
final class PreviewRequest {
    final WindowsPreview hostMode=new WindowsPreview();
    private HttpURLConnection active;
    private final CompletableFuture<Void> cancelled=new CompletableFuture<>();

    synchronized void attach(HttpURLConnection connection)throws InterruptedIOException{
        if(cancelled.isDone())throw new InterruptedIOException("画面请求已取消");
        active=connection;
    }
    synchronized void detach(HttpURLConnection connection){
        if(active==connection)active=null;
    }
    boolean cancelled(){return cancelled.isDone();}
    void onCancel(Runnable action){cancelled.thenRun(action);}
    synchronized void cancel(){
        cancelled.complete(null);
        HttpURLConnection previous=active;
        active=null;
        // disconnect may wait for a socket lock. Never wait for it on the UI thread.
        if(previous!=null)CompletableFuture.runAsync(previous::disconnect);
    }

    interface Read<T> {T run(PreviewRequest request)throws Exception;}
    // null hands the serial worker back to the ready peer. Use a separate
    // cancellation scope so a late disconnect cannot affect the next frame.
    <T> T whileConnecting(CompletableFuture<Void> ready,Executor executor,Read<T> read)throws Exception{
        if(cancelled.isDone())throw new InterruptedIOException("画面请求已取消");
        if(ready.isDone())return null;
        PreviewRequest frame=new PreviewRequest();
        CompletableFuture<T> response=CompletableFuture.supplyAsync(()->{
            if(ready.isDone()||cancelled.isDone()||frame.cancelled.isDone())return null;
            try{return read.run(frame);}
            catch(Exception e){throw new CompletionException(e);}
        },executor);
        try{
            CompletableFuture.anyOf(ready,response,cancelled).get();
            if(cancelled.isDone())throw new InterruptedIOException("画面请求已取消");
            // Honor an already received rejection even if ICE finished concurrently.
            if(response.isCompletedExceptionally())return response.get();
            return ready.isDone()?null:response.get();
        }catch(ExecutionException e){
            if(e.getCause() instanceof Exception)throw (Exception)e.getCause();
            throw e;
        }finally{frame.cancel();}
    }
}
