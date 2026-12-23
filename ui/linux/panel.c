#include "panel.h"
#include <math.h>
#include <string.h>

Panel panel;

// Relative sizes only, so that the text size of the desktop scales everything.
// Colors come from the theme when something is drawn.
static const char style[] =
    "#zrelay-title { font-size: 1.35em; font-weight: bold; }"
    "#zrelay-quiet { color: alpha(currentColor, .8); }"
    "#zrelay-value { font-weight: bold; font-feature-settings: \"tnum\"; }"
    "#zrelay-name { font-weight: bold; }"
    "#zrelay-hero { padding: .8em 1em; border-radius: 6px; background: alpha(currentColor, .07); }"
    "#zrelay-code { font-family: monospace; font-size: 1.45em; font-weight: bold; }"
    "#zrelay-entry { font-family: monospace; font-size: 1.3em; padding: .3em .6em; }"
    "#zrelay-details title { min-height: 24px; }"
    "#zrelay-actions button { padding: .5em 1em; }";

// ---- drawing

static double em(GtkWidget *widget) {
    GtkStyleContext *context = gtk_widget_get_style_context(widget);
    PangoFontDescription *font = NULL;
    gtk_style_context_get(context, gtk_style_context_get_state(context), GTK_STYLE_PROPERTY_FONT, &font, NULL);
    double size = font ? (double)pango_font_description_get_size(font) / PANGO_SCALE : 0;
    if (font && !pango_font_description_get_size_is_absolute(font)) {
        double dpi = gdk_screen_get_resolution(gtk_widget_get_screen(widget));
        size *= (dpi > 0 ? dpi : 96) / 72;
    }
    if (font) pango_font_description_free(font);
    return MAX(size, 8);
}

static GdkRGBA text_color(GtkWidget *widget, double alpha) {
    GtkStyleContext *context = gtk_widget_get_style_context(widget);
    GdkRGBA color;
    gtk_style_context_get_color(context, gtk_style_context_get_state(context), &color);
    color.alpha *= alpha;
    return color;
}

// Waiting has no color of its own. The accent of a theme can be the orange of
// a warning.
static GdkRGBA mark_color(GtkWidget *widget, Mark mark) {
    static const char *const names[] = {NULL, NULL, "success_color", "warning_color", "error_color"};
    GdkRGBA color;
    if (names[mark] && gtk_style_context_lookup_color(gtk_widget_get_style_context(widget), names[mark], &color)) return color;
    return text_color(widget, mark == UNKNOWN ? .16 : .8);
}

static double linear(double c) { return c <= .04045 ? c / 12.92 : pow((c + .055) / 1.055, 2.4); }

// White or black, whichever a theme's color leaves readable.
static GdkRGBA ink_on(const GdkRGBA *fill) {
    double light = .2126 * linear(fill->red) + .7152 * linear(fill->green) + .0722 * linear(fill->blue);
    double ink = 1.05 / (light + .05) >= 3 ? 1 : 0;
    return (GdkRGBA){ink, ink, ink, 1};
}

static void dot(cairo_t *cr, double x, double y, double r) {
    cairo_new_sub_path(cr);
    cairo_arc(cr, x, y, r, 0, 2 * G_PI);
    cairo_fill(cr);
}

static void line(cairo_t *cr, double x1, double y1, double x2, double y2) {
    cairo_move_to(cr, x1, y1);
    cairo_line_to(cr, x2, y2);
}

static void draw_mark(cairo_t *cr, Mark mark, double x, double y, double r) {
    cairo_save(cr);
    cairo_translate(cr, x, y);
    cairo_scale(cr, r, r);
    cairo_set_line_width(cr, .34);
    cairo_set_line_cap(cr, CAIRO_LINE_CAP_ROUND);
    cairo_set_line_join(cr, CAIRO_LINE_JOIN_ROUND);
    switch (mark) {
    case GOOD:
        line(cr, -.75, .05, -.2, .6);
        cairo_line_to(cr, .8, -.55);
        break;
    case ATTENTION:
        line(cr, 0, -.8, 0, .15);
        cairo_stroke(cr);
        dot(cr, 0, .72, .22);
        break;
    case BROKEN:
        line(cr, -.6, -.6, .6, .6);
        line(cr, -.6, .6, .6, -.6);
        break;
    case WAITING:
        for (int i = -1; i < 2; i++) dot(cr, i * .7, 0, .22);
        break;
    default:
        line(cr, -.6, 0, .6, 0);
    }
    cairo_stroke(cr);
    cairo_restore(cr);
}

