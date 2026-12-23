#include "checks.h"
#include <gtk/gtk.h>
#include <string.h>
#include "panel.h"

// A report as the engine writes it.
static char *report(guint us, guint active, guint64 up, guint64 down, guint udp) {
    return g_strdup_printf(
        "{\"v\":1,\"phoneUs\":%u,\"via\":\"mux\",\"active\":%u,\"pending\":%u,\"dns\":%u,\"limit\":32768,\"busy\":7,"
        "\"lanes\":2,\"iface\":\"zrelay0\",\"link\":\"wlan0\",\"primary\":false,\"up\":%" G_GUINT64_FORMAT ",\"down\":%" G_GUINT64_FORMAT ",\"tcp\":%u,\"udp\":%u,"
        "\"udpShared\":true}", us, active, active > 1 ? 2 : 0, active ? 1 : 0, up, down, active - udp, udp);
}

// One line per step. An event has a space. "!name" is the engine's sentence
// for that reason. "* 13000 6 3300000 36000000 2" is a report of the running
// tunnel: phone time, connections, bytes up and down, UDP among the
// connections. "+9" lets nine seconds pass. The words are what the user or the
// end of the engine does.
#define ASKED "searching \napproval 12CD-3456-78EF · 192.168.49.212\n"
#define CONNECTS "connecting 192.168.49.1\n"
#define TUNNELS "tunnel 192.168.49.1\n"
#define FLOW(us) "* " us " 6 3300000 36000000 2\n+3\n* " us " 6 3630000 39600000 2\n"
#define UP ASKED CONNECTS TUNNELS "+60\n" FLOW("13000") "+1\n"
#define MISSED "+3\n* 0 6 3630000 39600000 2\n"
#define LOST_PHONE UP "disconnected !lost-phone\n"

// A small laptop screen.
#define SMALL_WIDTH 1366
#define SMALL_HEIGHT 768

