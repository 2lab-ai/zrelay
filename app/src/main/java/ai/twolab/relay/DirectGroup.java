package ai.twolab.relay;

import android.content.Context;
import android.net.wifi.WifiManager;
import android.net.wifi.p2p.WifiP2pConfig;
import android.net.wifi.p2p.WifiP2pGroup;
import android.net.wifi.p2p.WifiP2pManager;
import android.os.Handler;
import android.os.Looper;
import java.net.NetworkInterface;
import java.net.SocketException;
import java.util.concurrent.Executor;
import java.util.function.Consumer;
import java.util.function.IntConsumer;
import java.util.function.Predicate;

/** One user-started Wi-Fi Direct group. All calls and callbacks run on the main looper. */
final class DirectGroup implements AutoCloseable {
    enum Fault { CLOSING, WIFI_OFF, SLOW, CHANGED, PERMISSION, BUSY, UNAVAILABLE }

    interface Listener {
        void ready(String name, String iface);
        void failed(Fault fault);
        void channelLost();
    }

    // A rapid restart must not let cleanup of the previous group remove the new one.
    private static DirectGroup active;
    private final Handler main = new Handler(Looper.getMainLooper());
    private final Context context;
    private final Listener listener;
    private final Executor worker;
    private final Predicate<String> inactive;
    private WifiP2pManager manager;
    private WifiP2pManager.Channel channel;
    private String name, pass, iface;
    private boolean creating, accepted, closing;
    private int query;

    DirectGroup(Context context, Listener listener, Executor worker) {
        this(context, listener, worker, name -> {
            try {
                NetworkInterface link = NetworkInterface.getByName(name);
                return link == null || !link.isUp();
            } catch (SocketException | SecurityException unavailable) {
                return false; // A lookup error is no proof of an inactive interface.
            }
        });
    }

    DirectGroup(Context context, Listener listener, Executor worker, Predicate<String> inactive) {
        this.worker = worker;
        this.inactive = inactive;
        this.context = context.getApplicationContext();
        this.listener = listener;
    }

    void start(String name, String pass, boolean recovering) {
        if (closing || channel != null) return;
        if (active != null) {
            fail(Fault.CLOSING);
            return;
        }
        active = this;
        this.name = name;
        this.pass = pass;
        try {
            manager = context.getSystemService(WifiP2pManager.class);
            if (manager == null) { unavailable(); return; }
            WifiManager wifi = context.getSystemService(WifiManager.class);
            if (wifi == null || !wifi.isWifiEnabled()) {
                fail(Fault.WIFI_OFF);
                return;
            }
            WifiP2pConfig config = new WifiP2pConfig.Builder()
                    .setNetworkName(name).setPassphrase(pass).build();
            channel = manager.initialize(context, main.getLooper(), () -> {
                if (closing) { release(); return; }
                closing = true;
                release();
                listener.channelLost();
            });
            if (channel == null) { unavailable(); return; }
            main.postDelayed(this::timedOut, 45000);
            initial(config, recovering, null);
        } catch (RuntimeException e) { error(e); }
    }

    private void timedOut() {
        fail(Fault.SLOW);
    }

    private void initial(WifiP2pConfig config, boolean recovering, String previous) {
        if (closing || channel == null) return;
        int id = ++query;
        try {
            manager.requestGroupInfo(channel, existing -> {
                if (closing || channel == null || id != query) return;
                if (existing == null) { create(config); return; }
                // Android can report an old group after its virtual interface disappears.
                // Neither an empty client list nor a matching name proves ownership.
                String candidate = existing.getInterface();
                if (!existing.isGroupOwner() || !name.equals(existing.getNetworkName())
                        || !pass.equals(existing.getPassphrase()) || candidate == null || candidate.isEmpty()
                        || (previous != null && !previous.equals(candidate))) {
                    busy();
                    return;
                }
                boolean empty = existing.getClientList() != null && existing.getClientList().isEmpty();
                worker.execute(() -> {
                    boolean down = inactive.test(candidate);
                    main.post(() -> {
                        if (closing || channel == null || id != query) return;
                        if (down && empty) {
                            if (previous == null) {
                                main.postDelayed(() -> initial(config, recovering, candidate), 1000);
                            } else {
                                // Ask Android to create the saved network, never issue removeGroup
                                // for a stale snapshot. A busy radio may still decline the request.
                                create(config);
                            }
                            return;
                        }
                        if (!recovering || down) { busy(); return; }
                        accepted = true;
                        iface = candidate;
                        main.removeCallbacksAndMessages(null);
                        listener.ready(name, iface);
                    });
                });
            });
        } catch (RuntimeException e) { error(e); }
    }

    private void create(WifiP2pConfig config) {
        if (closing || channel == null) return;
        try {
            if (!context.getSystemService(WifiManager.class).isWifiEnabled()) {
                unavailable();
                return;
            }
            creating = true;
            manager.createGroup(channel, config, new WifiP2pManager.ActionListener() {
                @Override public void onSuccess() {
                    if (channel == null) return;
                    creating = false;
                    accepted = true; // Android accepted the request. The group may not exist yet.
                    inspect();
                }
                @Override public void onFailure(int reason) {
                    creating = false;
                    if (closing) release();
                    else if (reason == WifiP2pManager.BUSY) busy();
                    else unavailable();
                }
            });
        } catch (RuntimeException e) {
            creating = false;
            error(e);
        }
    }