static void box(cairo_t *cr, double x, double y, double w, double h, double r) {
    cairo_new_sub_path(cr);
    cairo_arc(cr, x + w - r, y + r, r, -G_PI / 2, 0);
    cairo_arc(cr, x + w - r, y + h - r, r, 0, G_PI / 2);
    cairo_arc(cr, x + r, y + h - r, r, G_PI / 2, G_PI);
    cairo_arc(cr, x + r, y + r, r, G_PI, G_PI * 1.5);
    cairo_close_path(cr);
}

static void draw_hop(cairo_t *cr, int hop, double x, double y, double r) {
    cairo_save(cr);
    cairo_translate(cr, x, y);
    cairo_scale(cr, r, r);
    cairo_set_line_width(cr, .2);
    cairo_set_line_cap(cr, CAIRO_LINE_CAP_ROUND);
    switch (hop) {
    case LAPTOP:
        box(cr, -.72, -.68, 1.44, 1, .16);
        line(cr, -1, .68, 1, .68);
        break;
    case PHONE:
        box(cr, -.52, -.95, 1.04, 1.9, .2);
        line(cr, -.14, .6, .14, .6);
        break;
    default:
        cairo_arc(cr, 0, 0, .92, 0, 2 * G_PI);
        cairo_save(cr);
        cairo_scale(cr, .42, 1);
        cairo_new_sub_path(cr);
        cairo_arc(cr, 0, 0, .92, 0, 2 * G_PI);
        cairo_restore(cr);
        line(cr, -.92, 0, .92, 0);
    }
    cairo_stroke(cr);
    cairo_restore(cr);
}

static void disc(cairo_t *cr, GtkWidget *widget, Mark mark, double x, double y, double r) {
    GdkRGBA fill = mark_color(widget, mark);
    gdk_cairo_set_source_rgba(cr, &fill);
    dot(cr, x, y, r);
    GdkRGBA ink = mark == UNKNOWN ? text_color(widget, .8) : ink_on(&fill);
    gdk_cairo_set_source_rgba(cr, &ink);
}

static gboolean draw_badge(GtkWidget *widget, cairo_t *cr, gpointer unused) {
    (void)unused;
    double x = gtk_widget_get_allocated_width(widget) / 2., y = gtk_widget_get_allocated_height(widget) / 2.;
    double r = MIN(x, y);
    disc(cr, widget, panel.view.mark, x, y, r);
    draw_mark(cr, panel.view.mark, x, y, r * .52);
    return TRUE;
}

static gboolean draw_word(GtkWidget *widget, cairo_t *cr, gpointer hop) {
    GdkRGBA color = text_color(widget, 1);
    gdk_cairo_set_source_rgba(cr, &color);
    draw_mark(cr, panel.view.hops[GPOINTER_TO_INT(hop)].mark, gtk_widget_get_allocated_width(widget) / 2.,
              gtk_widget_get_allocated_height(widget) / 2., em(widget) * .38);
    return TRUE;
}

// The laptop, then each hop. The part leading into a hop shows whether
// traffic gets there.
static gboolean draw_path(GtkWidget *widget, cairo_t *cr, gpointer unused) {
    (void)unused;
    const Hop *hops = panel.view.hops;
    double unit = em(widget), x = gtk_widget_get_allocated_width(widget) / 2.;
    double pitch = gtk_widget_get_allocated_height(widget) / (double)HOPS, r = MIN(x, pitch * .34);
    for (int i = 0; i < HOPS; i++) {
        double y = pitch * (i + .5);
        disc(cr, widget, hops[i].mark, x, y, r);
        draw_hop(cr, i, x, y, r * .56);
        if (!i) continue;
        double top = y - pitch + r + unit * .25, bottom = y - r - unit * .25;
        if (bottom <= top) continue;
        Mark mark = hops[i].mark;
        gboolean carries = hops[LAPTOP].mark == GOOD && (mark == GOOD || mark == ATTENTION);
        if (mark == BROKEN || hops[i].cut) {
            GdkRGBA color = text_color(widget, 1);
            gdk_cairo_set_source_rgba(cr, &color);
            draw_mark(cr, BROKEN, x, (top + bottom) / 2, MIN(unit * .38, (bottom - top) / 2));
            continue;
        }
        GdkRGBA color = carries || mark == WAITING ? mark_color(widget, mark) : text_color(widget, .4);
        double wide = MAX(unit * .17, 2), gap = wide * 2.2;
        gdk_cairo_set_source_rgba(cr, &color);
        cairo_set_line_width(cr, wide);
        cairo_set_line_cap(cr, CAIRO_LINE_CAP_ROUND);
        if (!carries) cairo_set_dash(cr, (double[]){0, gap}, 2, 0);
        line(cr, x, top, x, bottom);
        cairo_stroke(cr);
        cairo_set_dash(cr, NULL, 0, 0);
    }
    return TRUE;
}