// The path is one mark for laptop, phone and Internet, and the response time.
// The words are what a screen reader announces.
typedef struct { const char *name, *steps, *path, *buttons, *en, *ko; } Scene;
static const Scene scenes[] = {
    {"idle", "", "", "Connect",
     "Not connected. Join this laptop to the phone’s Wi-Fi first.", "연결 안 됨. 먼저 이 노트북을 휴대폰 Wi-Fi에 연결하세요."},
    {"searching", "searching \n+3", "", "Cancel",
     "Looking for your phone.", "휴대폰 찾는 중."},
    {"not-found", "searching \n+15", "", "Retry, Cancel, Pair another phone",
     "Phone not found. Turn on sharing on the phone and join its Wi-Fi on this laptop.", "휴대폰을 찾지 못함. 휴대폰에서 공유를 켜고 이 노트북을 그 Wi-Fi에 연결하세요."},
    {"pairing", "pairing ", "", "Pair, Cancel",
     "Pair your phone.", "휴대폰 등록."},
    {"code-malformed", "pairing \nbadcode", "", "Pair, Cancel",
     "Check the code. The code has 12 characters, 0–9 and A–F.", "코드 확인 필요. 코드는 숫자와 A~F로 된 12자리입니다."},
    {"code-other-phone", "pairing \ncode\nsearching \ninvalid ", "", "Pair, Cancel",
     "Check the code. The phone on this Wi-Fi has a different code.", "코드 확인 필요. 이 Wi-Fi에 있는 휴대폰의 코드와 다릅니다."},
    {"code-not-found", "pairing \ncode\nsearching \n+15", "", "Enter the code again, Cancel",
     "Phone not found. Check the code and join the phone’s Wi-Fi on this laptop.", "휴대폰을 찾지 못함. 코드를 확인하고 이 노트북을 휴대폰 Wi-Fi에 연결하세요."},
    {"approval", ASKED "+4", "", "Cancel",
     "Allow on your phone. Device code 12CD-3456-78EF, IP 192.168.49.212. Allow only if both match.", "휴대폰에서 승인하세요. 기기 코드 12CD-3456-78EF, IP 192.168.49.212. 둘 다 같을 때만 승인하세요."},
    {"approval-again", UP "disconnected !lost-approval\n+1\n" ASKED "+4", "", "Cancel",
     "Allow on your phone. Device code 12CD-3456-78EF, IP 192.168.49.212. Allow only if both match.", "휴대폰에서 승인하세요. 기기 코드 12CD-3456-78EF, IP 192.168.49.212. 둘 다 같을 때만 승인하세요."},
    {"approval-unreadable", "searching \napproval code", "", "Retry, Cancel",
     "Device code not available. Do not allow this laptop on the phone.", "기기 코드를 표시할 수 없음. 휴대폰에서 이 노트북을 승인하지 마세요."},
    {"password", ASKED "+4\n" CONNECTS "+1", "", "Cancel",
     "Allow zRelay-Connect. The permission lasts until you disconnect.", "zRelay-Connect를 허용하세요. 허용한 권한은 연결을 해제할 때까지 유지됩니다."},
    {"connecting", "searching \n" CONNECTS, "", "Cancel",
     "Connecting. The permission lasts until you disconnect.", "연결 중. 허용한 권한은 연결을 해제할 때까지 유지됩니다."},

    {"connected-first", ASKED CONNECTS TUNNELS "+1", "+.-", "Disconnect, Details",
     "Connected.", "연결됨."},
    {"connected", UP, "+++ 13 ms", "Disconnect, Details",
     "Connected.", "연결됨."},
    {"connected-quiet", ASKED CONNECTS TUNNELS "* 15000 0 0 0 0\n+3\n* 14000 1 300 200 1", "++- 14 ms", "Disconnect, Details",
     "Connected.", "연결됨."},
    {"one-miss", UP MISSED, "+.+", "Disconnect, Details",
     "Connected.", "연결됨."},
    {"slow", ASKED CONNECTS TUNNELS FLOW("640000"), "+!+ 640 ms", "Disconnect, Details",
     "Slow. In zRelay on the phone, turn on “Keep the screen on, dimmed”.", "느림. 휴대폰의 zRelay에서 ‘화면을 켠 채 어둡게’를 켜세요."},
    {"crowded", ASKED CONNECTS TUNNELS "* 13000 32000 3300000 36000000 31000\n+3\n* 13000 32000 3630000 39600000 31000", "++! 13 ms", "Disconnect, Details",
     "Too many connections. Pause apps that use a lot of traffic.", "연결이 너무 많음. 통신량이 많은 앱을 잠시 멈추세요."},
    {"silent", UP MISSED MISSED, "+x-", "Disconnect, Details",
     "Phone is not replying.", "휴대폰 응답 없음."},
    {"no-status", UP "+12", "+.-", "Disconnect, Details",
     "Checking the connection.", "연결 확인 중."},
    {"browser", "searching \n" CONNECTS "browser 192.168.49.1\n+95", "++-", "Disconnect",
     "Only the browser is connected. Use the browser window that zRelay opened.", "브라우저만 연결됨. zRelay가 연 브라우저 창을 사용하세요."},

    {"lost-phone", LOST_PHONE "+6", "-x-", "Cancel",
     "Reconnecting. Phone: No reply.", "다시 연결 중. 휴대폰: 응답 없음."},
    {"lost-phone-long", LOST_PHONE "+75", "-x-", "Retry, Cancel",
     "Reconnecting. Phone: No reply. Check that the phone is near and still sharing.", "다시 연결 중. 휴대폰: 응답 없음. 휴대폰이 가까이 있고 공유 중인지 확인하세요."},
    {"lost-session", UP "disconnected !lost-session\n+1", "-x-", "Cancel",
     "Reconnecting. Phone: Restarted.", "다시 연결 중. 휴대폰: 다시 시작됨."},
    {"lost-unconfirmed", UP "disconnected !lost-unconfirmed\n+6", "-x-", "Cancel",
     "Reconnecting. Phone: Not confirmed.", "다시 연결 중. 휴대폰: 확인 안 됨."},
    {"lost-unconfirmed-long", UP "disconnected !lost-unconfirmed\n+75", "-x-", "Retry, Cancel",
     "Reconnecting. Phone: Not confirmed. Stop sharing on the phone and start again.", "다시 연결 중. 휴대폰: 확인 안 됨. 휴대폰에서 공유를 껐다 켜세요."},
    {"lost-approval", UP "disconnected !lost-approval\n+1", "-x-", "Cancel",
     "Reconnecting. Phone: Not allowed.", "다시 연결 중. 휴대폰: 승인 안 됨."},
    {"lost-setup", UP "disconnected !setup-failed\n+25", "x--", "Retry, Cancel",
     "Reconnecting. This laptop: Not set up.", "다시 연결 중. 이 노트북: 설정 안 됨."},
    {"lost-helper", UP "disconnected !helper-stopped\n+6", "x--", "Cancel",
     "Reconnecting. This laptop: Stopped.", "다시 연결 중. 이 노트북: 중단됨."},
    {"lost-helper-silent", UP "disconnected !helper-silent\n+6", "x--", "Cancel",
     "Reconnecting. This laptop: No reply.", "다시 연결 중. 이 노트북: 응답 없음."},
    {"lost-other", UP "disconnected Something else is wrong.\n+6", "", "Cancel",
     "Reconnecting. Something else is wrong.", "다시 연결 중. Something else is wrong."},
    {"lost-retry", LOST_PHONE "+75\nretry\nsearching \n+2", "", "Cancel",
     "Reconnecting.", "다시 연결 중."},
    {"lost-retry-long", LOST_PHONE "+75\nretry\nsearching \n+25", "", "Retry, Cancel",
     "Reconnecting. Check that the phone is near and still sharing.", "다시 연결 중. 휴대폰이 가까이 있고 공유 중인지 확인하세요."},
    {"lost-allowed-again", UP "disconnected !lost-session\n+1\n" ASKED "+4\n" CONNECTS "+1", "", "Cancel",
     "Reconnecting.", "다시 연결 중."},
    {"first-lost", "searching \ndisconnected !lost-phone\n+4", "-x-", "Cancel",
     "Connecting. Phone: No reply.", "연결 중. 휴대폰: 응답 없음."},
    {"first-lost-long", "searching \ndisconnected !lost-phone\n+25", "-x-", "Retry, Cancel",
     "Connecting. Phone: No reply. Check that the phone is near and still sharing.", "연결 중. 휴대폰: 응답 없음. 휴대폰이 가까이 있고 공유 중인지 확인하세요."},
    {"browser-lost", "searching \n" CONNECTS "browser 192.168.49.1\n+95\ndisconnected \n+6", "", "Cancel",
     "Reconnecting.", "다시 연결 중."},

    {"data-limit", ASKED "error !data-limit", "", "Cancel",
     "Phone data limit reached. Raise the data limit in zRelay on the phone.", "휴대폰 데이터 한도 도달. 휴대폰의 zRelay에서 데이터 한도를 늘리세요."},
    {"data-limit-long", ASKED "error !data-limit\n+25", "", "Retry, Cancel",
     "Phone data limit reached. Raise the data limit in zRelay on the phone.", "휴대폰 데이터 한도 도달. 휴대폰의 zRelay에서 데이터 한도를 늘리세요."},
    {"cannot-allow", ASKED "error !cannot-allow", "", "Cancel",
     "Phone cannot allow laptops now. Turn on All apps on the phone and start sharing again.", "휴대폰에서 승인할 수 없음. 휴대폰에서 모든 앱을 켜고 공유를 다시 시작하세요."},
    {"not-confirmed", ASKED "error !not-confirmed", "", "Cancel, Details",
     "Approval not confirmed. Block this laptop on the phone, unblock it and allow the new request.", "승인을 확인하지 못함. 휴대폰에서 이 노트북을 차단했다가 차단 해제한 뒤 새 요청을 승인하세요."},
    {"phone-update", "searching \nerror !phone-update", "", "Cancel",
     "Phone app needs an update. Update zRelay on the phone and start sharing again.", "휴대폰 앱 업데이트 필요. 휴대폰의 zRelay를 업데이트하고 공유를 다시 시작하세요."},
    {"routes", ASKED CONNECTS "error !routes", "", "Retry, Cancel, Details",
     "Network routes not set. Turn off other VPNs and stay on the phone’s Wi-Fi.", "네트워크 경로를 설정하지 못함. 다른 VPN을 끄고 휴대폰 Wi-Fi 연결을 유지하세요."},
    {"dns", ASKED CONNECTS "error !dns", "", "Retry, Cancel, Details",
     "DNS not set. Turn on systemd-resolved and turn off other VPNs.", "DNS를 설정하지 못함. systemd-resolved를 켜고 다른 VPN을 끄세요."},
    {"adapter", ASKED CONNECTS "error !adapter", "", "Retry, Cancel, Details",
     "Network adapter did not start. Quit other VPNs and other copies of zRelay.", "네트워크 어댑터가 시작되지 않음. 다른 VPN과 따로 실행 중인 zRelay를 종료하세요."},
    {"routes-retry", ASKED CONNECTS "error !routes\n+25\nretry\nsearching \n" CONNECTS, "", "Cancel",
     "Connecting.", "연결 중."},

    {"blocked", ASKED "error !blocked", "", "Retry, Cancel, Details",
     "Blocked on the phone. Unblock this laptop in zRelay on the phone.", "휴대폰에서 차단됨. 휴대폰의 zRelay에서 이 노트북을 차단 해제하세요."},
    {"no-password", ASKED CONNECTS "+9\nerror !no-password", "", "Retry, Cancel, Details",
     "Administrator password needed.", "관리자 암호 필요."},
    {"setup-failed", ASKED CONNECTS "error !setup-failed", "", "Retry, Cancel, Details",
     "Laptop setup did not finish.", "노트북 설정이 끝나지 않음."},
    {"helper-stopped", UP "error !helper-stopped", "", "Retry, Cancel",
     "Connection stopped on this laptop.", "이 노트북에서 연결이 중단됨."},
    {"cleanup", UP "error !cleanup", "", "Retry, Cancel",
     "Network settings not confirmed. If this laptop is offline without zRelay, restart it.", "네트워크 설정 복구를 확인하지 못함. zRelay 없이도 인터넷이 안 되면 노트북을 다시 시작하세요."},
    {"lost-contact", UP "error !lost-contact", "", "Retry, Cancel",
     "Phone connection lost. Check that the phone is near and still sharing.", "휴대폰과 연결 끊김. 휴대폰이 가까이 있고 공유 중인지 확인하세요."},
    {"no-browser", "searching \n" CONNECTS "error !no-browser", "", "Retry, Cancel",
     "No browser found. Install Chrome, Chromium or Edge, or turn on All apps on the phone.", "브라우저를 찾지 못함. Chrome, Chromium, Edge 중 하나를 설치하거나 휴대폰에서 모든 앱을 켜세요."},
    {"error", "searching \nerror <b>Setup page</b> returned HTTP 503 & closed", "", "Retry, Cancel",
     "Connection issue. <b>Setup page</b> returned HTTP 503 & closed", "연결 문제. <b>Setup page</b> returned HTTP 503 & closed"},

    {"running", "fatal !running\ncrash", "", "Retry",
     "Connect is already running. Quit the other zRelay Connect on this laptop.", "Connect가 이미 실행 중. 이 노트북에서 실행 중인 다른 zRelay Connect를 종료하세요."},
    {"record", "fatal !record\ncrash", "", "Pair again",
     "Saved phone is unreadable.", "저장된 휴대폰을 읽을 수 없음."},
    {"cleanup-at-end", UP "stop\nfatal !cleanup\ncrash", "", "Retry",
     "Network settings not confirmed. If this laptop is offline without zRelay, restart it.", "네트워크 설정 복구를 확인하지 못함. zRelay 없이도 인터넷이 안 되면 노트북을 다시 시작하세요."},
    {"missing", "missing", "", "Retry",
     "zRelay-Connect did not start. Keep all files of the ZIP in one folder and allow zRelay-Connect to run.", "zRelay-Connect를 시작하지 못함. ZIP의 파일을 모두 한 폴더에 두고 zRelay-Connect에 실행 권한을 주세요."},
    {"stopped", UP "crash", "", "Retry",
     "Connect stopped unexpectedly. If this laptop is offline without zRelay, restart it.", "Connect가 예기치 않게 종료됨. zRelay 없이도 인터넷이 안 되면 노트북을 다시 시작하세요."},
    {"disconnecting", UP "stop", "", "",
     "Disconnecting.", "연결 해제 중."},
    {"quitting", UP "quit", "", "",
     "Quitting.", "종료 중."},
    {"still-checking", UP "quit\n+45", "", "Quit zRelay",
     "Network settings not confirmed. If this laptop is offline without zRelay, restart it.", "네트워크 설정 복구를 확인하지 못함. zRelay 없이도 인터넷이 안 되면 노트북을 다시 시작하세요."},
};

