package ai.twolab.relay;

import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;

/** Run with --zbar to round-trip each symbol through an independent scanner. */
public final class WifiJoinQrTest {
    private static final String ID="0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF";

    private static String repeat(char ch,int count){
        char[] chars=new char[count];
        Arrays.fill(chars,ch);
        return new String(chars);
    }

    private static void scan(boolean[][] grid,String expected) throws Exception {
        Process reader=new ProcessBuilder("zbarimg","--quiet","--raw","--set","qrcode.binary=1","-")
                .redirectError(ProcessBuilder.Redirect.INHERIT).start();
        int scale=5, size=scale*(grid.length+8);
        try(OutputStream out=reader.getOutputStream()){
            out.write(("P5\n"+size+" "+size+"\n255\n").getBytes(StandardCharsets.US_ASCII));
            byte[] row=new byte[size];
            for(int y=-4;y<grid.length+4;y++){
                Arrays.fill(row,(byte)255);
                if(y>=0 && y<grid.length)for(int x=0;x<grid.length;x++)
                    if(grid[y][x])Arrays.fill(row,(x+4)*scale,(x+5)*scale,(byte)0);
                for(int i=0;i<scale;i++)out.write(row);
            }
        }
        ByteArrayOutputStream bytes=new ByteArrayOutputStream();
        try(InputStream in=reader.getInputStream()){
            for(int value;(value=in.read())!=-1;)bytes.write(value);
        }
        if(reader.waitFor()!=0 || !Arrays.equals(bytes.toByteArray(),(expected+"\n").getBytes(StandardCharsets.UTF_8)))
            throw new AssertionError("independent scan failed, symbol size "+grid.length);
    }

    public static void main(String[] args) throws Exception {
        boolean decode=args.length==1 && "--zbar".equals(args[0]);
        assert WifiJoinQr.identity(false,false,"").equals("") : "manual profile";
        assert WifiJoinQr.identity(false,true,ID).equals("") : "no stale identity on manual profile";
        assert WifiJoinQr.identity(true,false,ID)==null : "wait for discovery";
        assert WifiJoinQr.identity(true,true,"")==null : "never show an unpinned automatic profile";
        assert ID.equals(WifiJoinQr.identity(true,true,ID));
        String escaped=WifiJoinQr.payload("a\\b;c:d,e\"f","a:b;c,d\\e\"f",ID);
        assert escaped.equals("WIFI:T:WPA;S:a\\\\b\\;c\\:d\\,e\\\"f;P:a\\:b\\;c\\,d\\\\e\\\"f;Z:"+ID+";;");
        assert WifiJoinQr.payload("DIRECT-xy","12345678","").equals("WIFI:T:WPA;S:DIRECT-xy;P:12345678;;");
        assert WifiJoinQr.guestPayload("DIRECT-xy","12345678").equals("WIFI:T:WPA;S:DIRECT-xy;P:12345678;;");
        assert WifiJoinQr.localUrl("192.168.49.1",8787,"/guest").equals("http://192.168.49.1:8787/guest");
        assert WifiJoinQr.localUrl("192.168.49.1",8787,"/proxy.pac").equals("http://192.168.49.1:8787/proxy.pac");
        assert WifiJoinQr.localUrl("10.0.0.1",65535,"/guest").equals("http://10.0.0.1:65535/guest");
        assert WifiJoinQr.localUrl("172.16.2.1",1024,"/proxy.pac").equals("http://172.16.2.1:1024/proxy.pac");
        for(String invalid:new String[]{null,"","host name","http://192.168.49.1","192.168.49.1/path",
                "192.168.49.1@outside.test","192.168.49.1\n","10.0.012.1","10.1.1.256","169.254.1.2",
                "172.15.0.1","172.32.0.1","8.8.8.8","127.0.0.1","localhost","192.168.1"}){
            try{WifiJoinQr.localUrl(invalid,8787,"/guest");throw new AssertionError("invalid local host");}
            catch(IllegalArgumentException expected){}
        }
        for(String invalid:new String[]{null,"","/guest?key=value","//outside.test","/other"}){
            try{WifiJoinQr.localUrl("192.168.49.1",8787,invalid);throw new AssertionError("invalid local path");}
            catch(IllegalArgumentException expected){}
        }
        for(int invalid:new int[]{-1,0,80,1023,65536}){
            try{WifiJoinQr.localUrl("192.168.49.1",invalid,"/guest");throw new AssertionError("invalid local port");}
            catch(IllegalArgumentException expected){}
        }
        for(String invalid:new String[]{"short",ID.substring(1),ID+"0",ID.substring(1)+"Q","bad;Z:"+ID}){
            try{WifiJoinQr.payload("DIRECT-xy","12345678",invalid);throw new AssertionError("invalid identity");}
            catch(IllegalArgumentException expected){}
        }
        for(String[] invalid:new String[][]{{"","12345678"},{"a",""},{"a","1234567"},{"a","1234\n5678"},
                {repeat('a',33),"12345678"},{"x",repeat('b',64)}}){
            try{WifiJoinQr.guestPayload(invalid[0],invalid[1]);throw new AssertionError("invalid credentials");}
            catch(IllegalArgumentException expected){}
        }
        String[] cases={
            WifiJoinQr.guestPayload("DIRECT-xy","12345678"),
            WifiJoinQr.guestPayload("폰;Wi-Fi","safe;:pass"),
            WifiJoinQr.localUrl("192.168.49.1",8787,"/guest"),
            WifiJoinQr.payload("DIRECT-xy","pass\\\\word:;\"hello,",""),
            WifiJoinQr.payload("DIRECT-xy-zRelay-demo",repeat('a',32),""),
            WifiJoinQr.payload("DIRECT-xy-zRelay-demo","1234567890abcdef",ID),
            WifiJoinQr.payload(repeat('a',32),repeat('c',63),ID),
            WifiJoinQr.payload(repeat(';',32),repeat('\\',63),ID),
            WifiJoinQr.payload("와이파이","12345678",ID),
            escaped
        };
        int sizes=0;
        for(String payload:cases){
            boolean[][] grid=WifiJoinQr.encode(payload);
            int side=grid.length;
            assert side>=21 && side<=65 && (side-17)%4==0;
            sizes|=1<<((side-17)/4);
            for(boolean[] row:grid)assert row.length==side;
            assert grid[0][0] && grid[0][side-1] && grid[side-1][0] && !grid[1][1];
            if(decode)scan(grid,payload);
        }
        assert Integer.bitCount(sizes)>=5 : "test short, ordinary and maximum-size QR messages";
        System.out.println("Wi-Fi QR PASS: "+cases.length+" symbols, escaping, identity and credential validation"+
                (decode?", independent scanner round trips":""));
    }
}