// ---- widgets

static GtkWidget *drawing(GCallback draw, gpointer data) {
    GtkWidget *area = gtk_drawing_area_new();
    g_signal_connect(area, "draw", draw, data);
    return area;
}

// A label counts its width in characters, and a character is not as wide in
// every language. This gives the same width for all of them.
static void fit_label(GtkWidget *label, double ems) {
    PangoContext *context = gtk_widget_get_pango_context(label);
    PangoFontMetrics *metrics = pango_context_get_metrics(context, pango_context_get_font_description(context),
                                                          pango_context_get_language(context));
    int one = MAX(pango_font_metrics_get_approximate_char_width(metrics), pango_font_metrics_get_approximate_digit_width(metrics));
    pango_font_metrics_unref(metrics);
    int count = MAX((int)(ems * em(label) * PANGO_SCALE / MAX(one, 1)), 1);
    gtk_label_set_width_chars(GTK_LABEL(label), count);
    gtk_label_set_max_width_chars(GTK_LABEL(label), count);
}

// Drawings have no text, so their size has to follow the font by hand. The
// sentence always has room for two lines, so that another one rarely moves
// what is below it.
static void fit_text(void) {
    int side = (int)ceil(em(panel.badge) * 1.6), height = 0;
    gtk_widget_set_size_request(panel.badge, side, side);
    gtk_widget_set_size_request(panel.path, (int)ceil(em(panel.path) * 2.1), -1);
    side = (int)ceil(em(panel.marks[0]) * .9);
    for (int i = 0; i < HOPS; i++) gtk_widget_set_size_request(panel.marks[i], side, side);
    fit_label(panel.sentence, 30);
    for (int i = 0; i < ROWS; i++) fit_label(panel.fact_values[i], 17);
    g_autoptr(PangoLayout) lines = gtk_widget_create_pango_layout(panel.sentence, "가g\n가g");
    pango_layout_get_pixel_size(lines, NULL, &height);
    gtk_widget_set_size_request(panel.sentence, -1, height);
}

static GtkWidget *words(const char *style_name, gboolean wrap) {
    GtkWidget *label = gtk_label_new(NULL);
    if (style_name) gtk_widget_set_name(label, style_name);
    gtk_label_set_xalign(GTK_LABEL(label), 0);
    if (wrap) {
        gtk_label_set_line_wrap(GTK_LABEL(label), TRUE);
        gtk_label_set_line_wrap_mode(GTK_LABEL(label), PANGO_WRAP_WORD_CHAR);
    }
    return label;
}

// Korean text may break after every syllable. Keep words whole, except
// strings that are too long for a line.
static PangoAttrList *whole_words(const char *text) {
    PangoAttrList *list = pango_attr_list_new();
#if PANGO_VERSION_CHECK(1, 44, 0)
    for (const char *p = text; *p;) {
        gsize size = strcspn(p, " ");
        if (size && g_utf8_strlen(p, (gssize)size) <= 20) {
            PangoAttribute *attribute = pango_attr_allow_breaks_new(FALSE);
            attribute->start_index = (guint)(p - text);
            attribute->end_index = (guint)(p - text + (gssize)size);
            pango_attr_list_insert(list, attribute);
        }
        p += size + (p[size] == ' ');
    }
#endif
    return list;
}

// Always plain text. Nothing from the engine is read as markup.
static void put(GtkWidget *label, const char *text) {
    if (!strcmp(gtk_label_get_text(GTK_LABEL(label)), text)) return;
    gtk_label_set_text(GTK_LABEL(label), text);
    if (!gtk_label_get_line_wrap(GTK_LABEL(label))) return;
    PangoAttrList *list = whole_words(text);
    gtk_label_set_attributes(GTK_LABEL(label), list);
    pango_attr_list_unref(list);
}

