package ai.twolab.relay;

import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Paths;
import java.util.ArrayList;
import java.util.List;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/** Rules for the words and buttons of every phone screen, read from the source because a host has no Android views. */
public final class ScreenTextTest {
    private static final String ROOT="app/src/main/java/ai/twolab/relay/";
    private static final String[] SCREENS={"RelayScreen","MainActivity","RequestPanel","AddDeviceActivity","DetailsActivity",
            "SettingsActivity","HistoryActivity","ConsentActivity","ManifestoActivity","DimActivity"};
    private static final String[] WORDS={"RelayService","Trouble","HomeState"};

    private static String source(String name) throws Exception {
        return new String(Files.readAllBytes(Paths.get(ROOT+name+".java")),StandardCharsets.UTF_8);
    }

    /** The code without comments. With strings, only what stands between quotes. */
    static List<String> strings(String code,StringBuilder rest) {
        List<String> all=new ArrayList<>();
        for(int i=0;i<code.length();i++){
            char c=code.charAt(i);
            if(code.startsWith("//",i)){while(i<code.length()&&code.charAt(i)!='\n')i++;rest.append('\n');continue;}
            if(code.startsWith("/*",i)){i=code.indexOf("*/",i)+1;continue;}
            if(c!='"'&&c!='\''){rest.append(c);continue;}
            int from=++i;
            while(code.charAt(i)!=c)i+=code.charAt(i)=='\\'?2:1;
            if(c=='"'){all.add(code.substring(from,i));rest.append("\"\"");}
            else rest.append("' '");
        }
        return all;
    }

    private static int count(String code,String call) {
        int n=0;
        for(int i=code.indexOf(call);i>=0;i=code.indexOf(call,i+1))n++;
        return n;
    }

    public static void main(String[] args) throws Exception {
        List<String> wrong=new ArrayList<>();
        Pattern joined=Pattern.compile("\\s[·|•/](\\s|$)|^[·|•/]\\s"), caps=Pattern.compile("[A-Z]{4,} [A-Z]{2,}");
        int texts=0;
        for(int i=0;i<SCREENS.length+WORDS.length;i++){
            boolean screen=i<SCREENS.length;
            String name=screen?SCREENS[i]:WORDS[i-SCREENS.length];
            StringBuilder code=new StringBuilder();
            for(String text:strings(source(name),code)){
                texts++;
                if(joined.matcher(text).find())wrong.add(name+" joins two facts: \""+text+"\"");
                if(caps.matcher(text).find())wrong.add(name+" shouts: \""+text+"\"");
            }
            if(!screen)continue;
            // A view and each of its sheets have one place that draws a filled button.
            String[] parts=code.toString().split("new Sheet\\(");
            for(int p=0;p<parts.length;p++){
                int filled=count(parts[p]," primary(")+count(parts[p],".primary(")-count(parts[p],"Button primary(");
                if(filled>1)wrong.add(name+(p==0?"":" sheet "+p)+" can show "+filled+" filled buttons");
            }
            if(!name.equals("RelayScreen")&&Pattern.compile("\\bink, (surface|paper), ").matcher(code).find())
                wrong.add(name+" fills a button by hand");
            Matcher icon=Pattern.compile("\\bicon\\([^;{]*?,\\s*null,\\s*v ->").matcher(code);
            if(icon.find())wrong.add(name+" has a symbol to tap without words for a screen reader");
        }
        assert strings("a(\"x \\\" y\"); // \"no\"\n/* \"no\" */ 'c' \"z\"",new StringBuilder()).size()==2;
        assert wrong.isEmpty() : wrong.size()+" findings\n"+String.join("\n",wrong);
        assert texts>300 : texts;
        System.out.println("Screen text PASS: "+texts+" strings of "+SCREENS.length+" screens, no joined facts, one filled button, spoken symbols");
    }
}