static gint64 test_clock;

// Returns whether every event counted.
static gboolean play(Status *s, const char *steps) {
    gboolean all = TRUE;
    g_auto(GStrv) lines = g_strsplit(steps, "\n", -1);
    for (char **step = lines; *step; step++) {
        char *space = strchr(*step, ' ');
        if (!**step) continue;
        if (**step == '+') {
            test_clock += g_ascii_strtoll(*step + 1, NULL, 10) * SECOND;
        } else if (**step == '*') {
            guint64 n[5] = {0};
            char *p = *step + 1;
            for (int i = 0; i < 5; i++) n[i] = g_ascii_strtoull(p, &p, 10);
            g_autofree char *json = report((guint)n[0], (guint)n[1], n[2], n[3], (guint)n[4]);
            g_autofree char *line = g_strconcat("@zrelay\tlinkstats\t", json, NULL);
            all &= status_event(s, line, test_clock);
        } else if (space) {
            *space++ = 0;
            const Reason *why = *space == '!' ? reason_named(space + 1) : NULL;
            g_assert(why || *space != '!');
            g_autofree char *line = g_strconcat("@zrelay\t", *step, "\t", why ? TR(why->engine[0].en, why->engine[0].ko) : space, NULL);
            all &= status_event(s, line, test_clock);
        } else if (!strcmp(*step, "code") || !strcmp(*step, "badcode")) {
            status_code(s, **step == 'c', test_clock);
        } else if (!strcmp(*step, "retry")) {
            status_retry(s, test_clock);
        } else if (!strcmp(*step, "stop") || !strcmp(*step, "quit")) {
            s->closing = **step == 'q';
            status_stop(s, test_clock);
        } else if (!strcmp(*step, "end") || !strcmp(*step, "crash")) {
            status_end(s, **step == 'e', test_clock);
        } else {
            g_assert_cmpstr(*step, ==, "missing");
            status_missing(s, test_clock);
        }
    }
    return all;
}

static gboolean stage(Status *s, const char *steps, View *v) {
    status_clear(s);
    test_clock = 1000 * SECOND;
    if (*steps) status_begin(s, test_clock);
    gboolean all = play(s, steps);
    status_view(s, test_clock, v);
    return all;
}

static void look(Status *s, const char *steps, View *v) {
    play(s, steps);
    status_view(s, test_clock, v);
}

static char *path_row(const View *v) {
    static const char marks[] = {[UNKNOWN] = '-', [WAITING] = '.', [GOOD] = '+', [ATTENTION] = '!', [BROKEN] = 'x'};
    if (!v->path) return g_strdup("");
    return g_strdup_printf("%c%c%c%s%s", marks[v->hops[LAPTOP]], marks[v->hops[PHONE]], marks[v->hops[INTERNET]],
                           *v->reading ? " " : "", v->reading);
}

// The one button that is filled comes first.
static char *button_row(const View *v) {
    GString *out = g_string_new(v->action_label);
    const char *const others[] = {v->stop_label, v->other_phone ? TR("Pair another phone", "다른 휴대폰 등록") : NULL, v->details ? TR("Details", "자세히") : NULL};
    for (guint i = 0; i < G_N_ELEMENTS(others); i++)
        if (others[i]) g_string_append_printf(out, "%s%s", out->len ? ", " : "", others[i]);
    return g_string_free(out, FALSE);
}

static void settle(void) {
    // A size request, the answer of the X server and the drawing after it.
    for (int i = 0; i < 6; i++) {
        while (gtk_events_pending()) gtk_main_iteration();
        gdk_display_sync(gdk_display_get_default());
        g_usleep(4000);
    }
}

// Text of twice the size needs a process that starts with it.
static gboolean large(void) { return g_getenv("GDK_DPI_SCALE") != NULL; }