static void name_widget(GtkWidget *widget, const char *name) {
    AtkObject *object = gtk_widget_get_accessible(widget);
    if (g_strcmp0(atk_object_get_name(object), name)) atk_object_set_name(object, name);
}

static void push(GtkWidget *box, GtkWidget *child, gboolean grow) {
    gtk_box_pack_start(GTK_BOX(box), child, grow, grow, 0);
}

static GtkWidget *column(GtkWidget *name, GtkWidget *value) {
    GtkWidget *box = gtk_box_new(GTK_ORIENTATION_VERTICAL, 2);
    push(box, name, FALSE);
    push(box, value, FALSE);
    return box;
}

static void build_state(void) {
    panel.state = gtk_box_new(GTK_ORIENTATION_VERTICAL, 6);
    GtkWidget *top = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 10);
    panel.badge = drawing(G_CALLBACK(draw_badge), NULL);
    gtk_widget_set_valign(panel.badge, GTK_ALIGN_CENTER);
    panel.title = words("zrelay-title", FALSE);
    panel.clock = words("zrelay-quiet", FALSE);
    push(top, panel.badge, FALSE);
    push(top, panel.title, TRUE);
    push(top, panel.clock, FALSE);
    panel.sentence = words(NULL, TRUE);
    gtk_label_set_yalign(GTK_LABEL(panel.sentence), 0);
    push(panel.state, top, FALSE);
    push(panel.state, panel.sentence, FALSE);
    // Screen readers announce a notification without moving the focus.
    atk_object_set_role(gtk_widget_get_accessible(panel.state), ATK_ROLE_NOTIFICATION);
}

static void build_heroes(void) {
    panel.compare = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 16);
    gtk_widget_set_name(panel.compare, "zrelay-hero");
    panel.code_name = words("zrelay-quiet", FALSE);
    panel.code = words("zrelay-code", FALSE);
    panel.ip_name = words("zrelay-quiet", FALSE);
    panel.ip = words("zrelay-code", FALSE);
    push(panel.compare, column(panel.code_name, panel.code), TRUE);
    push(panel.compare, column(panel.ip_name, panel.ip), FALSE);

    panel.entry_name = words("zrelay-quiet", FALSE);
    panel.entry = gtk_entry_new();
    gtk_widget_set_name(panel.entry, "zrelay-entry");
    gtk_entry_set_max_length(GTK_ENTRY(panel.entry), 32);
    gtk_entry_set_width_chars(GTK_ENTRY(panel.entry), 16);
    gtk_entry_set_input_hints(GTK_ENTRY(panel.entry), GTK_INPUT_HINT_NO_SPELLCHECK | GTK_INPUT_HINT_UPPERCASE_CHARS);
    gtk_label_set_mnemonic_widget(GTK_LABEL(panel.entry_name), panel.entry);
    panel.pair = column(panel.entry_name, panel.entry);
}

static GtkWidget *build_path(void) {
    GtkWidget *grid = gtk_grid_new();
    gtk_grid_set_row_homogeneous(GTK_GRID(grid), TRUE);
    gtk_grid_set_column_spacing(GTK_GRID(grid), 12);
    panel.path = drawing(G_CALLBACK(draw_path), NULL);
    atk_object_set_role(gtk_widget_get_accessible(panel.path), ATK_ROLE_IMAGE);
    // Screen readers go through a grid from the last child to the first.
    for (int i = HOPS - 1; i >= 0; i--) {
        GtkWidget *word = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 6);
        panel.names[i] = words("zrelay-name", FALSE);
        panel.marks[i] = drawing(G_CALLBACK(draw_word), GINT_TO_POINTER(i));
        gtk_widget_set_valign(panel.marks[i], GTK_ALIGN_CENTER);
        panel.words[i] = words(NULL, FALSE);
        push(word, panel.marks[i], FALSE);
        push(word, panel.words[i], FALSE);
        GtkWidget *text = column(panel.names[i], word);
        gtk_widget_set_valign(text, GTK_ALIGN_CENTER);
        gtk_widget_set_hexpand(text, TRUE);
        gtk_widget_set_margin_top(text, 5);
        gtk_widget_set_margin_bottom(text, 5);
        panel.values[i] = words("zrelay-value", FALSE);
        gtk_label_set_xalign(GTK_LABEL(panel.values[i]), 1);
        gtk_grid_attach(GTK_GRID(grid), panel.values[i], 2, i, 1, 1);
        gtk_grid_attach(GTK_GRID(grid), text, 1, i, 1, 1);
    }
    gtk_grid_attach(GTK_GRID(grid), panel.path, 0, 0, 1, HOPS);
    return grid;
}

