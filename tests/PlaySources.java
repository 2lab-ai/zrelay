import com.sun.source.util.JavacTask;
import java.util.*;
import javax.tools.*;
/** Parse every Android Java source without claiming resolution of SDK types. */
public final class PlaySources {
    public static void main(String[] args) throws Exception {
        JavaCompiler compiler=ToolProvider.getSystemJavaCompiler();
        try(StandardJavaFileManager files=compiler.getStandardFileManager(null,null,null)){
            DiagnosticCollector<JavaFileObject> issues=new DiagnosticCollector<>();
            JavacTask t=(JavacTask)compiler.getTask(null,files,issues,Arrays.asList("-source","8","-proc:none"),null,files.getJavaFileObjectsFromStrings(Arrays.asList(args)));
            int count=0;
            for(Object unit:t.parse())count++;
            for(Diagnostic<?> d:issues.getDiagnostics())if(d.getKind()==Diagnostic.Kind.ERROR)throw new AssertionError(d);
            if(count!=args.length||count==0)throw new AssertionError(count);
            System.out.println("Syntax PASS: "+count+" Java files. Android symbol resolution requires the SDK.");
        }
    }
}