static gboolean repeat_large(const char *mode, const char *argument) {
    g_auto(GStrv) environment = g_environ_setenv(g_get_environ(), "GDK_DPI_SCALE", "2", TRUE);
    g_autofree char *self = g_file_read_link("/proc/self/exe", NULL);
    char *arguments[] = {self, (char *)mode, (char *)argument, NULL};
    int status = 1;
    return self && g_spawn_sync(NULL, arguments, environment, 0, NULL, NULL, NULL, NULL, &status, NULL) && !status;
}

static GtkApplication *application;

// A new window for each look, as after a new start.
static void open_panel(gboolean dark) {
    // The theme of the system may be missing here, and its stand-in has no
    // dark variant. GTK_THEME still selects another one.
    g_object_set(gtk_settings_get_default(), "gtk-theme-name", "Adwaita", "gtk-application-prefer-dark-theme", dark, NULL);
    if (!application) {
        application = gtk_application_new("ai.twolab.zrelay.check", G_APPLICATION_NON_UNIQUE);
        g_application_register(G_APPLICATION(application), NULL, NULL);
    }
    if (panel.window) gtk_widget_destroy(panel.window);
    panel = (Panel){0};
    panel_build(application, NULL);
    gtk_widget_show(panel.window);
    settle();
    GdkRGBA back = {0};
    g_assert(gtk_style_context_lookup_color(gtk_widget_get_style_context(panel.window), "theme_bg_color", &back));
    if (!g_getenv("GTK_THEME")) g_assert_cmpint(back.red + back.green + back.blue < 1.5, ==, dark);
}

static void close_panel(void) {
    gtk_widget_destroy(panel.window);
    g_clear_object(&application);
}

// ---- text

static void collect(const char *line, gpointer lines) { g_ptr_array_add(lines, g_strdup(line)); }

static void test_text(void) {
    char code[13];
    g_assert(pairing_code("aBcD-Ef01 2345", code));
    g_assert_cmpstr(code, ==, "ABCDEF012345");
    g_assert(!pairing_code("ABCDEF012345\nq", code));
    g_assert(!pairing_code("q", code));
    g_assert(!pairing_code("", code));
    g_assert(!pairing_code("123456789ABCD", code));

    // Lines arrive in any pieces. One that never ends takes no memory and
    // leaves nothing behind that looks like an event.
    g_autoptr(GPtrArray) got = g_ptr_array_new_with_free_func(g_free);
    Lines *lines = g_new0(Lines, 1);
    const char pieces[] = "one\ntw";
    lines_feed(lines, pieces, 6, collect, got);
    lines_feed(lines, "o\n", 2, collect, got);
    for (int i = 0; i < 3 * LINE_MOST; i++) lines_feed(lines, "x", 1, collect, got);
    lines_feed(lines, "@zrelay\ttunnel\t1\nnext\n", 22, collect, got);
    lines_feed(lines, "a\0b\nlast\n", 9, collect, got);
    g_assert_cmpuint(got->len, ==, 4);
    g_assert_cmpstr(got->pdata[1], ==, "two");
    g_assert_cmpstr(got->pdata[2], ==, "next");
    g_assert_cmpstr(got->pdata[3], ==, "last");
    g_free(lines);

    g_autofree char *plain = clean_text(" a\x1b[31m\u202eb\u200b\u2028" "c\xc2\x85 ");
    g_assert_cmpstr(plain, ==, "a[31mbc");
    g_autofree char *bytes = clean_text("a\xff\xed\xa0\x80" "b\xe2\x80");
    g_assert_cmpstr(bytes, ==, "ab");
    GString *many = g_string_new(NULL);
    for (int i = 0; i < 1000; i++) g_string_append(many, "가");
    g_autofree char *cut = clean_text(many->str);
    g_assert_cmpint(g_utf8_strlen(cut, -1), ==, TEXT_MOST + 1);
    g_string_free(many, TRUE);
}

// ---- link statistics

static char *stats(const char *from, const char *to) {
    char *line = report(13000, 6, 3300000, 36000000, 2);
    if (!from) return line;
    g_auto(GStrv) parts = g_strsplit(line, from, 2);
    g_assert(parts[1]);
    g_free(line);
    return g_strjoinv(to, parts);
}

static void test_stats(void) {
    LinkStats row;
    g_autofree char *good = stats(NULL, NULL);
    g_assert(link_stats_parse(good, &row));
    g_assert(row.phone_us == 13000 && row.active == 6 && row.pending == 2 && row.limit == 32768);
    g_assert(row.down == 36000000 && row.tcp == 4);
    for (gsize i = 0; i < strlen(good); i++) {
        g_autofree char *part = g_strndup(good, i);
        g_assert(!link_stats_parse(part, &row));
    }
    static const char *const accepted[][2] = {
        {"13000", "0"}, {"13000", "1500000"}, {"\"wlan0\"", "\"\""}, {"\"up\":3300000", "\"up\":18446744073709551615"},
        {"\"v\":1,", "\"v\":1,\"later\":5,\"mode\":\"full\",\"fine\":true,"},
        {"\"via\":\"mux\"", "\"later\":0,\"via\":\"mux\""},
    };
    for (gsize i = 0; i < G_N_ELEMENTS(accepted); i++) {
        g_autofree char *line = stats(accepted[i][0], accepted[i][1]);
        g_assert(link_stats_parse(line, &row));
    }
    static const char *const refused[][2] = {
        {"\"v\":1", "\"v\":2"}, {"\"v\":1,", ""}, {"\"v\":1,", "\"v\":1,\"v\":1,"}, {"13000", "1500001"}, {"13000", "-1"},
        {"13000", "13000.5"}, {"13000", "013"}, {"13000", "\"13000\""}, {"13000", ""}, {"mux", "vpn"}, {"mux", "direct"},
        {"\"active\":6", "\"active\":7"}, {"\"active\":6", "\"active\":32769"}, {"\"pending\":2", "\"pending\":7"},
        {"\"dns\":1", "\"dns\":7"}, {"32768", "15"}, {"32768", "32769"}, {"32768", "5"}, {"\"lanes\":2", "\"lanes\":5"},
        {"\"lanes\":2", "\"lanes\":0"}, {"\"tcp\":4", "\"tcp\":5"}, {"\"up\":3300000", "\"up\":18446744073709551616"},
        {"\"up\":3300000", "\"up\":99999999999999999999999999"}, {"zrelay0", "zrelay0 <b>"}, {"zrelay0", "sixteencharacter"},
        {"\"primary\":false", "\"primary\":0"}, {"\"primary\":false", "\"primary\":null"}, {"}", "}}"}, {"}", "} "},
        {"{", "{ "}, {"{", "[{"}, {"}", ",}"}, {"\"v\"", "v"}, {"\"wlan0\"", "\"wl\\u0061n0\""}, {"\"wlan0\"", "{\"a\":1}"},
    };
    for (gsize i = 0; i < G_N_ELEMENTS(refused); i++) {
        g_autofree char *line = stats(refused[i][0], refused[i][1]);
        g_assert(!link_stats_parse(line, &row));
    }
    g_autofree char *space = g_strnfill(600, ' ');
    g_autofree char *large = g_strconcat(good, space, NULL);
    g_assert(!link_stats_parse(large, &row));
}

