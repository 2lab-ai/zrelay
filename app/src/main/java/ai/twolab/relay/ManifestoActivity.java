package ai.twolab.relay;

import android.os.Bundle;
import android.widget.LinearLayout;
import android.widget.TextView;
import java.io.*;
import java.nio.charset.StandardCharsets;

/** Offline reader for the same documents distributed with the source. */
public final class ManifestoActivity extends RelayScreen {
    static final String PRIVACY = "ai.twolab.relay.PRIVACY";

    @Override protected void onCreate(Bundle state) {
        super.onCreate(state);
        boolean privacy=getIntent().getBooleanExtra(PRIVACY,false);
        text(head,privacy?tr("Privacy policy","개인정보 처리방침"):tr("Manifesto","권리 선언"),23,ink,true,0);
        button(head,tr("Done","닫기"),soft,ink,v->finish());
        String file=privacy?(korean?"privacy-ko.txt":"privacy-en.txt"):(korean?"MANIFESTO.ko.md":"MANIFESTO.md");
        try(BufferedReader doc=new BufferedReader(new InputStreamReader(
                getAssets().open(file),StandardCharsets.UTF_8))){
            LinearLayout section=block(content,BLACK,4);
            LinearLayout header=section;
            boolean intro=true;
            for(String s;(s=doc.readLine())!=null;){
                if(s.isEmpty())continue;
                if(privacy){
                    if(intro){
                        text(section,s,21,WHITE,true,0);
                        intro=false;
                    }else if(s.length()<65 && !s.contains("·")){
                        section=block(content,surface,14);
                        text(section,s,19,ink,true,0);
                    }else{
                        text(section,s,15,section==header?WHITE:ink,false,12)
                                .setTextIsSelectable(true);
                    }
                    continue;
                }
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
