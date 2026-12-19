package ai.twolab.relay;

import java.nio.charset.StandardCharsets;
import java.security.*;
import java.util.Base64;
import java.util.Locale;

/** Only signs a nonce inside our fixed, validated discovery protocol. */
final class DiscoveryProof {
    private final PrivateKey key;
    private final String descriptor, encodedKey;
    final String code, session;

    DiscoveryProof(KeyPair pair, String ip, int port, boolean launch, boolean full) throws GeneralSecurityException {
        key=pair.getPrivate();
        byte[] der=pair.getPublic().getEncoded();
        encodedKey=Base64.getEncoder().encodeToString(der);
        code=hex(MessageDigest.getInstance("SHA-256").digest(der),6).toUpperCase(Locale.ROOT);
        byte[] random=new byte[16];
        new SecureRandom().nextBytes(random);
        session=hex(random,16);
        // Signed flags. Bit 0 opens the setup page, bit 1 requests all-app routing.
        int flags=(launch?1:0)|(full?2:0);
        descriptor=" "+ip+" "+port+" "+session+" "+flags;
    }
    static String hex(byte[] a, int len){
        final String chars="0123456789abcdef";
        StringBuilder s=new StringBuilder(len*2);
        for(int i=0;i<len;i++)s.append(chars.charAt((a[i]>>4)&15)).append(chars.charAt(a[i]&15));
        return s.toString();
    }
    static boolean valid(byte[] buf,int len){
        if(len!=36||buf.length<len||buf[0]!='Z'||buf[1]!='R'||buf[2]!='1'||buf[3]!=' ')return false;
        for(int i=4;i<36;i++){
            byte c=buf[i];
            if((c<'a'||c>'f')&&(c<'0'||c>'9'))return false;
        }
        return true;
    }
    byte[] reply(byte[] buf, int len) throws GeneralSecurityException {
        return reply(buf,len,null);
    }
    byte[] reply(byte[] buf, int len, String approvedIp) throws GeneralSecurityException {
        if(!valid(buf,len))throw new IllegalArgumentException("Invalid discovery query");
        // ZRA is HTTP-only. Bind the proof to the observed socket peer without
        // carrying its address in the reply or accepting an address from a header.
        String statement=(approvedIp==null?"ZR1 ":"ZRA ")+new String(buf,4,32,StandardCharsets.US_ASCII)+descriptor;
        Signature sig=Signature.getInstance("SHA256withECDSA");
        sig.initSign(key);
        sig.update(statement.getBytes(StandardCharsets.US_ASCII));
        if(approvedIp!=null)sig.update((" "+approvedIp).getBytes(StandardCharsets.US_ASCII));
        return (statement+" "+encodedKey+" "+Base64.getEncoder().encodeToString(sig.sign()))
                .getBytes(StandardCharsets.US_ASCII);
    }
}