// ---- what happens to a session

// A sentence that the window explains reaches its words in both languages, and
// a scene shows it.
static void test_reasons(void) {
    for (guint i = 0; i < reason_count; i++) {
        const Reason *why = &reasons[i];
        gboolean shown = FALSE;
        for (guint k = 0; k < G_N_ELEMENTS(why->engine) && why->engine[k].en; k++) {
            g_autofree char *en = clean_text(why->engine[k].en), *ko = clean_text(why->engine[k].ko);
            g_assert(reason_for(en) == why && reason_for(ko) == why);
        }
        for (gsize n = 0; n < G_N_ELEMENTS(scenes); n++) {
            Status s = {0};
            View v;
            stage(&s, scenes[n].steps, &v);
            shown |= s.reason == why && (s.phase == LOST || why->title.en);
            status_clear(&s);
        }
        if (!shown) g_error("no scene shows \"%s\"", why->name);
    }
}

// Linux asks for the password on the first connection of a run, after another
// phone was paired and after the engine lost its permission. The window
// announces it then and at no other time.
static void test_password(void) {
    static const struct { Prompt want; const char *steps; } trials[] = {
        {ASKS_MAYBE, "searching \n" CONNECTS},
        {ASKS, ASKED CONNECTS},
        {ASKS, ASKED CONNECTS "disconnected !lost-phone\n" CONNECTS},     // The password window is still open.
        {ASKS, ASKED CONNECTS "disconnected !lost-session\n" ASKED CONNECTS},
        {ASKS_NOT, LOST_PHONE "retry\nsearching \n" CONNECTS},
        {ASKS_NOT, UP "disconnected !lost-approval\n" ASKED CONNECTS},
        {ASKS_NOT, UP "disconnected !lost-session\n" ASKED CONNECTS},
        {ASKS_NOT, LOST_PHONE "error !data-limit\n" ASKED CONNECTS},
        {ASKS_NOT, LOST_PHONE "error !blocked\nretry\nsearching \n" CONNECTS},
        {ASKS_NOT, UP "error !routes\n" ASKED CONNECTS},
        {ASKS, LOST_PHONE "error !helper-stopped\nretry\nsearching \n" CONNECTS},
        {ASKS, UP "error !helper-stopped\nretry\n" ASKED CONNECTS},
        {ASKS, UP "error !cleanup\nretry\nsearching \n" CONNECTS},
        {ASKS_NOT, UP "error Something else\nretry\nsearching \n" CONNECTS},
        {ASKS_MAYBE, UP "disconnected \npairing \ncode\nsearching \n" CONNECTS},
        {ASKS_MAYBE, "searching \n" CONNECTS "browser 192.168.49.1\ndisconnected \n" CONNECTS},
        {ASKS_NOT, UP "disconnected !lost-session\n" CONNECTS "browser 192.168.49.1\ndisconnected \n" ASKED CONNECTS},
        {ASKS, UP "disconnected !lost-session\n" CONNECTS "browser 192.168.49.1\ndisconnected \nerror !helper-stopped\nretry\nsearching \n" CONNECTS},
        // Only a helper with the permission can say this on the first attempt.
        {ASKS_NOT, ASKED CONNECTS "disconnected !lost-approval\nsearching \n" CONNECTS},
        {ASKS_NOT, ASKED CONNECTS "disconnected !setup-failed\nsearching \n" CONNECTS},
        {ASKS_NOT, ASKED CONNECTS "disconnected !helper-silent\nsearching \n" CONNECTS},
        {ASKS_NOT, ASKED CONNECTS "error !routes\nretry\nsearching \n" CONNECTS},
        {ASKS_NOT, ASKED CONNECTS "error !dns\nretry\nsearching \n" CONNECTS},
        {ASKS_NOT, ASKED CONNECTS "error !adapter\nretry\nsearching \n" CONNECTS},
        // The same reasons as an error mean that the engine has to ask again.
        {ASKS, ASKED CONNECTS "error !no-password\nretry\nsearching \n" CONNECTS},
        {ASKS, ASKED CONNECTS "error !setup-failed\nretry\nsearching \n" CONNECTS},
        {ASKS, UP "error !lost-contact\nretry\nsearching \n" CONNECTS},
        {ASKS, UP "error !lost-phone\nretry\nsearching \n" CONNECTS},
        {ASKS, UP "error !lost-session\nretry\nsearching \n" CONNECTS},
        {ASKS, UP "error !lost-approval\nretry\nsearching \n" CONNECTS},
    };
    for (gsize i = 0; i < G_N_ELEMENTS(trials); i++) {
        Status s = {0};
        View v;
        g_assert(stage(&s, trials[i].steps, &v));
        if (s.prompt != trials[i].want) g_error("password trial %d: %d, expected %d", (int)i, s.prompt, trials[i].want);
        g_assert_cmpint(!strcmp(v.title, TR("Allow zRelay-Connect", "zRelay-Connect를 허용하세요")), ==, s.prompt == ASKS);
        g_assert_cmpstr(v.sentence, ==, s.prompt == ASKS_NOT ? "" : TR("The permission lasts until you disconnect.", "허용한 권한은 연결을 해제할 때까지 유지됩니다."));
        status_clear(&s);
    }
}

// The longest message of the engine still fits.
static void test_longest(void) {
    Status s = {0};
    View v;
    int width, after, height;
    GString *steps = g_string_new("searching \nerror ");
    for (int i = 0; i < TEXT_MOST; i++) g_string_append(steps, i % 8 == 7 ? " " : "가");
    gtk_window_get_size(GTK_WINDOW(panel.window), &width, NULL);
    stage(&s, steps->str, &v);
    panel_show(&s, &v);
    settle();
    gtk_window_get_size(GTK_WINDOW(panel.window), &after, &height);
    g_assert_cmpint(g_utf8_strlen(v.sentence, -1), >=, TEXT_MOST - 1);
    g_assert_cmpint(after, ==, width);
    g_assert_cmpint(height, <=, SMALL_HEIGHT);
    g_string_free(steps, TRUE);
    status_clear(&s);
}

