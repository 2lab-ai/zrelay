package android.os;

import java.util.Comparator;
import java.util.PriorityQueue;
import java.util.Queue;

/** Deterministic, single-looper clock. Time advances only when a test calls advance(). */
public final class Handler {
    private static long now, seq;
    private static final Queue<Task> pending = new PriorityQueue<>(
            Comparator.comparingLong((Task t) -> t.at).thenComparingLong(t -> t.id));

    private static final class Task {
        final long at, id;
        final Handler h;
        final Runnable r;

        Task(Handler h, Runnable r, long delta) {
            this.r = r;
            this.h = h;
            this.at = now + delta;
            this.id = seq++;
        }
    }

    public Handler(Looper loop) {}
    public Looper getLooper() { return Looper.getMainLooper(); }
    public void removeCallbacks(Runnable r) { pending.removeIf(t -> t.h == this && t.r == r); }

    public void removeCallbacksAndMessages(Object arg) {
        if (arg != null) throw new AssertionError();
        pending.removeIf(t -> t.h == this);
    }

    public boolean post(Runnable r) { return postDelayed(r, 0); }

    public boolean postDelayed(Runnable r, long delta) {
        pending.add(new Task(this, r, delta));
        return true;
    }

    public static void advance(long delta) {
        long end = now + delta;
        while (!pending.isEmpty() && pending.peek().at <= end) {
            Task t = pending.remove();
            now = t.at;
            t.r.run();
        }
        now = end;
    }

    public static boolean idle() { return pending.isEmpty(); }
}
