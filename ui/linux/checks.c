#include "checks.h"
#include <gtk/gtk.h>
#include <string.h>
#include "panel.h"

// A report as the engine writes it.
static char *report(guint us, guint active, guint up, guint down, guint udp) {
    return g_strdup_printf(
        "{\"v\":1,\"phoneUs\":%u,\"via\":\"mux\",\"active\":%u,\"pending\":%u,\"dns\":%u,\"limit\":32768,\"busy\":7,"
        "\"lanes\":2,\"iface\":\"zrelay0\",\"link\":\"wlan0\",\"primary\":false,\"up\":%u,\"down\":%u,\"tcp\":%u,\"udp\":%u,"
        "\"udpShared\":true}", us, active, active ? 2 : 0, active ? 1 : 0, up, down, active - udp, udp);
}

// One line per step. "+9" lets nine seconds pass. "* 13000 6 3300000 36000000 2"
// is a report of the running tunnel: phone time, connections, bytes up and
// down, UDP among the connections. "!2" is the engine's sentence for that
// problem. "." ends the engine, "#12" ends it for a problem the window noticed
// itself. "?" is Disconnect, "??" is Quit and "~" an incomplete pairing code. Everything else is an event.
#define UP "connecting 192.168.49.1\ntunnel 192.168.49.1\n"
#define ASKED "searching \napproval 12CD-3456-78EF · 192.168.49.212\n"
#define FLOW(us) "* " us " 6 3300000 36000000 2\n+3\n* " us " 6 3630000 39600000 2\n"

// A small laptop screen.
#define SMALL_WIDTH 1366
#define SMALL_HEIGHT 768

