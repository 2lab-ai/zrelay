package android.content;
import android.net.wifi.WifiManager;
import android.net.wifi.p2p.WifiP2pManager;
public final class Context {
    public final WifiP2pManager manager = new WifiP2pManager();
    public final WifiManager wifi = new WifiManager();
    public Context getApplicationContext() { return this; }
    public <T> T getSystemService(Class<T> klass) { return klass.cast(klass.isInstance(manager)?manager:wifi); }
}
