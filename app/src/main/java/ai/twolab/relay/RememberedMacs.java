package ai.twolab.relay;

import android.content.Context;
import android.content.SharedPreferences;
import java.util.Set;

final class RememberedMacs implements MacTrust.Store {
    private final SharedPreferences prefs;
    RememberedMacs(Context context){
        prefs=context.getSharedPreferences("remembered-macs",Context.MODE_PRIVATE);
    }
    public Set<String> keys(){return prefs.getAll().keySet();}
    public void update(String key,boolean remember){
        if(remember)prefs.edit().putBoolean(key,true).apply();
        else prefs.edit().remove(key).apply();
    }
}
