package ai.twolab.relay;
import java.io.*;
import java.net.*;
public final class PlaybackPhone {
    public static void main(String[] args) throws Exception {
        Inet4Address loop = (Inet4Address) InetAddress.getByName("127.0.0.1");
        LocalProxy.Gate gate = new LocalProxy.Gate() {
            public boolean local(String ip) { return "127.0.0.1".equals(ip); }
            public boolean allowed(String ip) { return local(ip); }
            public LocalProxy.State status(String ip, boolean register) { return LocalProxy.State.APPROVED; }
            public void bytes(String ip, long sent, long received) { }
        };
        try (LocalProxy proxy = new LocalProxy(loop, 0, gate, (host, port) -> {
            if ("media.invalid".equals(host) && port == 80) return new Socket(loop, Integer.parseInt(args[0]));
            if ("chzzk.naver.com".equals(host) && port == 443) {
                for (InetAddress target : InetAddress.getAllByName(host)) {
                    if (!(target instanceof Inet4Address) || !NetworkPolicy.publicIP(target)) continue;
                    Socket s = new Socket();
                    try { s.connect(new InetSocketAddress(target,443),4000); return s; }
                    catch (IOException e) { s.close(); }
                }
            }
            throw new IOException("Outside fixture scope");
        },true,true,false,128,null,ConnectDownloads.NONE,true,null,null)) {
            System.out.println(proxy.port());
            System.out.flush();
            System.in.read();
        }
    }
}