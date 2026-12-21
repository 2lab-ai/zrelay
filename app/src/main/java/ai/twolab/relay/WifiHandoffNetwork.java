package ai.twolab.relay;

import android.content.Context;
import android.net.ConnectivityManager;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.net.wifi.WifiInfo;
import android.net.wifi.WifiManager;
import ai.twolab.relay.WifiHandoff.Link;

/** Read the physical Wi-Fi connection even when a VPN or mobile data is the default. */
final class WifiHandoffNetwork {
    private WifiHandoffNetwork() {}

    @SuppressWarnings("deprecation")
    static Link read(Context context, boolean temporary) {
        try {
            WifiManager wifi = context.getApplicationContext().getSystemService(WifiManager.class);
            ConnectivityManager cm = context.getSystemService(ConnectivityManager.class);
            if (wifi == null || cm == null) return Link.UNKNOWN;
            int state = wifi.getWifiState();
            // Direct needs its radio on. A local-only hotspot can start with the station off.
            if (state == WifiManager.WIFI_STATE_DISABLED) return temporary ? Link.FREE : Link.OFF;
            if (state != WifiManager.WIFI_STATE_ENABLED) return Link.UNKNOWN;
            for (Network network : cm.getAllNetworks()) {
                NetworkCapabilities caps = cm.getNetworkCapabilities(network);
                if (caps != null && WifiHandoff.station(
                        caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI),
                        caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN),
                        caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_WIFI_P2P))) return Link.CONNECTED;
            }
            // A station can associate before DHCP exposes a Network. No SSID or BSSID needed.
            WifiInfo info = wifi.getConnectionInfo();
            if (info != null) {
                switch (info.getSupplicantState()) {
                    case AUTHENTICATING:
                    case ASSOCIATING:
                    case ASSOCIATED:
                    case FOUR_WAY_HANDSHAKE:
                    case GROUP_HANDSHAKE:
                    case COMPLETED:
                        return Link.CONNECTED;
                    default: break;
                }
            }
            return Link.FREE;
        } catch (RuntimeException unavailable) {
            return Link.UNKNOWN;
        }
    }
}
