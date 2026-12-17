package ai.twolab.relay;

import android.os.Bundle;
import android.widget.LinearLayout;
import android.widget.TextView;
import java.io.*;
import java.nio.charset.StandardCharsets;

/** Offline reader for the same documents distributed with the source. */
public final class ManifestoActivity extends RelayScreen {
    @Override protected void onCreate(Bundle state) {
        super.onCreate(state);
        text(head,tr("Manifesto","권리 선언"),23,ink,true,0);
        button(head,tr("Done","닫기"),soft,ink,v->finish());
        try(BufferedReader doc=new BufferedReader(new InputStreamReader(
                getAssets().open(korean?"MANIFESTO.ko.md":"MANIFESTO.md"),StandardCharsets.UTF_8))){
            LinearLayout section=block(content,BLACK,4);
            boolean intro=true;
            for(String s;(s=doc.readLine())!=null;){
                if(s.isEmpty())continue;
                if(s.startsWith("# ")){text(section,s.substring(2),27,WHITE,true,0);continue;}
                if(s.startsWith("## ")){
                    section=block(content,surface,14);intro=false;
                    text(section,s.substring(3),20,ink,true,0);continue;
                }
                boolean quoted=s.startsWith("“")&&s.endsWith("”");
                TextView para=text(section,s,quoted?18:16,intro?WHITE:ink,quoted,quoted?18:14);
                para.setLineSpacing(dp(quoted?5:6),1f);
                para.setTextIsSelectable(true);
                para.setAccessibilityHeading(false);
                if(quoted) {
                    para.setPadding(dp(14),dp(8),dp(14),dp(8));
                    para.setBackground(bg(intro?0xff292929:soft,9));
                }
            }
        }catch(IOException ex){text(content,tr("Document unavailable.","문서를 열 수 없습니다."),16,ink,false,8);}
    }
}