static void test_readings(void) {
    Status s = {0};
    View v;
    stage(&s, ASKED CONNECTS TUNNELS "+3\n* 13000 6 3300000 36000000 2", &v);
    g_assert(v.hops[INTERNET] == UNKNOWN);
    g_assert_cmpstr(v.reading, ==, "13 ms");
    look(&s, "+3\n* 199000 6 3630000 39600000 2", &v);
    g_assert_cmpstr(v.reading, ==, "199 ms");
    g_assert(v.mark == GOOD && v.hops[INTERNET] == GOOD);
    look(&s, "+3\n* 200000 6 3630000 39600000 2", &v);
    g_assert(v.mark == ATTENTION);
    look(&s, "+3\n* 1240000 6 3630000 39600000 2", &v);
    g_assert_cmpstr(v.reading, ==, "1.2 s");
    // Old traffic proves nothing about the Internet, and neither do counters
    // that start over, a gap or bytes without an open TCP connection.
    look(&s, "+3\n* 13000 6 10 20 2\n+10\n* 13000 6 3630000 39600000 2", &v);
    for (int i = 0; i < 6; i++) look(&s, "+3\n* 13000 6 3630000 39600000 2", &v);
    g_assert(v.hops[INTERNET] == UNKNOWN);
    look(&s, "+3\n* 13000 6 3630000 49600000 6", &v);
    g_assert(v.hops[INTERNET] == UNKNOWN);

    // One missed check is a reading, two are a break.
    look(&s, "+3\n* 0 6 3630000 49600000 2", &v);
    g_assert(v.mark == GOOD && v.hops[PHONE] == WAITING && !*v.reading);
    look(&s, "+3\n* 0 6 3630000 49600000 2", &v);
    g_assert(v.mark == BROKEN && v.hops[PHONE] == BROKEN && !v.action_label);
    look(&s, "+3\n* 12000 6 3630000 49600000 2\n+8", &v);
    g_assert(v.mark == GOOD);
    look(&s, "+1", &v);
    g_assert(v.mark == WAITING && !v.action_label && !*v.reading);
    // No report at all, not even one.
    stage(&s, ASKED CONNECTS TUNNELS "+9", &v);
    g_assert(v.mark == WAITING && v.hops[PHONE] == WAITING);
    status_clear(&s);
}

static void test_recovery(void) {
    Status s = {0};
    View v;
    stage(&s, LOST_PHONE "+19", &v);
    g_assert(!v.action_label && v.stop_label);
    look(&s, "+1", &v);
    g_assert(v.action == RETRY_NOW);
    // The command shows that it arrived.
    look(&s, "+1\nretry\nsearching \n+1", &v);
    g_assert(!v.action_label);
    look(&s, "+19", &v);
    g_assert(v.action == RETRY_NOW);
    // After an error and a request on the way it is still the same loss.
    look(&s, "error !data-limit\n+10\n" ASKED "+4\n" CONNECTS "+5", &v);
    g_assert_cmpstr(v.title, ==, TR("Reconnecting", "다시 연결 중"));
    // The engine goes from a reason to a tunnel without a word in between.
    static const char *const reasons_up[] = {"disconnected !lost-phone\n", "error !routes\n", "error !data-limit\n", "error !blocked\n"};
    for (gsize i = 0; i < G_N_ELEMENTS(reasons_up); i++) {
        g_autofree char *steps = g_strconcat(UP, reasons_up[i], "+30\n" TUNNELS "+1", NULL);
        g_assert(stage(&s, steps, &v));
        g_assert(v.mark == GOOD && !s.lost && !s.failing && !s.message && s.prompt == ASKS_NOT && !*v.reading);
    }
    // A link that goes away wins over what was wrong before.
    look(&s, "error !routes\n+30\ndisconnected !lost-phone\n+1", &v);
    g_assert(v.mark == WAITING && v.hops[PHONE] == BROKEN && v.hops[LAPTOP] == UNKNOWN);
    // Another phone starts from nothing.
    look(&s, "pairing ", &v);
    g_assert(v.entry && !v.path && !s.lost && !*s.code);
    // Once the phone has answered, its code is known.
    static const char *const answers[] = {"approval x", "connecting x", "disconnected x", "error x"};
    for (gsize i = 0; i < G_N_ELEMENTS(answers); i++) {
        g_autofree char *steps = g_strconcat("pairing \ncode\nsearching \n", answers[i], "\nretry\nsearching \n+15", NULL);
        stage(&s, steps, &v);
        g_assert(v.other_phone && !strstr(v.sentence, TR("code", "코드")));
    }

    // A last report arrives after the end of its tunnel and changes nothing.
    g_assert(!stage(&s, LOST_PHONE "* 13000 6 0 0 2", &v));
    g_assert(s.phase == LOST);
    // While the engine ends, only its last words count.
    g_assert(!stage(&s, UP "stop\ndisconnected \nsearching \nerror x", &v));
    g_assert(s.phase == STOPPING && !v.stop_label && !v.action_label);
    look(&s, "fatal !cleanup", &v);
    g_assert(s.phase == FAILURE && !v.action_label && !v.stop_label);
    look(&s, "+45", &v);
    g_assert(v.action == QUIT && status_overdue(&s, test_clock));
    look(&s, "crash", &v);
    g_assert(v.action == RETRY_NOW);

    // The window goes with the engine only when nothing went wrong.
    static const struct { const char *steps; gboolean ok, goes; Phase phase; const char *reason; } ends[] = {
        {UP "stop", TRUE, FALSE, IDLE, NULL}, {UP "quit", TRUE, TRUE, IDLE, NULL}, {"quit", TRUE, TRUE, IDLE, NULL},
        {UP "quit", FALSE, FALSE, FAILURE, "cleanup"}, {UP "stop", FALSE, FALSE, FAILURE, "cleanup"},
        {UP "quit\nfatal !cleanup", FALSE, FALSE, FAILURE, "cleanup"}, {UP, TRUE, FALSE, FAILURE, "stopped"},
        {"fatal !running", FALSE, FALSE, FAILURE, "running"},
    };
    for (gsize i = 0; i < G_N_ELEMENTS(ends); i++) {
        stage(&s, ends[i].steps, &v);
        g_assert_cmpint(status_end(&s, ends[i].ok, test_clock), ==, ends[i].goes);
        g_assert(s.phase == ends[i].phase && !s.running && !s.closing);
        g_assert(s.reason == (ends[i].reason ? reason_named(ends[i].reason) : NULL));
    }

    // Large type shows checked values or nothing.
    static const char *const requests[] = {
        "", "12CD-3456-78EF", "12CD-3456-78EF · ", "12CD-3456-78EF · 192.168.49.1234", "12CD-3456-78EF · 192.168.49.1 x",
        "12cd-3456-78EF · 192.168.49.1", "12CD-3456-78EFF · 192.168.49.1", "12CD-3456-78EF · fe80::1",
        "12CD-3456 78EF · 192.168.49.1", "12CD-3456-78EF · <b>1</b>"
    };
    for (gsize i = 0; i < G_N_ELEMENTS(requests); i++) {
        g_autofree char *steps = g_strconcat("approval ", requests[i], NULL);
        stage(&s, steps, &v);
        g_assert(s.phase == APPROVAL && !v.compare && !*s.code && !*s.laptop && strstr(v.sentence, TR("Do not allow", "승인하지 마세요")));
    }
    static const char *const ignored[] = {
        "tunnel ready", "@zrelay\ttunnel", "@zrelay\tunknown\t1", "@zrelay\ttunnel\xff\t1", " @zrelay\ttunnel\t1", "@zrelay\tlinkstats\t{}"
    };
    status_clear(&s);
    for (gsize i = 0; i < G_N_ELEMENTS(ignored); i++) {
        g_assert(!status_event(&s, ignored[i], 1));
        g_assert(s.phase == IDLE);
    }
    // A detail that is not valid text still tells what happened.
    g_assert(status_event(&s, "@zrelay\terror\topen /home/\xff: denied", 1));
    g_assert_cmpstr(s.message, ==, "open /home/: denied");
    status_clear(&s);
}

