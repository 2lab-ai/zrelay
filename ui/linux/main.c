// GTK stays unprivileged. The paired Connect process owns discovery and cleanup.
#include <gtk/gtk.h>
#include <glib-unix.h>
#include <signal.h>
#include <string.h>

static gboolean korean;
#define TR(en,ko) (korean ? (ko) : (en))

typedef enum { IDLE, SEARCH, PAIR, INVALID, APPROVAL, CONNECTING, TUNNEL, BROWSER,
               RECONNECTING, RETRY, FAILURE, STOPPING } State;
static struct {
    GtkWidget *window, *header, *icon, *title, *detail, *entry, *action, *cancel;
    GSubprocess *child;
    GDataInputStream *output;
    char *helper;
    State state;
    gboolean closing, stopping;
} app;

static char *sibling(const char *name) {
    // A Homebrew bin/ symlink and a directly extracted executable share this path.
    g_autofree char *path = g_file_read_link("/proc/self/exe", NULL);
    if (!path) return NULL;
    g_autofree char *dir = g_path_get_dirname(path);
    return g_build_filename(dir, name, NULL);
}

static int check_installation(void) {
    g_autofree char *helper = sibling("zRelay-Connect");
    g_autofree char *logo = sibling("zrelay.svg");
    if (!helper || !logo || !g_file_test(helper, G_FILE_TEST_IS_REGULAR) ||
        !g_file_test(helper, G_FILE_TEST_IS_EXECUTABLE) || !g_file_test(logo, G_FILE_TEST_IS_REGULAR)) {
        g_printerr("Missing zRelay-Connect executable or zrelay.svg\n");
        return 1;
    }
    g_print("zRelay installed\n");
    return 0;
}

