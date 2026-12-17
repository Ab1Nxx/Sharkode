package cn.sharkode.mobile;

import android.content.*;
import android.database.*;
import android.net.Uri;
import android.os.ParcelFileDescriptor;
import android.provider.OpenableColumns;
import java.io.*;

/** Only the installer receiving the temporary read grant can access the verified APK. */
public final class UpdateProvider extends ContentProvider {
    static Uri uri(int build){return Uri.parse("content://cn.sharkode.mobile.updates/update-"+build+".apk");}
    static File file(Context c,int build){return new File(c.getCacheDir(),"update-"+build+".apk");}
    private File resolve(Uri u){
        String path=u.getPath();
        if(path==null||!path.matches("/update-[0-9]{1,8}\\.apk"))throw new IllegalArgumentException();
        return new File(getContext().getCacheDir(),path.substring(1));
    }
    public boolean onCreate(){return true;}
    public String getType(Uri u){return "application/vnd.android.package-archive";}
    public ParcelFileDescriptor openFile(Uri u,String mode)throws FileNotFoundException{
        if(!"r".equals(mode))throw new FileNotFoundException();
        return ParcelFileDescriptor.open(resolve(u),ParcelFileDescriptor.MODE_READ_ONLY);
    }
    public Cursor query(Uri u,String[] cols,String selection,String[] args,String sort){
        File file=resolve(u);
        if(cols==null)cols=new String[]{OpenableColumns.DISPLAY_NAME,OpenableColumns.SIZE};
        MatrixCursor c=new MatrixCursor(cols);
        MatrixCursor.RowBuilder row=c.newRow();
        for(String k:cols)row.add(OpenableColumns.DISPLAY_NAME.equals(k)?file.getName():OpenableColumns.SIZE.equals(k)?Long.valueOf(file.length()):null);
        return c;
    }
    public Uri insert(Uri u,ContentValues v){throw new UnsupportedOperationException();}
    public int update(Uri u,ContentValues v,String s,String[] a){throw new UnsupportedOperationException();}
    public int delete(Uri u,String s,String[] a){throw new UnsupportedOperationException();}
}