// ---- the window

static void labels(GtkWidget *widget, gpointer all) {
    if (!gtk_widget_get_visible(widget)) return;
    if (GTK_IS_LABEL(widget)) g_ptr_array_add(all, widget);
    if (GTK_IS_CONTAINER(widget)) gtk_container_forall(GTK_CONTAINER(widget), labels, all);
}

static void named(GtkWidget *widget, gpointer unused) {
    if (!gtk_widget_get_visible(widget)) return;
    if (gtk_widget_get_can_focus(widget)) {
        const char *name = atk_object_get_name(gtk_widget_get_accessible(widget));
        if (!name || !*name) g_error("%s has no name for screen readers", G_OBJECT_TYPE_NAME(widget));
        // The title of an expander is what takes the click.
        GtkWidget *target = GTK_IS_EXPANDER(widget) ? gtk_expander_get_label_widget(GTK_EXPANDER(widget)) : widget;
        if (!GTK_IS_LABEL(widget) && gtk_widget_get_allocated_height(target) < 24)
            g_error("%s is only %d px high", G_OBJECT_TYPE_NAME(widget), gtk_widget_get_allocated_height(target));
    }
    if (GTK_IS_CONTAINER(widget)) gtk_container_forall(GTK_CONTAINER(widget), named, unused);
}

static void filled(GtkWidget *widget, gpointer count) {
    if (!gtk_widget_get_visible(widget)) return;
    if (GTK_IS_BUTTON(widget) && gtk_style_context_has_class(gtk_widget_get_style_context(widget), GTK_STYLE_CLASS_SUGGESTED_ACTION)) ++*(int *)count;
    if (GTK_IS_CONTAINER(widget)) gtk_container_forall(GTK_CONTAINER(widget), filled, count);
}

static void test_scene(const Scene *scene, int *width, int *steady) {
    int percent = large() ? 200 : 100;
    Status s = {0};
    View shown;
    if (!stage(&s, scene->steps, &shown)) g_error("%s: an event does not count", scene->name);
    panel_show(&s, &shown);
    gtk_expander_set_expanded(GTK_EXPANDER(panel.details), TRUE);
    settle();
    const View *v = &panel.view;
    g_autofree char *path = path_row(v), *buttons = button_row(v);
    g_assert_cmpstr(path, ==, scene->path);
    if (!korean) g_assert_cmpstr(buttons, ==, scene->buttons);
    g_assert_cmpstr(atk_object_get_name(gtk_widget_get_accessible(panel.state)), ==, TR(scene->en, scene->ko));
    g_assert_cmpstr(gtk_label_get_text(GTK_LABEL(panel.title)), ==, v->title);
    g_assert_cmpstr(gtk_label_get_text(GTK_LABEL(panel.sentence)), ==, v->sentence);
    g_assert_cmpint(gtk_widget_get_visible(panel.action), ==, v->action != NO_ACTION);
    g_assert_cmpint(gtk_widget_get_mapped(panel.stop), ==, v->stop_label != NULL);
    g_assert_cmpint(gtk_widget_get_visible(panel.other), ==, v->other_phone);
    g_assert_cmpint(gtk_widget_get_visible(panel.details), ==, v->details != NO_DETAILS);
    g_assert_cmpint(gtk_widget_get_visible(panel.pair), ==, s.phase == PAIR);
    g_assert_cmpint(gtk_widget_get_visible(panel.compare), ==, *s.code && s.phase == APPROVAL);
    g_assert_cmpint(gtk_widget_get_visible(panel.path), ==, v->path);
    // The engine's text is text.
    g_assert(!gtk_label_get_use_markup(GTK_LABEL(panel.sentence)));

    // One main action at most, and one sentence at most.
    int count = 0;
    filled(panel.window, &count);
    g_assert_cmpint(count, ==, v->action != NO_ACTION);
    g_assert(!strstr(v->sentence, ". "));
    // Symbols have words for screen readers, also those without one on screen.
    const char *spoken = atk_object_get_name(gtk_widget_get_accessible(panel.path));
    int places = 0, broken = 0;
    g_assert(spoken);
    for (const char *p = spoken; (p = strstr(p, ": ")); p++) places++;
    for (int i = 0; i < HOPS; i++) broken += v->hops[i] == BROKEN;
    g_assert(places == HOPS && strstr(spoken, TR("This laptop: ", "이 노트북: ")) && strstr(spoken, TR("Phone: ", "휴대폰: ")) && strstr(spoken, TR("Internet: ", "인터넷: ")));
    g_assert(broken == (v->word != NULL) && broken <= v->path);
    if (broken) g_assert(strstr(spoken, v->word));
    g_assert_cmpstr(gtk_label_get_text(GTK_LABEL(panel.word)), ==, broken && v->mark != BROKEN ? v->word : "");
    g_assert_cmpint(gtk_widget_get_visible(panel.badge), ==, !v->path && (v->mark == ATTENTION || v->mark == BROKEN));
    if (*v->reading) g_assert(g_str_has_prefix(atk_object_get_name(gtk_widget_get_accessible(panel.reading)), TR("Response time of the phone ", "휴대폰 응답 시간 ")));

    // Every state has the same width, fits a small screen with large text and
    // shows all of its words. No text joins facts or stands for a missing one.
    int w, h;
    gtk_window_get_size(GTK_WINDOW(panel.window), &w, &h);
    if (!*width) *width = w;
    if (w != *width || w > SMALL_WIDTH || h > SMALL_HEIGHT)
        g_error("%s at %d%%: %dx%d, expected width %d", scene->name, percent, w, h, *width);
    g_autoptr(GPtrArray) all = g_ptr_array_new();
    labels(panel.window, all);
    for (guint i = 0; i < all->len; i++) {
        GtkLabel *label = all->pdata[i];
        const char *text = gtk_label_get_text(label);
        int need = 0, tall = 0;
        gtk_widget_get_preferred_width(GTK_WIDGET(label), &need, NULL);
        pango_layout_get_pixel_size(gtk_label_get_layout(label), NULL, &tall);
        static const char *const never[] = {" · ", " | ", " / ", "   ", "…", "휴대전화", "컴퓨터", "computer", "Approve", "Windows", "macOS", "-forget", "-autostart"};
        for (guint k = 0; k < G_N_ELEMENTS(never); k++)
            if (!*text || !strcmp(text, "–") || strstr(text, never[k])) g_error("%s: unexpected words \"%s\"", scene->name, text);
        if (pango_layout_is_ellipsized(gtk_label_get_layout(label)) || need > gtk_widget_get_allocated_width(GTK_WIDGET(label)) ||
            tall > gtk_widget_get_allocated_height(GTK_WIDGET(label)))
            g_error("%s at %d%%: \"%s\" is cut, needs %dx%d, has %dx%d", scene->name, percent, text, need, tall,
                    gtk_widget_get_allocated_width(GTK_WIDGET(label)), gtk_widget_get_allocated_height(GTK_WIDGET(label)));
    }
    named(panel.window, NULL);
    // The buttons stand in one line.
    int top = 0, other = 0;
    gtk_widget_translate_coordinates(panel.action, panel.window, 0, 0, NULL, &top);
    gtk_widget_translate_coordinates(panel.other, panel.window, 0, 0, NULL, &other);
    if (v->other_phone) g_assert(top == other && gtk_widget_get_allocated_height(panel.action) == gtk_widget_get_allocated_height(panel.other));
    // Nothing moves while a connection gets faster or slower, or comes back.
    gtk_expander_set_expanded(GTK_EXPANDER(panel.details), FALSE);
    settle();
    gtk_window_get_size(GTK_WINDOW(panel.window), &w, &h);
    if (s.phase == TUNNEL || (s.phase == LOST && v->path && !*v->sentence)) {
        if (!*steady) *steady = h;
        if (h != *steady) g_error("%s at %d%% is %d high, expected %d", scene->name, percent, h, *steady);
    }
    status_clear(&s);
}

