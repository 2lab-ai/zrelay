#include "panel.h"
#include <math.h>
#include <string.h>

Panel panel;

// Relative sizes only, so that the text size of the desktop scales everything.
// Colors come from the theme when something is drawn. The places of the
// response time and the sentence stay while they are empty.
static const char style[] =
    "#zrelay-body { min-width: 32em; }"
    "#zrelay-reply { min-height: 3em; }"
    "#zrelay-badge { min-width: 1.6em; min-height: 1.6em; }"
    "#zrelay-title { font-size: 1.35em; font-weight: bold; }"
    "#zrelay-reading { font-size: 2.2em; font-weight: bold; font-feature-settings: \"tnum\"; }"
    "#zrelay-path { min-height: 2.2em; }"
    "#zrelay-word { font-weight: bold; }"
    "#zrelay-note { min-height: 1.5em; }"
    "#zrelay-quiet { color: alpha(currentColor, .8); }"
    "#zrelay-code { font-family: monospace; font-size: 1.45em; font-weight: bold; }"
    "#zrelay-entry { font-family: monospace; font-size: 1.3em; padding: .3em .6em; }"
    "#zrelay-actions title { min-height: 24px; }";

// ---- drawing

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

// An exclamation mark or a cross.
static void draw_mark(cairo_t *cr, Mark mark, double x, double y, double r) {
    cairo_save(cr);
    cairo_translate(cr, x, y);
    cairo_scale(cr, r, r);
    cairo_set_line_width(cr, .34);
    cairo_set_line_cap(cr, CAIRO_LINE_CAP_ROUND);
    if (mark == ATTENTION) {
        line(cr, 0, -.8, 0, .15);
        cairo_stroke(cr);
        dot(cr, 0, .72, .22);
    } else {
        line(cr, -.6, -.6, .6, .6);
        line(cr, -.6, .6, .6, -.6);
        cairo_stroke(cr);
    }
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

// The laptop, then each hop. The part leading into a hop shows whether
// traffic gets there.
static gboolean draw_path(GtkWidget *widget, cairo_t *cr, gpointer unused) {
    (void)unused;
    double y = gtk_widget_get_allocated_height(widget) / 2., r = y;
    double pitch = (gtk_widget_get_allocated_width(widget) - 2 * r) / (HOPS - 1);
    for (int i = 0; i < HOPS; i++) {
        double x = r + pitch * i, from = x - pitch + r * 1.4, to = x - r * 1.4;
        Mark mark = panel.view.hops[i];
        disc(cr, widget, mark, x, y, r);
        draw_hop(cr, i, x, y, r * .56);
        if (!i) continue;
        gboolean carries = panel.view.hops[LAPTOP] == GOOD && (mark == GOOD || mark == ATTENTION);
        GdkRGBA color = mark == BROKEN ? text_color(widget, 1) :
                        carries || mark == WAITING ? mark_color(widget, mark) : text_color(widget, .4);
        gdk_cairo_set_source_rgba(cr, &color);
        if (mark == BROKEN) {
            draw_mark(cr, BROKEN, (from + to) / 2, y, r * .4);
            continue;
        }
        cairo_set_line_width(cr, r * .16);
        cairo_set_line_cap(cr, CAIRO_LINE_CAP_ROUND);
        if (!carries) cairo_set_dash(cr, (double[]){0, r * .4}, 2, 0);
        line(cr, from, y, to, y);
        cairo_stroke(cr);
        cairo_set_dash(cr, NULL, 0, 0);
    }
    return TRUE;
}

// ---- widgets

static void push(GtkWidget *box, GtkWidget *child, gboolean grow) {
    gtk_box_pack_start(GTK_BOX(box), child, grow, grow, 0);
}

static GtkWidget *column(int gap, const char *style_name) {
    GtkWidget *box = gtk_box_new(GTK_ORIENTATION_VERTICAL, gap);
    if (style_name) gtk_widget_set_name(box, style_name);
    return box;
}

static GtkWidget *row(int gap, const char *style_name) {
    GtkWidget *box = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, gap);
    if (style_name) gtk_widget_set_name(box, style_name);
    return box;
}

