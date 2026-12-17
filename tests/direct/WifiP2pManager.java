package android.net.wifi.p2p;

import android.content.Context;
import android.os.Handler;
import android.os.Looper;
import java.util.ArrayDeque;

/** Queue callbacks separately from handler messages so a test can deliver a stale reply. */
public final class WifiP2pManager {
    public static final int BUSY = 2;
    public interface GroupInfoListener { void onGroupInfoAvailable(WifiP2pGroup group); }
    public interface ActionListener { void onSuccess(); void onFailure(int reason); }
    public interface ChannelListener { void onChannelDisconnected(); }

    public static final class Channel {
        public boolean closed;
        public ChannelListener lost;

        public void close() {
            if (closed) throw new AssertionError("double close");
            closed = true;
        }
    }

    public Channel channel;
    public int removed, created;
    public ActionListener create;
    public WifiP2pConfig launched;
    public RuntimeException exception;
    public final ArrayDeque<GroupInfoListener> queries = new ArrayDeque<>();

    public Channel initialize(Context context, Looper looper, ChannelListener lost) {
        channel = new Channel();
        channel.lost = lost;
        return channel;
    }

    public void requestGroupInfo(Channel c, GroupInfoListener callback) {
        if (c.closed) throw new AssertionError("query on closed channel");
        if (exception != null) {
            RuntimeException x = exception;
            exception = null;
            throw x;
        }
        queries.add(callback);
    }

    public void answer(WifiP2pGroup group) {
        queries.remove().onGroupInfoAvailable(group);
        Handler.advance(0);
    }

    public void createGroup(Channel c, WifiP2pConfig cfg, ActionListener action) {
        if (c.closed) throw new AssertionError("create on closed channel");
        created++;
        create = action;
        launched = cfg;
    }

    public void removeGroup(Channel c, ActionListener action) {
        if (c.closed) throw new AssertionError("remove on closed channel");
        removed++;
        action.onSuccess();
    }
}