// Closed details are neither a tab stop nor read aloud.
static void open_details(void) {
    gtk_widget_set_visible(panel.facts, gtk_expander_get_expanded(GTK_EXPANDER(panel.details)));
}

static void build_details(void) {
    panel.details = gtk_expander_new(NULL);
    gtk_widget_set_name(panel.details, "zrelay-details");
    gtk_expander_set_resize_toplevel(GTK_EXPANDER(panel.details), TRUE);
    panel.facts = gtk_grid_new();
    gtk_grid_set_column_spacing(GTK_GRID(panel.facts), 16);
    gtk_grid_set_row_spacing(GTK_GRID(panel.facts), 5);
    gtk_widget_set_margin_top(panel.facts, 8);
    for (int i = ROWS - 1; i >= 0; i--) {
        panel.fact_names[i] = words("zrelay-quiet", FALSE);
        panel.fact_values[i] = words(NULL, TRUE);
        gtk_widget_set_valign(panel.fact_names[i], GTK_ALIGN_BASELINE);
        gtk_widget_set_valign(panel.fact_values[i], GTK_ALIGN_BASELINE);
        gtk_label_set_selectable(GTK_LABEL(panel.fact_values[i]), TRUE);
        gtk_widget_set_hexpand(panel.fact_values[i], TRUE);
        gtk_grid_attach(GTK_GRID(panel.facts), panel.fact_values[i], 1, i, 1, 1);
        gtk_grid_attach(GTK_GRID(panel.facts), panel.fact_names[i], 0, i, 1, 1);
    }
    gtk_container_add(GTK_CONTAINER(panel.details), panel.facts);
    g_signal_connect(panel.details, "notify::expanded", G_CALLBACK(open_details), NULL);
}

void panel_build(GtkApplication *application, const char *logo) {
    panel.window = gtk_application_window_new(application);
    g_signal_connect(panel.window, "destroy", G_CALLBACK(gtk_widget_destroyed), &panel.window);
    // The window has the size of its content and follows it.
    gtk_window_set_resizable(GTK_WINDOW(panel.window), FALSE);
    gtk_window_set_title(GTK_WINDOW(panel.window), "zRelay");
    panel.header = gtk_header_bar_new();
    gtk_header_bar_set_title(GTK_HEADER_BAR(panel.header), "zRelay");
    gtk_header_bar_set_has_subtitle(GTK_HEADER_BAR(panel.header), FALSE);
    gtk_header_bar_set_show_close_button(GTK_HEADER_BAR(panel.header), TRUE);
    gtk_window_set_titlebar(GTK_WINDOW(panel.window), panel.header);
    if (logo) {
        g_autoptr(GError) ignored = NULL;
        gtk_window_set_icon_from_file(GTK_WINDOW(panel.window), logo, &ignored);
    }
    g_autoptr(GtkCssProvider) css = gtk_css_provider_new();
    gtk_css_provider_load_from_data(css, style, -1, NULL);
    gtk_style_context_add_provider_for_screen(gtk_widget_get_screen(panel.window),
        GTK_STYLE_PROVIDER(css), GTK_STYLE_PROVIDER_PRIORITY_APPLICATION);

    build_state();
    build_heroes();
    build_details();
    panel.other = gtk_button_new_with_label("");
    gtk_widget_set_halign(panel.other, GTK_ALIGN_START);

    panel.body = gtk_box_new(GTK_ORIENTATION_VERTICAL, 11);
    gtk_widget_set_margin_top(panel.body, 18);
    gtk_widget_set_margin_start(panel.body, 18);
    gtk_widget_set_margin_end(panel.body, 18);
    push(panel.body, panel.state, FALSE);
    push(panel.body, panel.compare, FALSE);
    push(panel.body, panel.pair, FALSE);
    push(panel.body, gtk_separator_new(GTK_ORIENTATION_HORIZONTAL), FALSE);
    push(panel.body, build_path(), FALSE);
    push(panel.body, panel.details, FALSE);
    push(panel.body, panel.other, FALSE);
    panel.scroll = gtk_scrolled_window_new(NULL, NULL);
    gtk_scrolled_window_set_policy(GTK_SCROLLED_WINDOW(panel.scroll), GTK_POLICY_NEVER, GTK_POLICY_AUTOMATIC);
    gtk_scrolled_window_set_propagate_natural_height(GTK_SCROLLED_WINDOW(panel.scroll), TRUE);
    gtk_container_add(GTK_CONTAINER(panel.scroll), panel.body);

    // The buttons stay in view when the rest has to scroll.
    panel.actions = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 10);
    gtk_widget_set_name(panel.actions, "zrelay-actions");
    gtk_box_set_homogeneous(GTK_BOX(panel.actions), TRUE);
    gtk_container_set_border_width(GTK_CONTAINER(panel.actions), 14);
    gtk_widget_set_margin_start(panel.actions, 4);
    gtk_widget_set_margin_end(panel.actions, 4);
    // With their labels from the start. A label that comes later is measured
    // before it has the size of the desktop's text.
    panel.stop = gtk_button_new_with_label("");
    panel.action = gtk_button_new_with_label("");
    gtk_widget_set_can_default(panel.action, TRUE);
    gtk_style_context_add_class(gtk_widget_get_style_context(panel.action), GTK_STYLE_CLASS_SUGGESTED_ACTION);
    push(panel.actions, panel.stop, TRUE);
    push(panel.actions, panel.action, TRUE);

    GtkWidget *all = gtk_box_new(GTK_ORIENTATION_VERTICAL, 0);
    push(all, panel.scroll, TRUE);
    push(all, panel.actions, FALSE);
    gtk_container_add(GTK_CONTAINER(panel.window), all);
    gtk_widget_show_all(panel.header);
    gtk_widget_show_all(all);
    open_details();
    g_signal_connect(panel.window, "style-updated", G_CALLBACK(fit_text), NULL);
}

