package ai.twolab.relay;

import android.os.Bundle;
import android.widget.TextView;
import java.io.*;
import java.nio.charset.StandardCharsets;

/** Offline reader for the same documents distributed with the source. */
public final class ManifestoActivity extends RelayScreen {
    static final String PRIVACY = "ai.twolab.relay.PRIVACY";

    @Override protected void onCreate(Bundle state) {
        super.onCreate(state);
        boolean privacy=getIntent().getBooleanExtra(PRIVACY,false);
        heading(privacy?tr("Privacy policy","개인정보 처리방침"):tr("Our manifesto","사용자 권리 선언"));
        String file=privacy?(korean?"privacy-ko.txt":"privacy-en.txt"):(korean?"MANIFESTO.ko.md":"MANIFESTO.md");
        try(BufferedReader doc=new BufferedReader(new InputStreamReader(
                getAssets().open(file),StandardCharsets.UTF_8))){
            // The first line of the policy is the title of this screen.
            if(privacy)doc.readLine();
            for(String s;(s=doc.readLine())!=null;){
                if(s.isEmpty())continue;
                boolean title=privacy?s.length()<65 && !s.contains("·"):s.startsWith("#");
                if(title)text(content,s.replaceFirst("^#+ ",""),s.startsWith("# ")?27:20,ink,true,content.getChildCount()==0?8:28);
                else {
                    TextView para=text(content,s,16,ink,s.startsWith("“")&&s.endsWith("”"),8);
                    para.setLineSpacing(dp(5),1f);
                    para.setAccessibilityHeading(false);
                    selectable(para);
                }
            }
        }catch(IOException ex){text(content,tr("Document unavailable.","문서를 열 수 없습니다."),16,ink,false,8);}
    }
}