    private void inspect() {
        if (channel == null) return;
        final int id = ++query;
        try {
            manager.requestGroupInfo(channel, group -> {
                if (id != query || channel == null) return;
                if (group == null || group.getInterface() == null || group.getInterface().isEmpty()) {
                    if (closing && iface != null) release();
                    else main.postDelayed(this::inspect, 250);
                    return;
                }
                String actual = group.getPassphrase();
                if (!group.isGroupOwner() || !name.equals(group.getNetworkName())
                        || (iface != null && !iface.equals(group.getInterface()))
                        || (actual != null && !actual.isEmpty() && !pass.equals(actual))) {
                    // Never issue a global removeGroup for a different or unverified session.
                    accepted = false;
                    if (closing) release();
                    else fail(Fault.CHANGED);
                    return;
                }
                if (closing) { remove(); return; }
                String candidate = group.getInterface();
                worker.execute(() -> {
                    boolean down = inactive.test(candidate);
                    main.post(() -> {
                        if (closing || channel == null || id != query) return;
                        if (down) { main.postDelayed(this::inspect, 500); return; }
                        main.removeCallbacksAndMessages(null);
                        iface = candidate;
                        listener.ready(name, iface);
                    });
                });
            });
        } catch (RuntimeException e) {
            if (closing) release();
            else error(e);
        }
    }

    /** Devices on the group, whether or not they have contacted zRelay. A negative count means unknown. */
    void joined(IntConsumer result) {
        if (closing || channel == null) { result.accept(-1); return; }
        try {
            manager.requestGroupInfo(channel, group -> result.accept(
                    group == null || !group.isGroupOwner() || group.getClientList() == null ? -1 : group.getClientList().size()));
        } catch (RuntimeException unavailable) { result.accept(-1); }
    }

    /** Check ownership on the original channel. No client count is required.
     * An empty client list is perfectly normal on an idle group owner. */
    void check(Consumer<LinkGuard.State> result) {
        if (closing || channel == null) { result.accept(LinkGuard.State.CHANNEL_LOST); return; }
        final int id = ++query;
        Runnable timeout = () -> {
            if (closing || id != query) return;
            ++query;
            result.accept(LinkGuard.State.QUERY_FAILED);
        };
        main.postDelayed(timeout, 3000);
        try {
            manager.requestGroupInfo(channel, group -> {
                if (closing || id != query) return;
                main.removeCallbacks(timeout);
                ++query;
                if (group == null) { result.accept(LinkGuard.State.GROUP_MISSING); return; }
                if (group.getInterface() == null || group.getInterface().isEmpty()
                        || group.getNetworkName() == null || group.getNetworkName().isEmpty()) {
                    result.accept(LinkGuard.State.QUERY_FAILED);
                    return;
                }
                String actual = group.getPassphrase();
                if (!group.isGroupOwner() || !name.equals(group.getNetworkName())
                        || !iface.equals(group.getInterface())
                        || (actual != null && !actual.isEmpty() && !pass.equals(actual))) {
                    accepted = false; // Never remove a foreign group.
                    result.accept(LinkGuard.State.OTHER_NETWORK);
                    return;
                }
                result.accept(LinkGuard.State.HEALTHY);
            });
        } catch (SecurityException revoked) {
            main.removeCallbacks(timeout);
            result.accept(LinkGuard.State.PERMISSION_LOST);
        } catch (RuntimeException transientFailure) {
            main.removeCallbacks(timeout);
            result.accept(LinkGuard.State.QUERY_FAILED);
        }
    }

    // No global removeGroup on channel loss. A new channel must independently
    // prove ownership with the saved SSID and passphrase before reattaching.
    void detach() {
        closing = true;
        release();
    }

    @Override public void close() {
        if (closing) return;
        closing = true;
        main.removeCallbacksAndMessages(null);
        if (channel == null || (!creating && !accepted)) { release(); return; }
        // Let an already submitted createGroup finish, even after Stop. Recheck ownership
        // immediately before removal. A missing system callback cannot hold this channel forever.
        main.postDelayed(this::release, 5000);
        if (accepted) inspect();
    }

    private void remove() {
        try {
            manager.removeGroup(channel, new WifiP2pManager.ActionListener() {
                @Override public void onSuccess() { release(); }
                @Override public void onFailure(int reason) { release(); }
            });
        } catch (RuntimeException e) { release(); }
    }

    private void release() {
        main.removeCallbacksAndMessages(null);
        ++query;
        WifiP2pManager.Channel old = channel;
        channel = null;
        pass = null;
        if (active == this) active = null;
        if (old != null) try { old.close(); } catch (RuntimeException ignored) {}
    }

    private void error(RuntimeException e) {
        if (e instanceof SecurityException) {
            fail(Fault.PERMISSION);
        } else unavailable();
    }

    private void busy() {
        fail(Fault.BUSY);
    }

    private void unavailable() {
        fail(Fault.UNAVAILABLE);
    }

    private void fail(Fault fault) {
        if (closing) return;
        close();
        listener.failed(fault);
    }
}
