package ai.twolab.relay;

import android.content.Context;
import android.graphics.Canvas;
import android.graphics.Paint;
import android.graphics.Path;
import android.view.View;

/** The last minute of both directions on one scale. The numbers above it say the same to a screen reader. */
final class FlowView extends View {
    // A trickle must not look like a full line.
    private static final long LEAST = 100_000;
    private final Paint line = new Paint(Paint.ANTI_ALIAS_FLAG), area = new Paint(Paint.ANTI_ALIAS_FLAG), ground = new Paint();
    private final Path path = new Path();
    private final int[] colors;
    private long[][] flow = new long[2][SessionMeter.Recent.SECONDS];

    /** Colors for received and sent bytes, then for the ground line. */
    FlowView(Context context, int down, int up, int rest) {
        super(context);
        colors = new int[]{down, up};
        float dp = getResources().getDisplayMetrics().density;
        line.setStyle(Paint.Style.STROKE);
        line.setStrokeWidth(2 * dp);
        line.setStrokeJoin(Paint.Join.ROUND);
        line.setStrokeCap(Paint.Cap.ROUND);
        area.setColor(down);
        area.setAlpha(26);
        ground.setColor(rest);
        ground.setStrokeWidth(dp);
        setImportantForAccessibility(IMPORTANT_FOR_ACCESSIBILITY_NO);
    }

    void show(long[][] flow) {
        this.flow = flow;
        invalidate();
    }

    @Override protected void onDraw(Canvas canvas) {
        float pad = line.getStrokeWidth(), base = getHeight() - pad, high = base - pad, step = (getWidth() - 2 * pad) / (flow[0].length - 1);
        long most = LEAST;
        for (long[] way : flow) for (long n : way) most = Math.max(most, n);
        canvas.drawLine(0, base, getWidth(), base, ground);
        for (int way = 0; way < 2; way++) {
            long moved = 0;
            for (long n : flow[way]) moved += n;
            if (moved == 0) continue;
            path.rewind();
            for (int i = 0; i < flow[way].length; i++) {
                float x = pad + i * step, y = base - high * flow[way][i] / most;
                if (i == 0) path.moveTo(x, y); else path.lineTo(x, y);
            }
            line.setColor(colors[way]);
            canvas.drawPath(path, line);
            if (way != 0) continue;
            path.lineTo(pad + (flow[way].length - 1) * step, base);
            path.lineTo(pad, base);
            path.close();
            canvas.drawPath(path, area);
        }
    }
}