static void display(State state, const char *value) {
    const char *title = NULL, *detail = NULL, *ip = NULL;
    const char *icon = "network-wireless-symbolic";
    const char *action = NULL;
    gboolean pair = state == PAIR || state == INVALID;
    app.state = state;
    switch (state) {
    case IDLE:
        title = TR("Ready to connect", "연결 준비 완료");
        detail = TR("Start Wi-Fi in zRelay on your phone, then join that network on this computer.",
                    "휴대전화에서 zRelay의 Wi-Fi를 열고 이 컴퓨터를 해당 Wi-Fi에 연결하세요.");
        action = TR("Connect", "연결");
        break;
    case SEARCH:
    case RECONNECTING:
        title = state == SEARCH ? TR("Looking for your phone…", "휴대전화 찾는 중…")
                                : TR("Reconnecting…", "다시 연결하는 중…");
        detail = TR("Stay on your phone’s Wi-Fi, even if it says “No internet”.",
                    "‘인터넷 없음’이 표시되어도 휴대전화의 Wi-Fi 연결을 유지하세요.");
        icon = "network-wireless-acquiring-symbolic";
        break;
    case PAIR:
    case INVALID:
        title = TR("Pair your phone", "휴대전화 등록");
        detail = state == PAIR
            ? TR("Enter the 12-character pairing code shown in zRelay on your phone.",
                 "휴대전화의 zRelay에 표시된 12자리 연결 코드를 입력하세요.")
            : TR("Check the pairing code and try again. Use 12 digits or letters A–F.",
                 "휴대전화의 코드를 확인하고 숫자와 A~F로 구성된 12자리를 다시 입력하세요.");
        icon = "phone-symbolic";
        action = TR("Pair", "등록");
        break;
    case APPROVAL:
        title = TR("Approve on your phone", "휴대전화에서 승인");
        detail = TR("Match the Connect code and this computer’s IP on the phone. Tap Allow once.",
                    "휴대전화에서 Connect 기기 코드와 이 컴퓨터의 IP를 대조한 뒤 한 번 승인을 누르세요.");
        ip = value;
        icon = "phone-symbolic";
        break;
    case CONNECTING:
        title = TR("Connecting…", "연결 중…");
        detail = TR("All apps requires permission for temporary network routes and Cloudflare DNS.",
                    "모든 앱을 연결하려면 임시 네트워크 경로와 Cloudflare DNS 설정을 허용하세요.");
        ip = value;
        break;
    case TUNNEL:
        title = TR("All apps connected", "모든 앱 연결됨");
        detail = TR("Keep zRelay open for TCP, UDP and ping. Disconnect to restore network settings.",
                    "TCP, UDP, ping을 사용하려면 창을 열어 두세요. 연결을 끊으면 네트워크 설정이 복원됩니다.");
        ip = value;
        icon = "network-transmit-receive-symbolic";
        break;
    case BROWSER:
        title = TR("Browser proxy ready", "브라우저 프록시 준비 완료");
        detail = TR("Use the separate browser window. Check this computer’s IP on your phone and approve it.",
                    "별도로 열린 브라우저를 사용하세요. 휴대전화에서 이 컴퓨터의 IP를 확인하고 승인하세요.");
        ip = value;
        icon = "web-browser-symbolic";
        break;
    case RETRY:
    case FAILURE:
        title = TR("Connection interrupted", "연결 중단");
        detail = value && *value ? value :
            TR("Check your phone’s Wi-Fi and try again.", "휴대전화의 Wi-Fi를 확인하고 다시 시도하세요.");
        icon = "dialog-warning-symbolic";
        if (state == RETRY || !app.child) action = TR("Try again", "다시 시도");
        break;
    case STOPPING:
        title = TR("Disconnecting…", "연결 해제 중…");
        detail = TR("Waiting for network cleanup.", "네트워크 설정 복구를 기다리고 있습니다.");
        break;
    }
    g_autofree char *subtitle = ip ? g_strconcat(state == APPROVAL ? "" : TR("Phone · ", "휴대전화 · "), ip, NULL) : NULL;
    gtk_header_bar_set_subtitle(GTK_HEADER_BAR(app.header), subtitle);
    gtk_image_set_from_icon_name(GTK_IMAGE(app.icon), icon, GTK_ICON_SIZE_DIALOG);
    gtk_widget_set_name(app.icon, state == TUNNEL || state == BROWSER ? "connected" :
                                  state == RETRY || state == FAILURE || state == INVALID ? "warning" : "waiting");
    gtk_label_set_text(GTK_LABEL(app.title), title);
    gtk_label_set_text(GTK_LABEL(app.detail), detail);
    gtk_widget_set_visible(app.entry, pair);
    if (pair) {
        gtk_widget_grab_focus(app.entry);
        gtk_editable_select_region(GTK_EDITABLE(app.entry), 0, -1);
    } else {
        gtk_entry_set_text(GTK_ENTRY(app.entry), "");
    }
    if (action) gtk_button_set_label(GTK_BUTTON(app.action), action);
    gtk_widget_set_visible(app.action, action != NULL);
    gtk_button_set_label(GTK_BUTTON(app.cancel), state == BROWSER || state == TUNNEL
                         ? TR("Disconnect", "연결 해제") : TR("Cancel", "취소"));
    gtk_widget_set_visible(app.cancel, app.child && !app.stopping && state != FAILURE);
    if (action && !pair) gtk_widget_grab_focus(app.action);
}

static void event(const char *line) {
    if (!g_str_has_prefix(line, "@zrelay\t") || !g_utf8_validate(line, -1, NULL)) return;
    g_auto(GStrv) parts = g_strsplit(line + strlen("@zrelay\t"), "\t", 2);
    if (!parts[0] || !parts[1]) return;
    static const struct { const char *name; State state; } events[] = {
        {"pairing", PAIR}, {"invalid", INVALID}, {"searching", SEARCH}, {"approval", APPROVAL},
        {"connecting", CONNECTING}, {"tunnel", TUNNEL}, {"browser", BROWSER},
        {"disconnected", RECONNECTING}, {"error", RETRY}, {"fatal", FAILURE}
    };
    for (size_t i = 0; i < G_N_ELEMENTS(events); ++i) {
        if (!strcmp(parts[0], events[i].name) && (!app.stopping || events[i].state == FAILURE)) {
            display(events[i].state, parts[1]);
            return;
        }
    }
}