// ---- values

// Leave room for the title bar and the buttons on the screen of the window.
static void fit_screen(void) {
    GdkDisplay *display = gtk_widget_get_display(panel.window);
    GdkWindow *surface = gtk_widget_get_window(panel.window);
    GdkMonitor *monitor = surface ? gdk_display_get_monitor_at_window(display, surface) : gdk_display_get_primary_monitor(display);
    if (!monitor) monitor = gdk_display_get_monitor(display, 0);
    if (!monitor) return;
    GdkRectangle area;
    int header = 0, actions = 0;
    gdk_monitor_get_workarea(monitor, &area);
    gtk_widget_get_preferred_height(panel.header, NULL, &header);
    // Without buttons their place stays, for the moment before the window
    // closes or offers the next connection.
    gboolean empty = !gtk_widget_get_visible(panel.stop) && !gtk_widget_get_visible(panel.action);
    if (!empty) gtk_widget_set_size_request(panel.actions, -1, -1);
    gtk_widget_get_preferred_height(panel.actions, NULL, &actions);
    if (empty && actions < panel.buttons) gtk_widget_set_size_request(panel.actions, -1, actions = panel.buttons);
    panel.buttons = actions;
    gtk_scrolled_window_set_max_content_height(GTK_SCROLLED_WINDOW(panel.scroll),
                                               MAX((panel.limit ? panel.limit : area.height) - header - actions - 24, 160));
}

static void button(GtkWidget *widget, const char *label) {
    if (label && g_strcmp0(gtk_button_get_label(GTK_BUTTON(widget)), label)) gtk_button_set_label(GTK_BUTTON(widget), label);
    gtk_widget_set_visible(widget, label != NULL);
}

static void show_facts(const View *v) {
    const char *const names[ROWS] = {
        [ROW_PHONE] = TR("Phone address", "휴대폰 주소"), [ROW_LAPTOP] = TR("Laptop IP", "노트북 IP"),
        [ROW_CODE] = TR("Connect code", "Connect 기기 코드"), [ROW_IFACE] = TR("Interfaces", "인터페이스"),
        [ROW_TRANSPORT] = TR("Transport", "전송 방식"), [ROW_FLOWS] = TR("Open connections", "연결 수"),
        [ROW_OPENING] = TR("In progress", "처리 중"), [ROW_TOTAL] = TR("Through zRelay, total", "zRelay 누적"),
        [ROW_NEEDS] = TR("This laptop needs", "노트북에 필요한 것"), [ROW_MESSAGE] = TR("Message", "메시지")
    };
    gboolean any = FALSE;
    for (int i = 0; i < ROWS; i++) {
        gboolean known = *v->rows[i] != 0;
        any |= known;
        put(panel.fact_names[i], names[i]);
        put(panel.fact_values[i], v->rows[i]);
        gtk_widget_set_visible(panel.fact_names[i], known);
        gtk_widget_set_visible(panel.fact_values[i], known);
        g_autofree char *spoken = g_strconcat(names[i], " ", v->rows[i], NULL);
        name_widget(panel.fact_values[i], spoken);
    }
    gtk_expander_set_label(GTK_EXPANDER(panel.details), TR("Details", "자세히"));
    gtk_widget_set_visible(panel.details, any);
}

