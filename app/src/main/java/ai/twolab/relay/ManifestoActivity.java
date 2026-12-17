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
        text(head,tr("Manifesto","권리 선언"),23,INK,true,0);
        button(head,tr("Done","닫기"),SOFT,GREEN,v->finish());
        try(BufferedReader doc=new BufferedReader(new InputStreamReader(
                getAssets().open(korean?"MANIFESTO.ko.md":"MANIFESTO.md"),StandardCharsets.UTF_8))){
            LinearLayout section=block(content,INK,4);
            boolean intro=true;
            for(String s;(s=doc.readLine())!=null;){
                if(s.isEmpty())continue;
                if(s.startsWith("# ")){text(section,s.substring(2),26,MINT,true,0);continue;}
                if(s.startsWith("## ")){
                    section=block(content,WHITE,14);intro=false;
                    text(section,s.substring(3),19,GREEN,true,0);continue;
                }
                TextView para=text(section,s,16,intro?WHITE:INK,false,12);
                para.setLineSpacing(dp(4),1f);para.setTextIsSelectable(true);
            }
        }catch(IOException ex){text(content,tr("Document unavailable.","문서를 열 수 없습니다."),16,WARN,false,8);}
    }
}
