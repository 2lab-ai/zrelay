package ai.twolab.relay;

import android.net.ConnectivityManager;
import android.net.IpPrefix;
import android.net.LinkProperties;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.os.SystemClock;
import android.system.ErrnoException;
import android.system.Os;
import android.system.OsConstants;
import android.system.StructPollfd;

import java.io.FileDescriptor;
import java.io.IOException;
import java.net.Inet4Address;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.SocketAddress;
import java.nio.channels.DatagramChannel;
import java.util.Arrays;

/** Bind each flow to the same Android network used to vet its numeric destination. */
final class AndroidTunnelUplink implements TunnelDatagrams.Uplink {
    private static final int ECHO_TIMEOUT_MS = 1800;
    private final ConnectivityManager cm;

    AndroidTunnelUplink(ConnectivityManager cm) {
        this.cm = cm;
    }

    private Network route(InetAddress target) throws IOException {
        Network network = cm == null ? null : cm.getActiveNetwork();
        NetworkCapabilities caps = network == null ? null : cm.getNetworkCapabilities(network);
        if (caps == null || !caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET))
            throw new IOException("No active internet network");
        LinkProperties link = cm.getLinkProperties(network);
        if (link == null) throw new IOException("Missing network properties");
        IpPrefix prefix = link.getNat64Prefix();
        if (Upstream.candidates(new InetAddress[]{target},
                prefix == null ? null : prefix.getAddress().getAddress(),
                prefix == null ? 0 : prefix.getPrefixLength()).length == 0)
            throw new IOException("Blocked tunnel destination");
        return network;
    }

    @Override public DatagramChannel open(InetAddress target, int port) throws IOException {
        if (port < 1 || port > 65535) throw new IOException("Invalid UDP port");
        try {
            Network network = route(target);
            DatagramChannel channel = DatagramChannel.open();
            boolean connected = false;
            try {
                network.bindSocket(channel.socket());
                channel.connect(new InetSocketAddress(target, port));
                connected = true;
                return channel;
            } finally {
                if (!connected) channel.close();
            }
        } catch (RuntimeException e) {
            throw new IOException("UDP network binding failed", e);
        }
    }

    @Override public byte[] echo(Inet4Address target, byte[] packet) throws IOException {
        if (packet == null || packet.length < 8 || packet.length > 65535 - 20 ||
                packet[0] != 8 || packet[1] != 0 || TunnelDatagrams.checksum(packet) != 0)
            return null;
        long deadline = SystemClock.elapsedRealtime() + ECHO_TIMEOUT_MS;
        FileDescriptor fd = null;
        try {
            Network network = route(target);
            // Android's unprivileged ping socket assigns a local identifier on send.
            int flags = OsConstants.SOCK_DGRAM | OsConstants.SOCK_NONBLOCK | OsConstants.SOCK_CLOEXEC;
            fd = Os.socket(OsConstants.AF_INET, flags, OsConstants.IPPROTO_ICMP);
            network.bindSocket(fd);
            if (Thread.currentThread().isInterrupted() || SystemClock.elapsedRealtime() >= deadline)
                return null;
            if (Os.sendto(fd, packet, 0, packet.length, 0, target, 0) != packet.length) return null;
            SocketAddress local = Os.getsockname(fd);
            if (!(local instanceof InetSocketAddress)) return null;
            int id = ((InetSocketAddress) local).getPort();
            if (id == 0) return null;
            StructPollfd poll = new StructPollfd();
            poll.fd = fd;
            poll.events = (short) OsConstants.POLLIN;
            StructPollfd[] fds = {poll};
            // One extra byte detects oversize datagrams even if recvfrom truncates them.
            byte[] buffer = new byte[packet.length + 1];
            InetSocketAddress source = new InetSocketAddress(0);
            while (!Thread.currentThread().isInterrupted()) {
                long left = deadline - SystemClock.elapsedRealtime();
                if (left <= 0) break;
                try {
                    if (Os.poll(fds, (int) left) <= 0 || (poll.revents & OsConstants.POLLIN) == 0)
                        break;
                    int length = Os.recvfrom(fd, buffer, 0, buffer.length, 0, source);
                    if (SystemClock.elapsedRealtime() >= deadline) break;
                    if (length != packet.length || !target.equals(source.getAddress())) continue;
                    byte[] reply = checkedReply(packet, buffer, id);
                    if (reply != null) return reply;
                } catch (ErrnoException e) {
                    if (e.errno != OsConstants.EINTR && e.errno != OsConstants.EAGAIN) throw e;
                }
            }
            return null;
        } catch (ErrnoException | RuntimeException e) {
            throw new IOException("ICMP echo unavailable", e);
        } finally {
            if (fd != null) try { Os.close(fd); } catch (ErrnoException ignored) {}
        }
    }

    private static byte[] checkedReply(byte[] request, byte[] buffer, int id) {
        if (buffer[0] != 0 || buffer[1] != 0 || buffer[4] != (byte) (id >>> 8) ||
                buffer[5] != (byte) id) return null;
        // The sequence number and every payload byte must match the original echo.
        for (int i = 6; i < request.length; i++)
            if (buffer[i] != request[i]) return null;
        byte[] reply = Arrays.copyOf(buffer, request.length);
        if (TunnelDatagrams.checksum(reply) != 0) return null;
        reply[4] = request[4];
        reply[5] = request[5];
        reply[2] = reply[3] = 0;
        int sum = TunnelDatagrams.checksum(reply);
        reply[2] = (byte) (sum >>> 8);
        reply[3] = (byte) sum;
        return reply;
    }
}