typedef struct { const char *name, *steps; Mark mark; const char *en, *ko; Action action; } Scene;
static const Scene scenes[] = {
    {"idle", ".", UNKNOWN, "Not connected", "연결 안 됨", CONNECT},
    {"searching", "searching \n+3", WAITING, "Looking for your phone…", "휴대폰 찾는 중…", NO_ACTION},
    {"not-found", "searching \n+15", ATTENTION, "Phone not found", "휴대폰을 찾지 못함", RETRY_NOW},
    {"pairing", "pairing ", WAITING, "Pair your phone", "휴대폰 등록", SUBMIT},
    {"pairing-incomplete", "pairing \n~", ATTENTION, "Pair your phone", "휴대폰 등록", SUBMIT},
    {"pairing-wrong-code", "pairing \nsearching \ninvalid ", ATTENTION, "Pair your phone", "휴대폰 등록", SUBMIT},
    {"approval", ASKED, WAITING, "Approve on your phone", "휴대폰 승인 대기 중", NO_ACTION},
    {"password", ASKED "+5\nconnecting 192.168.49.1", WAITING, "Connecting…", "연결 중…", NO_ACTION},
    {"connecting", "searching \nconnecting 192.168.49.1", WAITING, "Connecting…", "연결 중…", NO_ACTION},
    {"connected", ASKED UP "+3875\n" FLOW("13000"), GOOD, "Connected · All apps", "연결됨 · 모든 앱", NO_ACTION},
    {"connected-first-second", ASKED UP "+1\n* 13000 0 0 0 0", GOOD, "Connected · All apps", "연결됨 · 모든 앱", NO_ACTION},
    {"slow", ASKED UP "+60\n" FLOW("640000"), ATTENTION, "Connected · Slow", "연결됨 · 느림", NO_ACTION},
    {"crowded", ASKED UP "+60\n* 13000 32000 3300000 36000000 31996\n+3\n* 13000 32000 3630000 39600000 31996", ATTENTION,
     "Connected · All apps", "연결됨 · 모든 앱", NO_ACTION},
    {"checking", ASKED UP "+60\n" FLOW("13000") "+9", WAITING, "Checking the connection…", "연결 확인 중…", NO_ACTION},
    {"no-status", ASKED UP "+60\n" FLOW("13000") "+30", ATTENTION, "No status from the connection", "연결 상태가 오지 않음", RETRY_NOW},
    {"phone-silent", ASKED UP "+60\n" FLOW("13000") "+3\n* 0 6 3630000 39600000 2\n+3\n* 0 6 3630000 39600000 2", BROKEN,
     "Phone is not replying", "휴대폰 응답 없음", RETRY_NOW},
    {"reconnecting", ASKED UP "+60\n" FLOW("13000") "disconnected \n+4", WAITING, "Reconnecting…", "다시 연결 중…", NO_ACTION},
    {"reconnecting-long", ASKED UP "+60\n" FLOW("13000") "disconnected \n+40", WAITING, "Reconnecting…", "다시 연결 중…", RETRY_NOW},
    {"trying-again", "searching \ndisconnected ", WAITING, "Trying again…", "다시 시도 중…", NO_ACTION},
    {"connection-lost", ASKED UP "+60\n" FLOW("13000") "error !4", BROKEN, "Connection lost", "연결 끊김", RETRY_NOW},
    {"password-refused", ASKED "connecting 192.168.49.1\n+9\nerror !4", BROKEN, "Laptop network not set up", "노트북 네트워크 설정 안 됨", RETRY_NOW},
    {"denied", ASKED "error !1", BROKEN, "The phone blocked this laptop", "휴대폰이 이 노트북을 차단함", RETRY_NOW},
    {"phone-outdated", "searching \nerror !2", BROKEN, "The phone app needs an update", "휴대폰 앱 업데이트 필요", RETRY_NOW},
    {"not-verified", ASKED "error !3", BROKEN, "Approval not confirmed", "승인을 확인하지 못함", RETRY_NOW},
    {"no-browser", "searching \nconnecting 192.168.49.1\nerror !7", BROKEN, "No supported browser", "지원하는 브라우저 없음", RETRY_NOW},
    {"other-error", "searching \nerror <b>Setup page</b> returned HTTP 503 & closed", BROKEN, "Connection issue", "연결 문제", RETRY_NOW},
    {"already-running", "fatal !8\n.", BROKEN, "Connect is already running", "Connect가 이미 실행 중", RETRY_NOW},
    {"saved-phone-damaged", "fatal !9\n.", BROKEN, "The saved phone cannot be read", "저장된 휴대폰을 읽지 못함", PAIR_AGAIN},
    {"cleanup-unknown", ASKED UP "fatal !10\n.", BROKEN, "Network settings not confirmed", "네트워크 복구 확인 안 됨", RETRY_NOW},
    {"files-missing", "#11", BROKEN, "zRelay files are missing", "zRelay 파일 없음", RETRY_NOW},
    {"stopped-by-itself", ASKED UP "#12", BROKEN, "Connect stopped", "Connect가 멈춤", RETRY_NOW},
    {"browser", "searching \nconnecting 192.168.49.1\nbrowser 192.168.49.1\n+75", GOOD, "Browser proxy ready", "브라우저 프록시 준비됨", NO_ACTION},
    {"disconnecting", ASKED UP "?", WAITING, "Disconnecting…", "연결 해제 중…", NO_ACTION},
    {"quitting", ASKED UP "??", WAITING, "Quitting…", "종료 중…", NO_ACTION},
};

static gint64 test_clock;

static gboolean play(Status *s, const char *steps) {
    gboolean all = TRUE;
    g_auto(GStrv) lines = g_strsplit(steps, "\n", -1);
    for (char **step = lines; *step; step++) {
        char *space = strchr(*step, ' ');
        if (!**step) continue;
        if (**step == '+') {
            test_clock += g_ascii_strtoll(*step + 1, NULL, 10) * SECOND;
        } else if (**step == '.') {
            s->running = FALSE;
        } else if (**step == '#') {
            s->running = FALSE;
            status_fail(s, FAILURE, (Problem)g_ascii_strtoll(*step + 1, NULL, 10), NULL, test_clock);
        } else if (**step == '~') {
            status_enter(s, PAIR, test_clock);
            s->malformed = TRUE;
        } else if (**step == '?') {
            s->closing = (*step)[1] == '?';
            status_enter(s, STOPPING, test_clock);
        } else if (**step == '*') {
            guint n[5] = {0};
            char *p = *step + 1;
            for (int i = 0; i < 5; i++) n[i] = (guint)g_ascii_strtoull(p, &p, 10);
            g_autofree char *json = report(n[0], n[1], n[2], n[3], n[4]);
            g_autofree char *line = g_strconcat("@zrelay\tlinkstats\t", json, NULL);
            all &= status_event(s, line, test_clock);
        } else if (space) {
            *space++ = 0;
            const char *known = *space == '!' ? engine_message((Problem)g_ascii_strtoll(space + 1, NULL, 10)) : space;
            g_autofree char *line = g_strconcat("@zrelay\t", *step, "\t", known, NULL);
            all &= status_event(s, line, test_clock);
        }
    }
    return all;
}