void panel_show(const Status *s, const View *v) {
    gboolean news = strcmp(panel.view.title ? panel.view.title : "", v->title) || strcmp(panel.view.sentence, v->sentence);
    gboolean entering = v->entry && (!gtk_widget_get_visible(panel.pair) || news);
    panel.view = *v;

    put(panel.title, v->title);
    put(panel.clock, v->clock);
    name_widget(panel.clock, v->spoken_clock);
    gtk_widget_set_visible(panel.clock, *v->clock != 0);
    put(panel.sentence, v->sentence);

    name_widget(panel.scroll, TR("Connection status", "연결 상태"));

    gtk_widget_set_visible(panel.compare, v->compare);
    put(panel.code_name, TR("Connect code", "Connect 기기 코드"));
    put(panel.code, v->compare ? s->code : "");
    put(panel.ip_name, TR("Laptop IP", "노트북 IP"));
    put(panel.ip, v->compare ? s->laptop : "");
    gtk_widget_set_visible(panel.pair, v->entry);
    put(panel.entry_name, TR("Phone code, like ABCD-1234-EF56", "휴대폰 코드 (예: ABCD-1234-EF56)"));
    name_widget(panel.entry, TR("Phone code, 12 characters", "휴대폰 코드 12자리"));
    if (!v->entry && !s->entered) gtk_entry_set_text(GTK_ENTRY(panel.entry), "");

    const char *const names[HOPS] = {TR("This laptop", "이 노트북"), TR("Phone", "휴대폰"), TR("Internet", "인터넷")};
    GString *spoken = g_string_new(NULL);
    for (int i = 0; i < HOPS; i++) {
        const char *value = *v->hops[i].value ? v->hops[i].value : "–";
        put(panel.names[i], names[i]);
        put(panel.words[i], v->hops[i].word);
        put(panel.values[i], value);
        g_string_append_printf(spoken, "%s%s, %s", i ? ". " : "", names[i], v->hops[i].word);
        if (*v->hops[i].value) g_string_append_printf(spoken, ", %s", v->hops[i].value);
    }
    name_widget(panel.path, spoken->str);
    g_string_free(spoken, TRUE);

    show_facts(v);
    button(panel.other, v->other_phone ? TR("Pair another phone", "다른 휴대폰 등록") : NULL);
    button(panel.stop, v->stop_label);
    button(panel.action, v->action_label);
    fit_text();
    fit_screen();
    gtk_widget_queue_draw(panel.body);

    if (news) {
        AtkObject *object = gtk_widget_get_accessible(panel.state);
        const char *end = g_str_has_suffix(v->title, "…") ? "" : ".";
        g_autofree char *text = v->compare ?
            g_strdup_printf("%s%s %s %s %s, %s %s", v->title, end, v->sentence, TR("Connect code", "Connect 기기 코드"), s->code,
                            TR("Laptop IP", "노트북 IP"), s->laptop) :
            g_strdup_printf("%s%s %s", v->title, end, v->sentence);
        atk_object_set_name(object, text);
        atk_object_notify_state_change(object, ATK_STATE_SHOWING, TRUE);
    }
    // The main action takes a focus that nothing else has. A button that
    // appears by itself never takes it from the place that somebody chose.
    GtkWidget *focus = gtk_window_get_focus(GTK_WINDOW(panel.window));
    if (entering) {
        gtk_widget_grab_focus(panel.entry);
        gtk_editable_select_region(GTK_EDITABLE(panel.entry), 0, -1);
    } else if (v->action_label && (!focus || !gtk_widget_is_visible(focus))) {
        gtk_widget_grab_focus(panel.action);
    }
    if (v->action_label) gtk_widget_grab_default(panel.action);
}
