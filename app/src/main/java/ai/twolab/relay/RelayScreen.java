package ai.twolab.relay;

import android.app.Activity;
import android.app.Dialog;
import android.content.ActivityNotFoundException;
import android.content.ClipData;
import android.content.ClipDescription;
import android.content.ClipboardManager;
import android.content.Context;
import android.content.Intent;
import android.content.res.ColorStateList;
import android.graphics.Color;
import android.graphics.Insets;
import android.graphics.Typeface;
import android.graphics.drawable.Drawable;
import android.graphics.drawable.GradientDrawable;
import android.graphics.drawable.RippleDrawable;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.PersistableBundle;
import android.os.PowerManager;
import android.os.SystemClock;
import android.provider.Settings;
import android.view.Gravity;
import android.view.MotionEvent;
import android.view.View;
import android.view.ViewGroup;
import android.view.Window;
import android.view.WindowInsets;
import android.view.WindowManager;
import android.widget.Button;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.Switch;
import android.widget.TextView;
import android.widget.Toast;
import java.util.HashSet;
import java.util.Locale;
import java.util.Set;
import java.util.UUID;
import java.util.function.Supplier;

/** The frame every screen shares: a title row, scrolling content and a dock for the main action. */
abstract class RelayScreen extends Activity {
    int ink, paper, surface, muted, soft;
    LinearLayout head, content, dock;
    ScrollView scroll;
    boolean korean;

    // Every screen shares it, so each reason lights the screen once and no screen takes a tap meant for the one before.
    static final HomeState.Dimmer dimmer = new HomeState.Dimmer();

    // Every zRelay screen above the home screen, by a name that survives a rotation.
    private static final Set<String> above = new HashSet<>();
    private String screen;
    static boolean othersOpen() { return !above.isEmpty(); }

    final String tr(String en, String ko) { return korean ? ko : en; }
    int dp(float n) { return Math.round(n * getResources().getDisplayMetrics().density); }
    boolean largeText() { return getResources().getConfiguration().fontScale >= 1.3f; }
    /** Side-by-side controls stack when the text is large and the screen is narrow. */
    boolean stacked() { return largeText() && getResources().getConfiguration().screenWidthDp < 480; }
    /** A phone on its side. The dock then takes one row, so the text above it keeps its place. */
    boolean low() { return getResources().getConfiguration().screenHeightDp < 480; }

    static String size(long bytes) {
        if (bytes < 1000) return bytes + " B";
        String[] units = {"kB", "MB", "GB", "TB"};
        int i = 0;
        double v = bytes / 1000d;
        while (v >= 999.95 && i < units.length - 1) { v /= 1000; i++; }
        return String.format(Locale.ROOT, v < 100 ? "%.1f %s" : "%.0f %s", v, units[i]);
    }