static void stage(Status *s, const Scene *scene) {
    View view;
    status_clear(s);
    s->running = TRUE;
    test_clock = 1000 * SECOND;
    g_assert(play(s, scene->steps));
    status_view(s, test_clock, &view);
    panel_show(s, &view);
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
    panel = (Panel){.limit = SMALL_HEIGHT};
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
    g_autofree char *phone = clean_text("휴대전화를 휴대전화가 휴대전화는 휴대전화와 휴대전화로 휴대전화의");
    g_assert_cmpstr(phone, ==, "휴대폰을 휴대폰이 휴대폰은 휴대폰과 휴대폰으로 휴대폰의");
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
    g_assert(row.mux && row.phone_us == 13000 && row.active == 6 && row.pending == 2 && row.dns == 1 && row.limit == 32768);
    g_assert(row.busy == 7 && row.lanes == 2 && row.up == 3300000 && row.down == 36000000 && row.tcp == 4 && row.udp == 2);
    g_assert_cmpstr(row.iface, ==, "zrelay0");
    g_assert_cmpstr(row.link, ==, "wlan0");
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

static void view(Status *s, const char *steps, View *v) {
    status_clear(s);
    s->running = TRUE;
    test_clock = 1000 * SECOND;
    play(s, steps);
    status_view(s, test_clock, v);
}

// The sentences as the engine writes them today. Each must reach its own words.
static void test_sentences(void) {
    static const struct { const char *text; Problem problem; } sentences[] = {
        {"The phone blocked this computer. Unblock the matching IP and try again.", BLOCKED},
        {"휴대전화에서 이 컴퓨터를 차단했습니다. 일치하는 IP를 차단 해제하고 다시 시도하세요.", BLOCKED},
        {"Update zRelay on your phone to use signed Connect approval.", OUTDATED},
        {"Connect 서명 승인을 사용하려면 휴대전화의 zRelay를 업데이트하세요.", OUTDATED},
        {"Could not verify Connect. If this IP has an earlier approval, block it and unblock it on the phone before retrying.", UNVERIFIED},
        {"Connect 승인을 확인하지 못했습니다. 이 IP에 이전 승인이 남아 있으면 휴대전화에서 차단한 뒤 차단 해제하고 다시 시도하세요.", UNVERIFIED},
        {"Network helper stopped. Check permissions and retry.", LINK},
        {"네트워크 연결이 중단됐습니다. 권한을 확인한 뒤 다시 시도하세요.", LINK},
        {"No supported browser found in its default location. See manual setup on your phone.", NO_BROWSER},
        {"지원하는 브라우저를 기본 설치 위치에서 찾지 못했습니다. 휴대전화의 수동 설정 안내를 확인하세요", NO_BROWSER},
        {"Connect is already running. Quit it first or check -autostart status.", RUNNING},
        {"Connect가 이미 실행 중입니다. 먼저 종료하거나 -autostart status로 확인하세요.", RUNNING},
        {"The paired phone record is damaged. Use -forget to clear it and pair again.", RECORD},
        {"저장한 휴대전화 정보가 손상됐습니다. -forget 으로 지우고 다시 연결하세요.", RECORD},
        {"Could not verify network cleanup.", CLEANUP},
        {"네트워크 설정 복구를 확인하지 못했습니다.", CLEANUP},
        {"Setup page returned HTTP 503", OTHER},
    };
    for (gsize i = 0; i < G_N_ELEMENTS(sentences); i++) {
        Status s = {.running = TRUE};
        g_autofree char *line = g_strconcat("@zrelay\terror\t", sentences[i].text, NULL);
        g_assert(play(&s, UP) && status_event(&s, line, test_clock));
        g_assert_cmpint(s.problem, ==, sentences[i].problem);
        g_assert(!strstr(s.message, "휴대전화"));
        status_clear(&s);
    }
}

// The largest numbers that the parser accepts still fit.
static void test_largest(void) {
#define LARGEST(bytes) "@zrelay\tlinkstats\t{\"v\":1,\"phoneUs\":1500000,\"via\":\"mux\",\"active\":32768,\"pending\":32768," \
        "\"dns\":32768,\"limit\":32768,\"busy\":18446744073709551615,\"lanes\":4,\"iface\":\"utunABCDEF12345\",\"link\":\"enp0ABCDEF12345\"," \
        "\"primary\":true,\"up\":" bytes ",\"down\":" bytes ",\"tcp\":0,\"udp\":32768,\"udpShared\":true}"
    Status s = {.running = TRUE};
    View v;
    int before, after;
    gtk_window_get_size(GTK_WINDOW(panel.window), &before, NULL);
    test_clock = 1000 * SECOND;
    g_assert(play(&s, UP) && status_event(&s, LARGEST("0"), test_clock));
    test_clock += SECOND;
    g_assert(status_event(&s, LARGEST("18446744073709551615"), test_clock));
    test_clock += 2000000 * SECOND;
    s.heard = test_clock;
    status_view(&s, test_clock, &v);
    panel_show(&s, &v);
    settle();
    gtk_window_get_size(GTK_WINDOW(panel.window), &after, NULL);
    g_assert_cmpstr(v.hops[LAPTOP].value, ==, "↓ 18.4 EB/s   ↑ 18.4 EB/s");
    g_assert_cmpstr(v.elapsed, ==, "555:33:21");
    g_assert_cmpint(before, ==, after);
    status_clear(&s);
}

static void test_session(void) {
    Status s = {0};
    View v;
    // Rates need two reports. Before that, a dash and not a zero.
    view(&s, UP "+3\n* 13000 6 3300000 36000000 2", &v);
    g_assert_cmpstr(v.hops[LAPTOP].value, ==, "");
    g_assert_cmpstr(v.hops[PHONE].value, ==, "13 ms");
    play(&s, "+3\n* 1240000 6 3630000 39600000 2");
    status_view(&s, test_clock, &v);
    g_assert_cmpstr(v.hops[LAPTOP].value, ==, "↓ 1.2 MB/s   ↑ 110 KB/s");
    g_assert_cmpstr(v.hops[PHONE].value, ==, "1.2 s");
    g_assert_cmpstr(v.hops[PHONE].word, ==, TR("Very slow", "매우 느림"));
    g_assert_cmpstr(v.hops[INTERNET].value, ==, TR("6 connections", "연결 6개"));
    g_assert(v.hops[INTERNET].mark == GOOD);
    g_assert_cmpstr(v.elapsed, ==, "0:06");
    // Counters that start over, and a gap, give no rate.
    play(&s, "+3\n* 13000 6 10 20 2");
    status_view(&s, test_clock, &v);
    g_assert_cmpstr(v.hops[LAPTOP].value, ==, "");
    play(&s, "+10\n* 13000 6 3630000 39600000 2");
    status_view(&s, test_clock, &v);
    g_assert_cmpstr(v.hops[LAPTOP].value, ==, "");
    // Without an accepted connection nothing is claimed about the Internet.
    play(&s, "+3\n* 13000 4 3630000 39600000 0");
    status_view(&s, test_clock, &v);
    g_assert(v.hops[INTERNET].mark == GOOD);
    play(&s, "+3\n* 13000 3 3630000 39600000 3");
    status_view(&s, test_clock, &v);
    g_assert(v.hops[INTERNET].mark == UNKNOWN);
    g_assert_cmpstr(v.hops[INTERNET].value, ==, TR("3 connections", "연결 3개"));
    view(&s, UP "* 13000 0 0 0 0", &v);
    g_assert(s.known && v.hops[INTERNET].mark == UNKNOWN);
    g_assert_cmpstr(v.hops[INTERNET].value, ==, TR("0 connections", "연결 0개"));
    // One missed check is a reading, two are a break.
    view(&s, UP "* 0 6 0 0 2", &v);
    g_assert(v.mark == GOOD && v.hops[PHONE].mark == ATTENTION && !*v.hops[PHONE].value);
    play(&s, "+3\n* 0 6 0 0 2");
    status_view(&s, test_clock, &v);
    g_assert(v.mark == BROKEN && v.hops[PHONE].mark == BROKEN);

    // A last report arrives after the end of its tunnel and changes nothing.
    view(&s, UP "* 13000 6 0 0 2\nerror !4\n* 13000 6 0 0 2", &v);
    g_assert(s.phase == RETRY && s.problem == LINK);
    view(&s, UP "disconnected \n* 13000 6 0 0 2", &v);
    g_assert(s.phase == LOST);
    // The connection returns, and the system asks for the password again.
    play(&s, "connecting 192.168.49.1");
    status_view(&s, test_clock, &v);
    g_assert(s.phase == CONNECTING && s.approved);
    play(&s, "tunnel 192.168.49.1\n+1");
    status_view(&s, test_clock, &v);
    g_assert_cmpstr(v.elapsed, ==, "0:01");
    g_assert(!s.known);

    // While the engine ends, only its last words count.
    view(&s, UP "?\ndisconnected \nsearching \nerror x", &v);
    g_assert(s.phase == STOPPING && !v.stop_label && !v.action_label);
    play(&s, "fatal !10");
    g_assert(s.phase == FAILURE && s.problem == CLEANUP);
    status_view(&s, test_clock, &v);
    g_assert(!v.action_label);
    s.running = FALSE;
    status_view(&s, test_clock, &v);
    g_assert(v.action == RETRY_NOW);

    // Large type shows checked values or nothing.
    static const char *const requests[] = {
        "", "12CD-3456-78EF", "12CD-3456-78EF · ", "12CD-3456-78EF · 192.168.49.1234", "12CD-3456-78EF · 192.168.49.1 x",
        "12cd-3456-78EF · 192.168.49.1", "12CD-3456-78EFF · 192.168.49.1", "12CD-3456-78EF · fe80::1",
        "12CD-3456 78EF · 192.168.49.1", "12CD-3456-78EF · <b>1</b>"
    };
    for (gsize i = 0; i < G_N_ELEMENTS(requests); i++) {
        g_autofree char *steps = g_strconcat("approval ", requests[i], NULL);
        view(&s, steps, &v);
        g_assert(s.phase == APPROVAL && !v.compare && !*s.code && !*s.laptop);
    }
    static const char *const ignored[] = {
        "tunnel ready", "@zrelay\ttunnel", "@zrelay\tunknown\t1", "@zrelay\ttunnel\xff\t1", "@zrelay\terror\t\xff", " @zrelay\ttunnel\t1",
        "@zrelay\tlinkstats\t{}"
    };
    status_clear(&s);
    for (gsize i = 0; i < G_N_ELEMENTS(ignored); i++) {
        g_assert(!status_event(&s, ignored[i], 1));
        g_assert(s.phase == IDLE);
    }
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

// The first and the last child that assistive technology meets.
static void test_order(void) {
    AtkObject *grid = atk_object_get_parent(gtk_widget_get_accessible(panel.path));
    AtkObject *first = atk_object_ref_accessible_child(grid, 0);
    AtkObject *last = atk_object_ref_accessible_child(grid, atk_object_get_n_accessible_children(grid) - 1);
    g_assert(first == gtk_widget_get_accessible(panel.path));
    g_assert(last == gtk_widget_get_accessible(panel.values[INTERNET]));
    g_object_unref(first);
    g_object_unref(last);
}

static void test_scene(const Scene *scene, int *width) {
    int percent = large() ? 200 : 100;
    Status s = {0};
    stage(&s, scene);
    gtk_expander_set_expanded(GTK_EXPANDER(panel.details), TRUE);
    settle();
    const View *v = &panel.view;
    g_assert_cmpstr(gtk_label_get_text(GTK_LABEL(panel.title)), ==, TR(scene->en, scene->ko));
    g_assert_cmpint(v->mark, ==, scene->mark);
    g_assert_cmpint(v->action, ==, scene->action);
    g_assert_cmpint(gtk_widget_get_visible(panel.action), ==, scene->action != NO_ACTION);
    g_assert_cmpint(gtk_widget_get_visible(panel.pair), ==, s.phase == PAIR);
    g_assert_cmpint(gtk_widget_get_visible(panel.compare), ==, s.phase == APPROVAL);
    // The engine's text is text.
    g_assert(!gtk_label_get_use_markup(GTK_LABEL(panel.sentence)));
    if (s.problem == OTHER && s.phase == RETRY)
        g_assert_cmpstr(gtk_label_get_text(GTK_LABEL(panel.sentence)), ==, "<b>Setup page</b> returned HTTP 503 & closed");

    // Every state has the same width, fits a small screen with large text,
    // keeps its buttons in view and shows all of its words.
    int w, h, top = 0;
    gtk_window_get_size(GTK_WINDOW(panel.window), &w, &h);
    if (!*width) *width = w;
    if (w != *width || w > SMALL_WIDTH || h > SMALL_HEIGHT)
        g_error("%s at %d%%: %dx%d, expected width %d", scene->name, percent, w, h, *width);
    gtk_widget_translate_coordinates(panel.actions, panel.window, 0, 0, NULL, &top);
    g_assert_cmpint(top + gtk_widget_get_allocated_height(panel.actions), <=, SMALL_HEIGHT);
    g_autoptr(GPtrArray) all = g_ptr_array_new();
    labels(panel.window, all);
    for (guint i = 0; i < all->len; i++) {
        GtkLabel *label = all->pdata[i];
        const char *text = gtk_label_get_text(label);
        int need = 0, tall = 0;
        gtk_widget_get_preferred_width(GTK_WIDGET(label), &need, NULL);
        pango_layout_get_pixel_size(gtk_label_get_layout(label), NULL, &tall);
        if (!*text || strstr(text, "휴대전화") || strstr(text, "컴퓨터") || strstr(text, "computer"))
            if (label != GTK_LABEL(panel.fact_values[ROW_MESSAGE])) g_error("%s: unexpected words \"%s\"", scene->name, text);
        if (pango_layout_is_ellipsized(gtk_label_get_layout(label)) || need > gtk_widget_get_allocated_width(GTK_WIDGET(label)) ||
            tall > gtk_widget_get_allocated_height(GTK_WIDGET(label)))
            g_error("%s at %d%%: \"%s\" is cut, needs %dx%d, has %dx%d", scene->name, percent, text, need, tall,
                    gtk_widget_get_allocated_width(GTK_WIDGET(label)), gtk_widget_get_allocated_height(GTK_WIDGET(label)));
    }
    named(panel.window, NULL);
    // What the person has to compare or type is in view without scrolling.
    GtkWidget *hero = v->compare ? panel.compare : v->entry ? panel.pair : panel.sentence;
    int y = 0;
    gtk_widget_translate_coordinates(hero, panel.scroll, 0, 0, NULL, &y);
    g_assert_cmpint(y + gtk_widget_get_allocated_height(hero), <=, gtk_widget_get_allocated_height(panel.scroll));
    status_clear(&s);
}

int self_test(void) {
    gboolean chosen = korean;
    test_text();
    test_stats();
    test_sentences();
    gtk_init(NULL, NULL);
    for (int k = 0; k < 2; k++) {
        int width = 0;
        korean = k ? !chosen : chosen;
        test_session();
        open_panel(k);
        test_order();
        for (gsize i = 0; i < G_N_ELEMENTS(scenes); i++) test_scene(&scenes[i], &width);
        test_largest();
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
    int scale = 2, w, h;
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
    static const struct { const char *name; gboolean dark, open, large; } variants[] = {
        {"light", FALSE, FALSE, FALSE}, {"dark", TRUE, FALSE, FALSE}, {"details", FALSE, TRUE, FALSE}, {"200", TRUE, FALSE, TRUE}
    };
    if (g_mkdir_with_parents(directory, 0755)) return 1;
    gtk_init(NULL, NULL);
    for (int k = 0; k < 2; k++) {
        korean = k;
        for (gsize a = 0; a < G_N_ELEMENTS(variants); a++) {
            if (variants[a].large != large()) continue;
            open_panel(variants[a].dark);
            for (gsize i = 0; i < G_N_ELEMENTS(scenes); i++) {
                Status s = {0};
                stage(&s, &scenes[i]);
                gtk_expander_set_expanded(GTK_EXPANDER(panel.details), variants[a].open);
                if (!variants[a].open || gtk_widget_get_visible(panel.details)) capture(directory, scenes[i].name, variants[a].name);
                status_clear(&s);
            }
        }
    }
    close_panel();
    return large() || repeat_large("--render", directory) ? 0 : 1;
}
#endif