// A drawing has no size of its own. The box around it has one.
static GtkWidget *drawing(GCallback draw, const char *style_name) {
    GtkWidget *box = row(0, style_name), *area = gtk_drawing_area_new();
    g_signal_connect(area, "draw", draw, NULL);
    push(box, area, TRUE);
    return box;
}

static GtkWidget *words(const char *text, const char *style_name) {
    GtkWidget *label = gtk_label_new(text);
    if (style_name) gtk_widget_set_name(label, style_name);
    gtk_label_set_xalign(GTK_LABEL(label), 0);
    return label;
}

// Takes the width that is there and as many lines as it needs.
static GtkWidget *paragraph(void) {
    GtkWidget *label = words(NULL, NULL);
    gtk_label_set_line_wrap(GTK_LABEL(label), TRUE);
    gtk_label_set_line_wrap_mode(GTK_LABEL(label), PANGO_WRAP_WORD_CHAR);
    gtk_label_set_max_width_chars(GTK_LABEL(label), 1);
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
    gtk_widget_set_visible(label, *text != 0);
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

static GtkWidget *named_value(GtkWidget *name, GtkWidget *value) {
    GtkWidget *box = column(2, NULL);
    push(box, name, FALSE);
    push(box, value, FALSE);
    return box;
}

// Closed details are neither a tab stop nor read aloud.
static void open_details(void) {
    gtk_widget_set_visible(panel.facts, gtk_expander_get_expanded(GTK_EXPANDER(panel.details)));
}

static GtkWidget *build_body(void) {
    GtkWidget *body = column(12, "zrelay-body");
    gtk_widget_set_margin_top(body, 18);
    gtk_widget_set_margin_start(body, 18);
    gtk_widget_set_margin_end(body, 18);

    panel.state = row(10, NULL);
    panel.badge = drawing(G_CALLBACK(draw_badge), "zrelay-badge");
    gtk_widget_set_valign(panel.badge, GTK_ALIGN_CENTER);
    panel.title = words(NULL, "zrelay-title");
    panel.reading = words(NULL, "zrelay-reading");
    push(panel.state, panel.badge, FALSE);
    push(panel.state, panel.title, TRUE);
    push(panel.state, panel.reading, FALSE);
    // Screen readers announce a notification without moving the focus.
    atk_object_set_role(gtk_widget_get_accessible(panel.state), ATK_ROLE_NOTIFICATION);

    panel.compare = gtk_grid_new();
    gtk_grid_set_column_spacing(GTK_GRID(panel.compare), 32);
    panel.code = words(NULL, "zrelay-code");
    panel.ip = words(NULL, "zrelay-code");
    GtkWidget *const compare[] = {words(TR("Device code", "기기 코드"), "zrelay-quiet"), panel.code, words("IP", "zrelay-quiet"), panel.ip};
    // Screen readers go through a grid from the last child to the first.
    for (int i = 3; i >= 0; i--) {
        gtk_widget_set_valign(compare[i], GTK_ALIGN_BASELINE);
        gtk_grid_attach(GTK_GRID(panel.compare), compare[i], i / 2, i % 2, 1, 1);
    }

    const char *ask = TR("Code shown in zRelay on the phone", "휴대폰의 zRelay에 보이는 코드");
    panel.entry = gtk_entry_new();
    gtk_widget_set_name(panel.entry, "zrelay-entry");
    name_widget(panel.entry, ask);
    gtk_entry_set_max_length(GTK_ENTRY(panel.entry), 32);
    gtk_entry_set_width_chars(GTK_ENTRY(panel.entry), 16);
    gtk_entry_set_input_hints(GTK_ENTRY(panel.entry), GTK_INPUT_HINT_NO_SPELLCHECK | GTK_INPUT_HINT_UPPERCASE_CHARS);
    panel.pair = named_value(words(ask, NULL), panel.entry);

    panel.path = drawing(G_CALLBACK(draw_path), "zrelay-path");
    atk_object_set_role(gtk_widget_get_accessible(panel.path), ATK_ROLE_IMAGE);
    GtkWidget *note = column(12, "zrelay-note");
    panel.word = words(NULL, "zrelay-word");
    panel.sentence = paragraph();
    push(note, panel.word, FALSE);
    push(note, panel.sentence, FALSE);

    push(body, panel.state, FALSE);
    push(body, panel.compare, FALSE);
    push(body, panel.pair, FALSE);
    push(body, panel.path, FALSE);
    push(body, note, FALSE);
    return body;
}

static GtkWidget *build_actions(void) {
    GtkWidget *actions = row(10, "zrelay-actions"), *pair = row(10, NULL);
    gtk_container_set_border_width(GTK_CONTAINER(actions), 18);
    panel.details = gtk_expander_new(TR("Details", "자세히"));
    gtk_expander_set_resize_toplevel(GTK_EXPANDER(panel.details), TRUE);
    gtk_widget_set_valign(panel.details, GTK_ALIGN_CENTER);
    panel.facts = column(8, NULL);
    gtk_widget_set_margin_top(panel.facts, 8);
    for (int i = 0; i < 2; i++) {
        panel.fact_names[i] = words(NULL, "zrelay-quiet");
        panel.fact_values[i] = paragraph();
        gtk_label_set_selectable(GTK_LABEL(panel.fact_values[i]), TRUE);
        push(panel.facts, named_value(panel.fact_names[i], panel.fact_values[i]), FALSE);
    }
    gtk_container_add(GTK_CONTAINER(panel.details), panel.facts);
    g_signal_connect(panel.details, "notify::expanded", G_CALLBACK(open_details), NULL);
    panel.other = gtk_button_new_with_label(TR("Pair another phone", "다른 휴대폰 등록"));
    gtk_widget_set_valign(panel.other, GTK_ALIGN_START);

    // With their labels from the start. A label that comes later is measured
    // before it has the size of the desktop's text.
    panel.stop = gtk_button_new_with_label("");
    panel.action = gtk_button_new_with_label("");
    gtk_widget_set_can_default(panel.action, TRUE);
    gtk_style_context_add_class(gtk_widget_get_style_context(panel.action), GTK_STYLE_CLASS_SUGGESTED_ACTION);
    gtk_box_set_homogeneous(GTK_BOX(pair), TRUE);
    gtk_widget_set_valign(pair, GTK_ALIGN_START);
    push(pair, panel.stop, TRUE);
    push(pair, panel.action, TRUE);
    push(actions, panel.details, TRUE);
    push(actions, panel.other, FALSE);
    gtk_box_pack_end(GTK_BOX(actions), pair, FALSE, FALSE, 0);
    return actions;
}

void panel_build(GtkApplication *application, const char *logo) {
    panel.window = gtk_application_window_new(application);
    g_signal_connect(panel.window, "destroy", G_CALLBACK(gtk_widget_destroyed), &panel.window);
    // The window has the size of its content and follows it.
    gtk_window_set_resizable(GTK_WINDOW(panel.window), FALSE);
    GtkWidget *header = gtk_header_bar_new();
    gtk_header_bar_set_title(GTK_HEADER_BAR(header), "zRelay");
    gtk_header_bar_set_has_subtitle(GTK_HEADER_BAR(header), FALSE);
    gtk_header_bar_set_show_close_button(GTK_HEADER_BAR(header), TRUE);
    gtk_window_set_title(GTK_WINDOW(panel.window), "zRelay");
    gtk_window_set_titlebar(GTK_WINDOW(panel.window), header);
    if (logo) {
        g_autoptr(GError) ignored = NULL;
        gtk_window_set_icon_from_file(GTK_WINDOW(panel.window), logo, &ignored);
    }
    g_autoptr(GtkCssProvider) css = gtk_css_provider_new();
    gtk_css_provider_load_from_data(css, style, -1, NULL);
    gtk_style_context_add_provider_for_screen(gtk_widget_get_screen(panel.window),
        GTK_STYLE_PROVIDER(css), GTK_STYLE_PROVIDER_PRIORITY_APPLICATION);
    GtkWidget *all = column(0, NULL);
    push(all, build_body(), FALSE);
    push(all, build_actions(), FALSE);
    gtk_container_add(GTK_CONTAINER(panel.window), all);
    gtk_widget_show_all(header);
    gtk_widget_show_all(all);
    open_details();
}

// ---- values

static void button(GtkWidget *widget, const char *label) {
    if (label && g_strcmp0(gtk_button_get_label(GTK_BUTTON(widget)), label)) gtk_button_set_label(GTK_BUTTON(widget), label);
    gtk_widget_set_visible(widget, label != NULL);
}

static void fact(int i, const char *name, const char *value) {
    g_autofree char *spoken = g_strconcat(name, " ", value, NULL);
    put(panel.fact_names[i], name);
    put(panel.fact_values[i], value);
    name_widget(panel.fact_values[i], spoken);
}

static void show_details(const Status *s, Details details) {
    gboolean laptop = details == THIS_LAPTOP;
    gtk_widget_set_visible(panel.details, details != NO_DETAILS);
    fact(0, laptop ? "IP" : TR("This laptop needs", "노트북에 필요한 것"),
         laptop ? s->laptop : "polkit, iproute2, systemd-resolved, IPv6, /dev/net/tun");
    fact(1, laptop ? TR("Device code", "기기 코드") : "", laptop ? s->code : "");
}

// A place has a word on screen if it is broken and the title does not say it.
// Screen readers get one for each.
static void show_path(const View *v, GString *news) {
    const char *const names[HOPS] = {TR("This laptop", "이 노트북"), TR("Phone", "휴대폰"), TR("Internet", "인터넷")};
    const char *const marks[] = {[UNKNOWN] = TR("not checked", "확인 전"), [WAITING] = TR("checking", "확인 중"), [GOOD] = TR("works", "정상"),
                                 [ATTENTION] = TR("needs attention", "확인 필요"), [BROKEN] = v->word};
    g_autoptr(GString) spoken = g_string_new(NULL);
    const char *word = v->word && v->mark != BROKEN ? v->word : "";
    for (int i = 0; i < HOPS; i++) {
        g_string_append_printf(spoken, "%s: %s. ", names[i], marks[v->hops[i]]);
        if (v->hops[i] != BROKEN || !*word) continue;
        gtk_widget_set_halign(panel.word, i == LAPTOP ? GTK_ALIGN_START : GTK_ALIGN_CENTER);
        g_string_append_printf(news, " %s: %s.", names[i], word);
    }
    name_widget(panel.path, spoken->str);
    gtk_widget_set_visible(panel.path, v->path);
    put(panel.word, word);
}

void panel_show(const Status *s, const View *v) {
    AtkObject *state = gtk_widget_get_accessible(panel.state);
    g_autoptr(GString) news = g_string_new(v->title);
    g_string_append_c(news, '.');
    panel.view = *v;

    // One mark for an exception. The path has its own.
    gtk_widget_set_visible(panel.badge, !v->path && (v->mark == ATTENTION || v->mark == BROKEN));
    gtk_widget_set_name(panel.state, v->path ? "zrelay-reply" : "");
    put(panel.title, v->title);
    put(panel.reading, v->reading);
    const char *time = TR("Response time of the phone", "휴대폰 응답 시간");
    g_autofree char *spoken = g_strconcat(time, " ", v->reading, NULL);
    gtk_widget_set_tooltip_text(panel.reading, time);
    name_widget(panel.reading, spoken);
    gtk_widget_set_visible(panel.compare, v->compare);
    put(panel.code, v->compare ? s->code : "");
    put(panel.ip, v->compare ? s->laptop : "");
    if (v->compare) g_string_append_printf(news, " %s %s, IP %s.", TR("Device code", "기기 코드"), s->code, s->laptop);
    show_path(v, news);
    put(panel.sentence, v->sentence);
    if (*v->sentence) g_string_append_printf(news, " %s", v->sentence);
    show_details(s, v->details);
    gtk_widget_set_visible(panel.other, v->other_phone);
    button(panel.stop, v->stop_label);
    button(panel.action, v->action_label);
    // Without buttons their place stays, for the moment before the window
    // closes or offers the next connection.
    gboolean none = !v->stop_label && !v->action_label;
    if (none) gtk_widget_show(panel.stop);
    gtk_widget_set_child_visible(panel.stop, !none);
    gtk_widget_queue_draw(panel.window);

    gboolean changed = g_strcmp0(atk_object_get_name(state), news->str) != 0;
    gboolean entering = v->entry && (!gtk_widget_get_visible(panel.pair) || changed);
    gtk_widget_set_visible(panel.pair, v->entry);
    if (!v->entry && !s->entered) gtk_entry_set_text(GTK_ENTRY(panel.entry), "");
    if (changed) {
        atk_object_set_name(state, news->str);
        atk_object_notify_state_change(state, ATK_STATE_SHOWING, TRUE);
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
