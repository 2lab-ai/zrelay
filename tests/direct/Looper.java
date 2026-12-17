package android.os;
public final class Looper {
    static final Looper instance=new Looper();
    public static Looper getMainLooper(){return instance;}
}