static void exited(GObject *child, GAsyncResult *result, gpointer unused) {
    (void)unused;
    gboolean ok = g_subprocess_wait_check_finish(G_SUBPROCESS(child), result, NULL);
    g_clear_object(&app.output);
    g_clear_object(&app.child);
    if (app.state == FAILURE) {
        // Keep the helper's diagnostic visible, including cleanup errors on exit.
        gtk_button_set_label(GTK_BUTTON(app.action), TR("Try again", "다시 시도"));
        gtk_widget_show(app.action);
        gtk_widget_grab_focus(app.action);
    } else if (!app.stopping || !ok) {
        display(FAILURE, TR("Connect stopped unexpectedly. Check your network settings.",
                            "Connect가 예기치 않게 종료되었습니다. 네트워크 설정을 확인하세요."));
    } else if (app.closing) {
        gtk_widget_destroy(app.window);
    } else {
        display(IDLE, NULL);
    }
    app.stopping = app.closing = FALSE;
}

static void read_line(GObject *source, GAsyncResult *result, gpointer unused) {
    (void)unused;
    g_autofree char *line = g_data_input_stream_read_line_finish(G_DATA_INPUT_STREAM(source),
                                                                 result, NULL, NULL);
    if (!line) {
        // Drain stdout before reaping the child so the last diagnostic always wins.
        g_subprocess_wait_check_async(app.child, NULL, exited, NULL);
        return;
    }
    event(line);
    g_data_input_stream_read_line_async(app.output, G_PRIORITY_DEFAULT, NULL, read_line, NULL);
}

static void start(void) {
    if (app.child) return;
    if (app.helper)
        app.child = g_subprocess_new(G_SUBPROCESS_FLAGS_STDIN_PIPE | G_SUBPROCESS_FLAGS_STDOUT_PIPE,
                                     NULL, app.helper, "-ui", "-lang", korean ? "ko" : "en", NULL);
    if (!app.child) {
        display(FAILURE, TR("Keep zRelay-Connect next to zrelay and check its execute permission.",
                            "zrelay와 같은 폴더에 zRelay-Connect가 있고 실행 권한이 있는지 확인하세요."));
        return;
    }
    app.output = g_data_input_stream_new(g_subprocess_get_stdout_pipe(app.child));
    display(SEARCH, NULL);
    g_data_input_stream_read_line_async(app.output, G_PRIORITY_DEFAULT, NULL, read_line, NULL);
}

static void send_command(const char *command) {
    GOutputStream *in = g_subprocess_get_stdin_pipe(app.child);
    g_autofree char *line = g_strconcat(command, "\n", NULL);
    if (!g_output_stream_write_all(in, line, strlen(line), NULL, NULL, NULL))
        g_output_stream_close(in, NULL, NULL);
}

static void stop(GtkWidget *widget, gpointer data) {
    (void)widget;
    (void)data;
    if (!app.child || app.stopping) return;
    app.stopping = TRUE;
    if (app.state != FAILURE) display(STOPPING, NULL);
    send_command("q");
    g_output_stream_close(g_subprocess_get_stdin_pipe(app.child), NULL, NULL);
}

static gboolean request_close(GtkWidget *window, GdkEvent *ev, gpointer data) {
    (void)ev;
    if (!app.child) return FALSE;
    app.closing = TRUE;
    stop(window, data);
    return TRUE;
}

static gboolean quit_signal(gpointer window) {
    gtk_window_close(GTK_WINDOW(window));
    return G_SOURCE_CONTINUE;
}

static gboolean pairing_code(const char *text, char code[13]) {
    size_t n = 0;
    for (const char *p = text; *p; p++) {
        if (*p == '-' || *p == ' ') continue;
        if (n == 12 || !g_ascii_isxdigit(*p)) return FALSE;
        code[n++] = g_ascii_toupper(*p);
    }
    code[n] = 0;
    return n == 12;
}

static void submit(GtkWidget *widget, gpointer data) {
    (void)widget;
    (void)data;
    if (app.stopping) return;
    if (!app.child) {
        start();
    } else if (app.state == PAIR || app.state == INVALID) {
        char code[13];
        if (!pairing_code(gtk_entry_get_text(GTK_ENTRY(app.entry)), code)) {
            display(INVALID, NULL);
            return;
        }
        display(SEARCH, NULL);
        send_command(code);
    } else if (app.state == RETRY) {
        display(SEARCH, NULL);
        send_command("r");
    }
}

