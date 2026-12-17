package android.net.wifi.p2p;
public final class WifiP2pConfig {
    public String name,pass;
    public static final class Builder {
        WifiP2pConfig cfg=new WifiP2pConfig();
        public Builder setNetworkName(String s){cfg.name=s;return this;}
        public Builder setPassphrase(String s){cfg.pass=s;return this;}
        public WifiP2pConfig build(){return cfg;}
    }
}
