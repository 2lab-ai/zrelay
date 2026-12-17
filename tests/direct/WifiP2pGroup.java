package android.net.wifi.p2p;

import java.util.Collection;
import java.util.Collections;

public final class WifiP2pGroup {
    private final String name, pass, iface;
    private final boolean owner, clients;

    public WifiP2pGroup(String name, String pass, String iface, boolean owner) {
        this(name, pass, iface, owner, false);
    }

    public WifiP2pGroup(String name, String pass, String iface, boolean owner, boolean clients) {
        this.name = name;
        this.pass = pass;
        this.iface = iface;
        this.owner = owner;
        this.clients = clients;
    }

    public boolean isGroupOwner() { return owner; }
    public String getNetworkName() { return name; }
    public String getPassphrase() { return pass; }
    public String getInterface() { return iface; }
    public Collection<?> getClientList() {
        return clients ? Collections.singleton("fixture-client") : Collections.emptyList();
    }
}