static void build_window(GtkApplication *application) {
    app.window = gtk_application_window_new(application);
    gtk_window_set_title(GTK_WINDOW(app.window), "zRelay");
    gtk_window_set_default_size(GTK_WINDOW(app.window), 404, 326);
    app.header = gtk_header_bar_new();
    gtk_header_bar_set_title(GTK_HEADER_BAR(app.header), "zRelay");
    gtk_header_bar_set_show_close_button(GTK_HEADER_BAR(app.header), TRUE);
    gtk_header_bar_set_has_subtitle(GTK_HEADER_BAR(app.header), TRUE);
    gtk_window_set_titlebar(GTK_WINDOW(app.window), app.header);
    app.helper = sibling("zRelay-Connect");
    g_autofree char *logo = sibling("zrelay.svg");
    if (logo) {
        gtk_window_set_icon_from_file(GTK_WINDOW(app.window), logo, NULL);
        g_autoptr(GdkPixbuf) pix = gdk_pixbuf_new_from_file_at_size(logo, 30, 30, NULL);
        if (pix) gtk_header_bar_pack_start(GTK_HEADER_BAR(app.header), gtk_image_new_from_pixbuf(pix));
    }

    g_autoptr(GtkCssProvider) css = gtk_css_provider_new();
    gtk_css_provider_load_from_data(css,
        "#heading { font-weight: bold; font-size: 1.55em; }"
        "#connected, #waiting, #warning { padding: 16px; border-radius: 100%; }"
        "#connected { color: #239365; background: alpha(#239365, .13); }"
        "#waiting { background: alpha(currentColor, .07); }"
        "#warning { color: #d37915; background: alpha(#d37915, .12); }"
        "#code { font-family: monospace; font-size: 1.1em; letter-spacing: 1px; }"
        "button { padding: 8px 18px; }", -1, NULL);
    gtk_style_context_add_provider_for_screen(gtk_widget_get_screen(app.window),
        GTK_STYLE_PROVIDER(css), GTK_STYLE_PROVIDER_PRIORITY_APPLICATION);

    GtkWidget *body = gtk_box_new(GTK_ORIENTATION_VERTICAL, 12);
    gtk_container_set_border_width(GTK_CONTAINER(body), 26);
    gtk_container_add(GTK_CONTAINER(app.window), body);
    app.icon = gtk_image_new();
    gtk_image_set_pixel_size(GTK_IMAGE(app.icon), 34);
    gtk_widget_set_halign(app.icon, GTK_ALIGN_CENTER);
    app.title = gtk_label_new(NULL);
    gtk_widget_set_name(app.title, "heading");
    app.detail = gtk_label_new(NULL);
    gtk_label_set_justify(GTK_LABEL(app.detail), GTK_JUSTIFY_CENTER);
    gtk_label_set_line_wrap(GTK_LABEL(app.detail), TRUE);
    gtk_label_set_line_wrap_mode(GTK_LABEL(app.detail), PANGO_WRAP_WORD_CHAR);
    gtk_label_set_max_width_chars(GTK_LABEL(app.detail), 40);
    gtk_label_set_selectable(GTK_LABEL(app.detail), TRUE);
    app.entry = gtk_entry_new();
    gtk_widget_set_name(app.entry, "code");
    gtk_entry_set_alignment(GTK_ENTRY(app.entry), 0.5);
    gtk_entry_set_placeholder_text(GTK_ENTRY(app.entry), "ABCD-1234-EF56");
    gtk_entry_set_input_hints(GTK_ENTRY(app.entry), GTK_INPUT_HINT_NO_SPELLCHECK);
    atk_object_set_name(gtk_widget_get_accessible(app.entry), TR("Pairing code", "연결 코드"));

    GtkWidget *actions = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 10);
    gtk_widget_set_margin_top(actions, 8);
    gtk_box_set_homogeneous(GTK_BOX(actions), TRUE);
    app.action = gtk_button_new();
    gtk_style_context_add_class(gtk_widget_get_style_context(app.action), GTK_STYLE_CLASS_SUGGESTED_ACTION);
    app.cancel = gtk_button_new();
    gtk_box_pack_start(GTK_BOX(actions), app.cancel, TRUE, TRUE, 0);
    gtk_box_pack_start(GTK_BOX(actions), app.action, TRUE, TRUE, 0);
    gtk_box_pack_start(GTK_BOX(body), app.icon, FALSE, FALSE, 0);
    gtk_box_pack_start(GTK_BOX(body), app.title, FALSE, FALSE, 0);
    gtk_box_pack_start(GTK_BOX(body), app.detail, TRUE, TRUE, 0);
    gtk_box_pack_start(GTK_BOX(body), app.entry, FALSE, FALSE, 0);
    gtk_box_pack_start(GTK_BOX(body), actions, FALSE, FALSE, 0);
    g_signal_connect(app.action, "clicked", G_CALLBACK(submit), NULL);
    g_signal_connect(app.entry, "activate", G_CALLBACK(submit), NULL);
    g_signal_connect(app.cancel, "clicked", G_CALLBACK(stop), NULL);
    g_signal_connect(app.window, "delete-event", G_CALLBACK(request_close), NULL);
    g_unix_signal_add(SIGINT, quit_signal, app.window);
    g_unix_signal_add(SIGTERM, quit_signal, app.window);
    gtk_widget_show_all(app.header);
    gtk_widget_show_all(body);
    display(IDLE, NULL);
    gtk_widget_show(app.window);
}