    @Override protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        screen = saved == null ? UUID.randomUUID().toString() : saved.getString("screen", "");
        if (!(this instanceof MainActivity)) above.add(screen);
        korean = RelaySettings.isKorean(this);
        ink = getColor(R.color.ink);
        paper = getColor(R.color.paper);
        surface = getColor(R.color.surface);
        muted = getColor(R.color.muted);
        soft = getColor(R.color.soft);
        getWindow().setDecorFitsSystemWindows(false);
        LinearLayout frame = new LinearLayout(this);
        frame.setOrientation(LinearLayout.VERTICAL);
        frame.setBackgroundColor(paper);
        frame.setGravity(Gravity.CENTER_HORIZONTAL);
        frame.setOnApplyWindowInsetsListener((v, all) -> {
            Insets pad = all.getInsets(WindowInsets.Type.systemBars() | WindowInsets.Type.displayCutout()
                    | WindowInsets.Type.ime());
            v.setPadding(pad.left, pad.top, pad.right, pad.bottom);
            return all;
        });
        head = row(frame, false, 0);
        head.setPadding(dp(8), dp(6), dp(12), dp(6));
        head.setMinimumHeight(dp(60));
        scroll = new ScrollView(this);
        scroll.setFillViewport(true);
        frame.addView(scroll, new LinearLayout.LayoutParams(-1, 0, 1));
        content = new LinearLayout(this);
        content.setOrientation(LinearLayout.VERTICAL);
        content.setPadding(dp(20), dp(4), dp(20), dp(24));
        scroll.addView(content, new ScrollView.LayoutParams(-1, -2));
        dock = row(frame, true, 0);
        dock.setPadding(dp(20), dp(12), dp(20), dp(12));
        dock.setVisibility(View.GONE);
        frame.addOnLayoutChangeListener((v, l, t, r, b, ol, ot, or, ob) -> {
            int w = Math.min(r - l - v.getPaddingLeft() - v.getPaddingRight(), dp(600));
            for (View child : new View[]{head, scroll, dock}) if (w > 0 && child.getLayoutParams().width != w) {
                ViewGroup.LayoutParams p = child.getLayoutParams();
                p.width = w;
                child.post(() -> child.setLayoutParams(p));
            }
        });
        setContentView(frame);
    }

    @Override protected void onSaveInstanceState(Bundle state) {
        super.onSaveInstanceState(state);
        state.putString("screen", screen);
    }

    @Override protected void onDestroy() {
        if (isFinishing()) above.remove(screen);
        super.onDestroy();
    }

    @Override public void onWindowFocusChanged(boolean on) {
        super.onWindowFocusChanged(on);
        if (on) dimmer.back(SystemClock.elapsedRealtime());
    }

    // A person tapped the dark screen or answered a request, not the button that now shows in the same place.
    private boolean deaf;
    @Override public boolean dispatchTouchEvent(MotionEvent e) {
        if (e.getActionMasked() == MotionEvent.ACTION_DOWN) deaf = dimmer.settling(SystemClock.elapsedRealtime());
        return deaf || super.dispatchTouchEvent(e);
    }

    /** A title row with a way back. */
    void heading(String title) {
        icon(head, R.drawable.ic_back, tr("Back", "뒤로"), v -> leave());
        text(head, title, 21, ink, true, 0);
    }

    /** The same path for the arrow and the system Back gesture. */
    void leave() { finish(); }

    // Views.

    GradientDrawable bg(int color, int radius) {
        GradientDrawable shape = new GradientDrawable();
        shape.setColor(color);
        shape.setCornerRadius(dp(radius));
        return shape;
    }

    private Drawable touch(int fill, int radius) {
        ColorStateList ripple = ColorStateList.valueOf(Color.luminance(fill) > .45 ? 0x25000000 : 0x40ffffff);
        return new RippleDrawable(ripple, bg(fill, radius), bg(WHITE, radius));
    }
    static final int WHITE = 0xffffffff;

    LinearLayout row(LinearLayout parent, boolean vertical, int top) {
        LinearLayout item = new LinearLayout(this);
        item.setOrientation(vertical ? LinearLayout.VERTICAL : LinearLayout.HORIZONTAL);
        item.setGravity(vertical ? Gravity.START : Gravity.CENTER_VERTICAL);
        item.setBaselineAligned(false);
        LinearLayout.LayoutParams p = new LinearLayout.LayoutParams(-1, -2);
        p.topMargin = dp(top);
        parent.addView(item, p);
        return item;
    }

    TextView text(LinearLayout parent, String value, int size, int color, boolean heavy, int top) {
        TextView t = new TextView(this);
        t.setText(value);
        t.setTextSize(size);
        t.setTextColor(color);
        t.setIncludeFontPadding(false);
        t.setLineSpacing(dp(size <= 15 ? 4 : 2), 1f);
        t.setTypeface(Typeface.create("sans-serif", heavy ? Typeface.BOLD : Typeface.NORMAL));
        flow(t);
        if (heavy && size >= 17) {
            t.setLetterSpacing(-.015f);
            t.setAccessibilityHeading(true);
        }
        boolean across = parent.getOrientation() == LinearLayout.HORIZONTAL;
        LinearLayout.LayoutParams p = new LinearLayout.LayoutParams(across ? 0 : -1, -2, across ? 1 : 0);
        p.topMargin = dp(top);
        parent.addView(t, p);
        return t;
    }

    /** Korean words stay whole at the end of a line where Android can do it, whatever the phone's own language. */
    void flow(TextView t) {
        t.setTextLocale(korean ? Locale.KOREAN : Locale.ENGLISH);
        if (korean && Build.VERSION.SDK_INT >= 33)
            t.setLineBreakWordStyle(android.graphics.text.LineBreakConfig.LINE_BREAK_WORD_STYLE_PHRASE);
    }

    /** Lets a long name continue on the next line after a hyphen. */
    static String breakable(String name) { return name.replace("-", "-\u200b"); }

    /** The one filled button of a view. Every other button is quiet. */
    Button primary(LinearLayout parent, String name, View.OnClickListener action) { return button(parent, name, ink, surface, action); }
    Button button(LinearLayout parent, String name, View.OnClickListener action) { return button(parent, name, soft, ink, action); }

    private Button button(LinearLayout parent, String name, int fill, int color, View.OnClickListener action) {
        Button b = new Button(this);
        b.setAllCaps(false);
        b.setText(name);
        flow(b);
        b.setTextSize(16);
        b.setTextColor(color);
        b.setTypeface(Typeface.create("sans-serif-medium", Typeface.NORMAL));
        b.setOnClickListener(action);
        b.setBackground(touch(fill, 12));
        b.setElevation(0);
        b.setStateListAnimator(null);
        b.setPadding(dp(16), dp(10), dp(16), dp(10));
        b.setMinWidth(dp(56));
        b.setMinimumWidth(dp(56));
        boolean full = parent.getOrientation() == LinearLayout.VERTICAL;
        LinearLayout.LayoutParams p = new LinearLayout.LayoutParams(full ? -1 : -2, -2);
        if (parent.getChildCount() > 0) if (full) p.topMargin = dp(10); else p.leftMargin = dp(10);
        b.setMinimumHeight(dp(56));
        b.setMinHeight(dp(56));
        parent.addView(b, p);
        return b;
    }

    /** Takes the room that the other views of a row leave. */
    static void stretch(View v) {
        LinearLayout.LayoutParams p = (LinearLayout.LayoutParams) v.getLayoutParams();
        p.width = 0;
        p.weight = 1;
    }

    /** A symbol to tap. The label is for a screen reader and for a long press. */
    ImageView icon(LinearLayout parent, int drawable, String label, View.OnClickListener action) {
        ImageView v = mark(parent, drawable, 48);
        v.setImportantForAccessibility(View.IMPORTANT_FOR_ACCESSIBILITY_YES);
        v.setContentDescription(label);
        v.setTooltipText(label);
        v.setOnClickListener(action);
        asButton(v);
        v.setBackground(new RippleDrawable(ColorStateList.valueOf(0x40808080), null, bg(WHITE, 24)));
        return v;
    }

    /** A symbol that repeats what the words next to it say. */
    private ImageView mark(LinearLayout parent, int drawable, int side) {
        ImageView v = new ImageView(this);
        v.setImageResource(drawable);
        v.setImageTintList(ColorStateList.valueOf(ink));
        v.setScaleType(ImageView.ScaleType.CENTER);
        v.setImportantForAccessibility(View.IMPORTANT_FOR_ACCESSIBILITY_NO);
        parent.addView(v, new LinearLayout.LayoutParams(dp(side), dp(side)));
        return v;
    }

    /** The explanation of a control sits behind this symbol, next to its name. */
    void info(LinearLayout line, String name, Supplier<String> words) {
        icon(line, R.drawable.ic_info, tr("About " + name, name + " 설명"), v -> {
            Sheet s = new Sheet(name);
            text(s.body, words.get(), 16, ink, false, 12);
            s.close();
            s.show();
        }).setImageTintList(ColorStateList.valueOf(muted));
    }

    /** A screen reader announces this view as a button. */
    static void asButton(View v) {
        v.setAccessibilityDelegate(new View.AccessibilityDelegate() {
            @Override public void onInitializeAccessibilityNodeInfo(View host, android.view.accessibility.AccessibilityNodeInfo info) {
                super.onInitializeAccessibilityNodeInfo(host, info);
                info.setClassName(Button.class.getName());
            }
        });
    }

    /** One tappable line: a name, an optional second line and an arrow. */
    LinearLayout item(LinearLayout parent, String title, String detail, View.OnClickListener action) {
        LinearLayout line = row(parent, false, 0);
        line.setMinimumHeight(dp(56));
        line.setPadding(0, dp(8), dp(12), dp(8));
        LinearLayout words = row(line, true, 0);
        stretch(words);
        text(words, title, 16, ink, false, 0);
        if (!detail.isEmpty()) text(words, detail, 14, muted, false, 4);
        line.setBackground(new RippleDrawable(ColorStateList.valueOf(0x40808080), null, bg(WHITE, 12)));
        line.setOnClickListener(action);
        asButton(line);
        mark(line, R.drawable.ic_next, 24).setImageTintList(ColorStateList.valueOf(muted));
        return line;
    }

    /** A value that another device needs: large, readable left to right and copied with one tap. */
    TextView copyable(LinearLayout parent, String label, String value, int size, boolean secret, int top) {
        LinearLayout line = row(parent, false, top);
        LinearLayout words = new LinearLayout(this);
        words.setOrientation(LinearLayout.VERTICAL);
        line.addView(words, new LinearLayout.LayoutParams(0, -2, 1));
        text(words, label, 14, muted, false, 0);
        TextView shown = text(words, breakable(value), size, ink, true, 5);
        shown.setTag(value);
        shown.setTypeface(Typeface.MONOSPACE, Typeface.BOLD);
        shown.setAccessibilityHeading(false);
        shown.setTextDirection(View.TEXT_DIRECTION_LTR);
        icon(line, R.drawable.ic_copy, tr("Copy ", "") + label + tr("", " 복사"),
                v -> copy(label, (String) shown.getTag(), secret));
        return shown;
    }

    /** Selecting starts with a touch, so a single line gets a full target too. */
    void selectable(TextView paragraph) {
        paragraph.setTextIsSelectable(true);
        paragraph.setMinHeight(dp(48));
        paragraph.setGravity(Gravity.CENTER_VERTICAL);
    }

    /** A code broken over two lines is hard to compare, so its growth stops at the width of a small screen. */
    void oneLine(TextView v, int size, int widest) {
        float scaled = size * getResources().getConfiguration().fontScale;
        v.setTextSize(android.util.TypedValue.COMPLEX_UNIT_DIP, Math.min(scaled, widest));
    }

    void copy(String label, String value, boolean secret) {
        try {
            ClipData clip = ClipData.newPlainText(label, value);
            if (secret && Build.VERSION.SDK_INT >= 33) {
                PersistableBundle extras = new PersistableBundle();
                extras.putBoolean(ClipDescription.EXTRA_IS_SENSITIVE, true);
                clip.getDescription().setExtras(extras);
            }
            getSystemService(ClipboardManager.class).setPrimaryClip(clip);
            // Android 13 and later confirm a copy on their own.
            if (Build.VERSION.SDK_INT < 33) show(tr("Copied.", "복사했어요."));
        } catch (RuntimeException unavailable) {
            show(tr("Could not copy.", "복사하지 못했어요."));
        }
    }

    /** A switch with its name. Every row keeps the room of the info symbol, so the switches line up. */
    Switch toggle(LinearLayout parent, String title, Supplier<String> about) {
        LinearLayout line = row(parent, false, 0);
        Switch v = new Switch(this);
        v.setText(title);
        flow(v);
        v.setTextSize(16);
        v.setTextColor(ink);
        v.setSwitchPadding(dp(14));
        v.setMinHeight(dp(56));
        v.setGravity(Gravity.CENTER_VERTICAL);
        line.addView(v, new LinearLayout.LayoutParams(0, -2, 1));
        if (about == null) line.setPadding(0, 0, dp(48), 0);
        else info(line, title, about);
        return v;
    }

    /** A card at the bottom of the screen. The caller adds its own buttons. */
    final class Sheet {
        final Dialog window = new Dialog(RelayScreen.this, R.style.Sheet) {
            private final HomeState.TapGuard guard = new HomeState.TapGuard();
            private boolean deaf;

            // Some sheets grant access, so a tap meant for the screen below never answers them.
            @Override public void onWindowFocusChanged(boolean on) {
                super.onWindowFocusChanged(on);
                if (!on) return;
                guard.show("sheet", SystemClock.elapsedRealtime());
                guard.restart(SystemClock.elapsedRealtime());
            }

            @Override public boolean dispatchTouchEvent(MotionEvent e) {
                onUserInteraction(); // Android reports touches on a dialog to the dialog alone.
                if (e.getActionMasked() == MotionEvent.ACTION_DOWN) deaf = !guard.ready("sheet", SystemClock.elapsedRealtime());
                return deaf || super.dispatchTouchEvent(e);
            }
        };
        final LinearLayout body = new LinearLayout(RelayScreen.this);

        Sheet(String title) {
            body.setOrientation(LinearLayout.VERTICAL);
            body.setPadding(dp(22), dp(24), dp(22), dp(18));
            text(body, title, 21, ink, true, 0);
            ScrollView area = new ScrollView(RelayScreen.this);
            area.setBackground(bg(surface, 22));
            area.setClipToOutline(true);
            area.addView(body);
            window.setContentView(area);
            Window w = window.getWindow();
            w.setGravity(Gravity.BOTTOM);
            WindowManager.LayoutParams p = w.getAttributes();
            p.width = Math.min(getResources().getDisplayMetrics().widthPixels - dp(20), dp(560));
            p.height = WindowManager.LayoutParams.WRAP_CONTENT;
            p.y = dp(10);
            w.setAttributes(p);
        }

        Button button(String name, Runnable action) { return place(RelayScreen.this.button(body, name, close(action))); }
        Button primary(String name, Runnable action) { return place(RelayScreen.this.primary(body, name, close(action))); }
        void close() { button(tr("Close", "닫기"), null); }

        private View.OnClickListener close(Runnable action) {
            return v -> {
                window.dismiss();
                if (action != null) action.run();
            };
        }

        private Button place(Button b) {
            if (body.findViewWithTag("b") == null) ((LinearLayout.LayoutParams) b.getLayoutParams()).topMargin = dp(20);
            b.setTag("b");
            return b;
        }

        void show() {
            closeSheet();
            open = this;
            window.show();
        }
    }

    // One sheet at a time. It never outlives the screen that opened it.
    private Sheet open;
    void closeSheet() {
        if (open != null) open.window.dismiss();
        open = null;
    }

    @Override protected void onPause() {
        closeSheet();
        super.onPause();
    }

    // Battery saving. Android can take the exemption back at any time, so nobody stores it.

    static boolean exempt(Context context) {
        PowerManager power = context.getSystemService(PowerManager.class);
        return power != null && power.isIgnoringBatteryOptimizations(context.getPackageName());
    }

    /** Android asks with one tap to turn it on. Only its own page of the app turns it off. */
    void changeExemption() {
        Intent ask = new Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS, Uri.parse("package:" + getPackageName()));
        boolean on = exempt(this);
        if (RelayService.running != null) RelayService.running.exemptionAsked = true;
        if (on && open(appDetails())) show(tr("Choose Battery to change it.", "배터리에서 바꿀 수 있어요."));
        else if (on || !open(ask, new Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS), appDetails()))
            show(tr("Open Settings → Apps → zRelay → Battery.", "설정 → 애플리케이션 → zRelay → 배터리를 여세요."));
    }

    /** Digits of one width, so a changing number moves nothing. */
    static void steady(TextView v) { v.setFontFeatureSettings("tnum"); }

    // Small actions that several screens use.

    static void set(TextView v, String s) { if (!s.contentEquals(v.getText())) v.setText(s); }
    void show(String message) { Toast.makeText(this, message, Toast.LENGTH_LONG).show(); }
    final void openPrivacy() {
        startActivity(new Intent(this, ManifestoActivity.class).putExtra(ManifestoActivity.PRIVACY, true));
    }
    final void openSettings(boolean port) {
        startActivity(new Intent(this, SettingsActivity.class).putExtra(SettingsActivity.PORT, port)
                .addFlags(Intent.FLAG_ACTIVITY_REORDER_TO_FRONT));
    }
    Intent appDetails() {
        return new Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:" + getPackageName()));
    }
    boolean open(Intent... choices) {
        for (Intent intent : choices) {
            try {
                startActivity(intent);
                return true;
            } catch (ActivityNotFoundException | SecurityException unavailable) { /* Try the next screen. */ }
        }
        return false;
    }
}
