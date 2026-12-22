package ai.twolab.relay;

import android.graphics.Canvas;
import android.graphics.Color;
import android.graphics.Paint;
import android.view.View;
import java.util.Arrays;

/** Integer pixels per module, a four-module white border, no bitmap, file or network. */
final class QrView extends View {
    private final Paint ink = new Paint();
    private final int side;
    private boolean[][] modules;

    QrView(RelayScreen owner, int side, String label) {
        super(owner);
        this.side = owner.dp(side);
        ink.setColor(Color.BLACK);
        setForceDarkAllowed(false);
        setSaveEnabled(false);
        setContentDescription(label);
        setBackground(owner.bg(Color.WHITE, 16));
        setClipToOutline(true);
    }

    boolean encode(String payload) {
        clear();
        try {
            modules = WifiJoinQr.encode(payload);
            invalidate();
            return true;
        } catch (IllegalArgumentException | IllegalStateException invalid) {
            return false;
        }
    }

    void clear() {
        if (modules != null) for (boolean[] row : modules) Arrays.fill(row, false);
        modules = null;
        invalidate();
    }

    @Override protected void onMeasure(int widthSpec, int heightSpec) {
        int size = Math.min(MeasureSpec.getSize(widthSpec), side);
        setMeasuredDimension(size, size);
    }

    @Override protected void onDraw(Canvas canvas) {
        if (modules == null) return;
        int count = modules.length, cell = Math.min(getWidth(), getHeight()) / (count + 8);
        int left = (getWidth() - count * cell) / 2, top = (getHeight() - count * cell) / 2;
        for (int row = 0; row < count; row++) for (int col = 0; col < count; col++) if (modules[row][col]) {
            int x = left + col * cell, y = top + row * cell;
            canvas.drawRect(x, y, x + cell, y + cell, ink);
        }
    }
}