static void self_test(void) {
    char code[13];
    g_assert(pairing_code("aBcD-Ef01 2345", code));
    g_assert_cmpstr(code, ==, "ABCDEF012345");
    g_assert(!pairing_code("ABCDEF012345\nq", code));
    g_assert(!pairing_code("q", code));
    g_assert(!pairing_code("123456789ABCD", code));
    g_assert(app.state == IDLE && gtk_widget_get_visible(app.action));
    event("tunnel ready");
    g_assert(app.state == IDLE);
    event("@zrelay\tpairing\t");
    g_assert(app.state == PAIR && gtk_widget_get_visible(app.entry));
    event("@zrelay\tinvalid\t");
    g_assert(app.state == INVALID && gtk_widget_get_visible(app.entry));
    event("@zrelay\tsearching\t");
    g_assert(app.state == SEARCH && !gtk_widget_get_visible(app.entry));
    event("@zrelay\tapproval\tAABB-CCDD-EEFF · 192.168.49.101");
    g_assert(app.state == APPROVAL);
    g_assert_cmpstr(gtk_header_bar_get_subtitle(GTK_HEADER_BAR(app.header)), ==, "AABB-CCDD-EEFF · 192.168.49.101");
    event("@zrelay\tconnecting\t192.168.49.1");
    g_assert(app.state == CONNECTING);
    event("@zrelay\ttunnel\t192.168.49.1");
    g_assert(app.state == TUNNEL);
    g_assert(g_str_has_suffix(gtk_header_bar_get_subtitle(GTK_HEADER_BAR(app.header)), "192.168.49.1"));
    event("@zrelay\tdisconnected\t");
    g_assert(app.state == RECONNECTING);
    event("@zrelay\tbrowser\t192.168.49.1");
    g_assert(app.state == BROWSER);
    event("@zrelay\terror\t<plain text>");
    g_assert(app.state == RETRY && gtk_widget_get_visible(app.action));
    g_assert_cmpstr(gtk_label_get_text(GTK_LABEL(app.detail)), ==, "<plain text>");
    event("@zrelay\tfatal\tClosed");
    g_assert(app.state == FAILURE);
    g_print("zRelay GTK self-test passed\n");
    gtk_widget_destroy(app.window);
}

static void activate(GtkApplication *application, gpointer testing) {
    GtkWindow *existing = gtk_application_get_active_window(application);
    if (existing) {
        gtk_window_present(existing);
        return;
    }
    build_window(application);
    if (testing) self_test();
}

int main(int argc, char **argv) {
    if (argc == 2 && !strcmp(argv[1], "--check-installation")) return check_installation();
    gboolean testing = argc == 2 && !strcmp(argv[1], "--self-test");
    if (testing) argc = 1;
    signal(SIGPIPE, SIG_IGN);
    g_set_application_name("zRelay");
    const char *lang = g_get_language_names()[0];
    korean = !strncmp(lang, "ko", 2) && strchr("_@.-", lang[2]);
    g_autoptr(GtkApplication) application = gtk_application_new("ai.twolab.zrelay",
                                        testing ? G_APPLICATION_NON_UNIQUE : 0);
    g_signal_connect(application, "activate", G_CALLBACK(activate), GINT_TO_POINTER(testing));
    int result = g_application_run(G_APPLICATION(application), argc, argv);
    g_free(app.helper);
    return result;
}