static void show(const char *steps) {
    Status s = {0};
    View v;
    stage(&s, steps, &v);
    panel_show(&s, &v);
    settle();
    status_clear(&s);
}

// A key press goes where the person put the focus, whatever the state does.
static void test_focus(void) {
    GtkWindow *window = GTK_WINDOW(panel.window);
    show("");
    g_assert(gtk_window_get_focus(window) == panel.action);
    show("searching ");  // The button is gone, and Cancel does not take its place.
    g_assert(gtk_window_get_focus(window) != panel.stop && gtk_window_get_default_widget(window) != panel.stop);
    gtk_widget_grab_focus(panel.stop);
    show("searching \n+15");
    g_assert(gtk_window_get_focus(window) == panel.stop);
    // A typed code stays for a correction until its phone answers.
    GtkEntry *entry = GTK_ENTRY(panel.entry);
    show("pairing ");
    g_assert(gtk_window_get_focus(window) == panel.entry);
    gtk_entry_set_text(entry, "0123");
    show("pairing \nbadcode");
    show("pairing \ncode\nsearching \n+15");
    g_assert_cmpstr(gtk_entry_get_text(entry), ==, "0123");
    static const char *const over[] = {"pairing \ncode\nsearching \napproval x", "pairing \ncode\nstop", "pairing \ncode\ncrash", "pairing \ncode\nfatal x"};
    for (gsize i = 0; i < G_N_ELEMENTS(over); i++) {
        gtk_entry_set_text(entry, "0123");
        show(over[i]);
        g_assert_cmpstr(gtk_entry_get_text(entry), ==, "");
    }
    // The values to compare go with their state.
    show(ASKED);
    g_assert(*gtk_label_get_text(GTK_LABEL(panel.code)) && *gtk_label_get_text(GTK_LABEL(panel.ip)));
    show(ASKED "stop");
    g_assert(!*gtk_label_get_text(GTK_LABEL(panel.code)) && !*gtk_label_get_text(GTK_LABEL(panel.ip)));
}

int self_test(void) {
    gboolean chosen = korean;
    test_text();
    test_stats();
    gtk_init(NULL, NULL);
    for (int k = 0; k < 2; k++) {
        int width = 0, steady = 0;
        korean = k ? !chosen : chosen;
        test_reasons();
        test_password();
        test_readings();
        test_recovery();
        open_panel(k);
        test_focus();
        for (gsize i = 0; i < G_N_ELEMENTS(scenes); i++) test_scene(&scenes[i], &width, &steady);
        test_longest();
    }
    korean = chosen;
    close_panel();
    if (large()) return 0;
    g_assert(repeat_large("--self-test", NULL));
    g_print("zRelay GTK self-test passed, %d states, starts in %s\n", (int)G_N_ELEMENTS(scenes), korean ? "Korean" : "English");
    return 0;
}

// ---- captures

#ifdef ZRELAY_RENDER
static void capture(const char *directory, const char *name, const char *variant) {
    int scale = large() ? 1 : 2, w, h;  // Large text needs no more pixels.
    settle();
    gtk_window_get_size(GTK_WINDOW(panel.window), &w, &h);
    int outer_w = gtk_widget_get_allocated_width(panel.window), outer_h = gtk_widget_get_allocated_height(panel.window);
    cairo_surface_t *surface = cairo_image_surface_create(CAIRO_FORMAT_ARGB32, outer_w * scale, outer_h * scale);
    cairo_surface_set_device_scale(surface, scale, scale);
    cairo_t *cr = cairo_create(surface);
    gtk_widget_draw(panel.window, cr);
    cairo_destroy(cr);
    g_autofree char *path = g_strdup_printf("%s/%s-%s-%s.png", directory, name, korean ? "ko" : "en", variant);
    if (cairo_surface_write_to_png(surface, path) != CAIRO_STATUS_SUCCESS) g_error("Cannot write %s", path);
    cairo_surface_destroy(surface);
    g_print("%s %dx%d\n", path, w, h);
}

int render_states(const char *directory) {
    if (g_mkdir_with_parents(directory, 0755)) return 1;
    gtk_init(NULL, NULL);
    for (int n = 0; n < 4; n++) {
        korean = n & 1;
        gboolean dark = n > 1;
        g_autofree char *variant = g_strdup_printf("%s-%d", dark ? "dark" : "light", large() ? 200 : 100);
        open_panel(dark);
        for (gsize i = 0; i < G_N_ELEMENTS(scenes); i++) {
            Status s = {0};
            View v;
            stage(&s, scenes[i].steps, &v);
            panel_show(&s, &v);
            capture(directory, scenes[i].name, variant);
            if (v.details) {
                g_autofree char *details = g_strconcat(scenes[i].name, "-details", NULL);
                gtk_expander_set_expanded(GTK_EXPANDER(panel.details), TRUE);
                capture(directory, details, variant);
                gtk_expander_set_expanded(GTK_EXPANDER(panel.details), FALSE);
            }
            status_clear(&s);
        }
    }
    close_panel();
    return large() || repeat_large("--render", directory) ? 0 : 1;
}
#endif
