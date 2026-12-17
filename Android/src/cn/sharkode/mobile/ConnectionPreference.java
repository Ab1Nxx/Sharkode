package cn.sharkode.mobile;

enum ConnectionPreference {
    AUTO("auto","全自动"),
    NATIVE("native","原生直连优先"),
    TAILSCALE("tailscale","Tailscale 优先");

    static final String KEY="remoteConnectionPreference";
    final String value,title;
    ConnectionPreference(String value,String title){this.value=value;this.title=title;}

    static ConnectionPreference selected(Main app){
        String saved=app.getPreferences(0).getString(KEY,AUTO.value);
        for(ConnectionPreference option:values())if(option.value.equals(saved))return option;
        return AUTO;
    }
}
