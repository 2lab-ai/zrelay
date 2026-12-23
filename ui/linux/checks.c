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
#define SPEEDS " | + All apps ↓ 1.2 MB/s   ↑ 110 KB/s | "

// A small laptop screen.
#define SMALL_WIDTH 1366
#define SMALL_HEIGHT 768

// Mark and title, this laptop, phone, Internet, buttons.
typedef struct { const char *name, *steps, *row, *ko; } Scene;
static const Scene scenes[] = {
    {"idle", "", "- Not connected | - Ready | - Not connected | - Not checked | Connect", "연결 안 됨"},
    {"searching", "searching \n+3", ". Looking for your phone… | - Ready | . Looking | - Not checked | Cancel", "휴대폰 찾는 중…"},
    {"not-found", "searching \n+15", "! Phone not found | - Ready | ! Not found | - Not checked | Retry now, Cancel, Pair another phone", "휴대폰을 찾지 못함"},
    {"pairing", "pairing ", ". Pair your phone | - Ready | . Waiting for the code | - Not checked | Pair, Cancel", "휴대폰 등록"},
    {"code-malformed", "pairing \nbadcode", "! Check the code | - Ready | . Waiting for the code | - Not checked | Pair, Cancel", "코드 확인 필요"},
    {"code-other-phone", "pairing \ncode\nsearching \ninvalid ", "! Check the code | - Ready | ! Code does not match | - Not checked | Pair, Cancel", "코드 확인 필요"},
    {"code-not-found", "pairing \ncode\nsearching \n+15", "! Phone not found | - Ready | ! Not found | - Not checked | Enter the code again, Cancel", "휴대폰을 찾지 못함"},
    {"approval", ASKED "+4", ". Allow on your phone | + On the phone’s Wi-Fi | . Waiting for approval | - Not checked | Cancel", "휴대폰 승인 대기 중"},
    {"approval-again", UP "disconnected !lost-approval\n+1\n" ASKED "+4", ". Allow on your phone | + On the phone’s Wi-Fi | . Waiting for approval | - Not checked | Cancel", "휴대폰 승인 대기 중"},
    {"approval-unreadable", "searching \napproval code", "! Allow on your phone | + On the phone’s Wi-Fi | . Waiting for approval | - Not checked | Retry, Cancel", "휴대폰 승인 대기 중"},
    {"password", ASKED "+4\n" CONNECTS "+1", ". Connecting… | . Waiting for the password | + Allowed | - Not checked | Cancel", "연결 중…"},
    {"password-waiting", ASKED "+4\n" CONNECTS "+14", ". Connecting… | . Waiting for the password | + Allowed | - Not checked | Cancel", "연결 중…"},
    {"connecting", "searching \n" CONNECTS, ". Connecting… | . Setting up | + Found | - Not checked | Cancel", "연결 중…"},
    {"connected-first", ASKED CONNECTS TUNNELS "+1", "+ Connected · All apps | + All apps | . Waiting for a reply | - Not checked | Disconnect", "연결됨 · 모든 앱"},
    {"connected", UP, "+ Connected · All apps" SPEEDS "+ Connected 13 ms | + In use 6 connections | Disconnect", "연결됨 · 모든 앱"},
    {"connected-long", ASKED CONNECTS TUNNELS "+45296\n* 9000 128 0 0 40\n+3\n* 188000 128 298000000 2984000000 40",
     "+ Connected · All apps | + All apps ↓ 994.7 MB/s   ↑ 99.3 MB/s | + Connected 188 ms | + In use 128 connections | Disconnect", "연결됨 · 모든 앱"},
    {"connected-quiet", ASKED CONNECTS TUNNELS "* 15000 0 0 0 0\n+3\n* 14000 1 300 200 1",
     "+ Connected · All apps | + All apps ↓ 67 B/s   ↑ 100 B/s | + Connected 14 ms | - Not checked 1 connection | Disconnect", "연결됨 · 모든 앱"},
    {"slow", ASKED CONNECTS TUNNELS FLOW("640000"), "! Connected · Slow" SPEEDS "! Slow 640 ms | + In use 6 connections | Disconnect", "연결됨 · 느림"},
    {"very-slow", ASKED CONNECTS TUNNELS FLOW("1240000"), "! Connected · Slow" SPEEDS "! Very slow 1.2 s | + In use 6 connections | Disconnect", "연결됨 · 느림"},
    {"crowded", ASKED CONNECTS TUNNELS "* 13000 32000 3300000 36000000 31000\n+3\n* 13000 32000 3630000 39600000 31000",
     "! Connected · Crowded" SPEEDS "+ Connected 13 ms | ! Near the limit 32000 / 32768 | Disconnect", "연결됨 · 혼잡"},
    {"one-miss", UP MISSED, "+ Connected · All apps | + All apps ↓ 0 B/s   ↑ 0 B/s | ! Timed out | + In use 6 connections | Disconnect", "연결됨 · 모든 앱"},
    {"silent", UP MISSED MISSED, "x Phone is not replying | + All apps | x Not replying · last reply 7 s ago | - Not checked | Disconnect", "휴대폰 응답 없음"},
    {"no-status", UP "+12", ". Checking the connection… | + All apps | . Checking · last reply 13 s ago | - Not checked | Disconnect", "연결 확인 중…"},

    {"lost-phone", LOST_PHONE "+6", ". Reconnecting… | - Ready | . Reconnecting | - Not checked | Cancel", "다시 연결 중…"},
    {"lost-phone-long", LOST_PHONE "+75", ". Reconnecting… | - Ready | . Reconnecting | - Not checked | Retry now, Cancel", "다시 연결 중…"},
    {"lost-session", UP "disconnected !lost-session\n+1", ". Reconnecting… | - Ready | . Reconnecting | - Not checked | Cancel", "다시 연결 중…"},
    {"lost-unconfirmed", UP "disconnected !lost-unconfirmed\n+6", ". Reconnecting… | - Ready | . Reconnecting | - Not checked | Cancel", "다시 연결 중…"},
    {"lost-unconfirmed-long", UP "disconnected !lost-unconfirmed\n+75", ". Reconnecting… | - Ready | . Reconnecting | - Not checked | Retry now, Cancel", "다시 연결 중…"},
    {"lost-approval", UP "disconnected !lost-approval\n+1", ". Reconnecting… | - Ready | . Reconnecting | - Not checked | Cancel", "다시 연결 중…"},
    {"lost-setup", UP "disconnected !setup-failed\n+6", ". Reconnecting… | ! Not set up | . Reconnecting | - Not checked | Cancel", "다시 연결 중…"},
    {"lost-helper", UP "disconnected !helper-stopped\n+6", ". Reconnecting… | ! Stopped | . Reconnecting | - Not checked | Cancel", "다시 연결 중…"},
    {"lost-helper-silent", UP "disconnected !helper-silent\n+6", ". Reconnecting… | ! No reply | . Reconnecting | - Not checked | Cancel", "다시 연결 중…"},
    {"lost-other", UP "disconnected Something else is wrong.\n+6", ". Reconnecting… | - Ready | . Reconnecting | - Not checked | Cancel", "다시 연결 중…"},
    {"lost-retry", LOST_PHONE "+75\nretry\nsearching \n+2", ". Reconnecting… | - Ready | . Reconnecting | - Not checked | Cancel", "다시 연결 중…"},
    {"lost-retry-long", LOST_PHONE "+75\nretry\nsearching \n+25", ". Reconnecting… | - Ready | . Reconnecting | - Not checked | Retry now, Cancel", "다시 연결 중…"},
    {"lost-allowed-again", UP "disconnected !lost-session\n+1\n" ASKED "+4\n" CONNECTS "+1", ". Reconnecting… | . Setting up | + Found | - Not checked | Cancel", "다시 연결 중…"},
    {"first-lost", "searching \ndisconnected !lost-phone\n+4", ". Trying again… | - Ready | . Trying again | - Not checked | Cancel", "다시 시도 중…"},
    {"first-lost-long", "searching \ndisconnected !lost-phone\n+25", ". Trying again… | - Ready | . Trying again | - Not checked | Retry now, Cancel", "다시 시도 중…"},

    {"data-limit", ASKED "error !data-limit", "x Phone data limit reached | - Ready | x Limit reached | - Not checked | Cancel", "휴대폰 데이터 한도 도달"},
    {"data-limit-long", ASKED "error !data-limit\n+25", "x Phone data limit reached | - Ready | x Limit reached | - Not checked | Retry now, Cancel", "휴대폰 데이터 한도 도달"},
    {"cannot-allow", ASKED "error !cannot-allow", "x Phone cannot allow laptops now | - Ready | x No approval | - Not checked | Cancel", "휴대폰에서 승인할 수 없음"},
    {"not-confirmed", ASKED "error !not-confirmed", "x Approval not confirmed | - Ready | x Not confirmed | - Not checked | Cancel", "승인을 확인하지 못함"},
    {"phone-update", "searching \nerror !phone-update", "x Phone app needs an update | - Ready | x Update needed | - Not checked | Cancel", "휴대폰 앱 업데이트 필요"},
    {"routes", ASKED CONNECTS "error !routes", "x Network routes not set | x Not set up | - Not connected | - Not checked | Retry now, Cancel", "네트워크 경로를 설정하지 못함"},
    {"dns", ASKED CONNECTS "error !dns", "x DNS not set | x No DNS | - Not connected | - Not checked | Retry now, Cancel", "DNS를 설정하지 못함"},
    {"adapter", ASKED CONNECTS "error !adapter", "x Network adapter did not start | x No adapter | - Not connected | - Not checked | Retry now, Cancel", "네트워크 어댑터가 시작되지 않음"},
    {"routes-retry", ASKED CONNECTS "error !routes\n+25\nretry\nsearching \n" CONNECTS, ". Connecting… | . Setting up | + Found | - Not checked | Cancel", "연결 중…"},

    {"blocked", ASKED "error !blocked", "x Blocked on the phone | - Ready | x Blocked | - Not checked | Retry, Cancel", "휴대폰에서 차단됨"},
    {"no-password", ASKED CONNECTS "+9\nerror !no-password", "x Administrator password needed | x No permission | - Not connected | - Not checked | Retry, Cancel", "관리자 암호 필요"},
    {"setup-failed", ASKED CONNECTS "error !setup-failed", "x Laptop setup did not finish | x Not set up | - Not connected | - Not checked | Retry, Cancel", "노트북 설정이 끝나지 않음"},
    {"helper-stopped", UP "error !helper-stopped", "x Connection stopped on this laptop | x Stopped | - Not connected | - Not checked | Retry, Cancel", "이 노트북에서 연결이 중단됨"},
    {"cleanup", UP "error !cleanup", "x Network settings not confirmed | x Check needed | - Not connected | - Not checked | Retry, Cancel", "네트워크 설정 복구를 확인하지 못함"},
    {"lost-contact", UP "error !lost-contact", "x Phone connection lost | - Ready | x No reply | - Not checked | Retry, Cancel", "휴대폰과 연결 끊김"},
    {"no-browser", "searching \n" CONNECTS "error !no-browser", "x No browser found | x No browser | - Not connected | - Not checked | Retry, Cancel", "브라우저를 찾지 못함"},
    {"error", "searching \nerror <b>Setup page</b> returned HTTP 503 & closed", "x Connection issue | x Not connected | - Not connected | - Not checked | Retry, Cancel", "연결 문제"},

    {"running", "fatal !running\ncrash", "x Connect is already running | x In use elsewhere | - Not connected | - Not checked | Retry", "Connect가 이미 실행 중"},
    {"record", "fatal !record\ncrash", "x Saved phone is unreadable | x Pairing needed | - Not connected | - Not checked | Pair again", "저장된 휴대폰을 읽을 수 없음"},
    {"cleanup-at-end", UP "stop\nfatal !cleanup\ncrash", "x Network settings not confirmed | x Check needed | - Not connected | - Not checked | Retry", "네트워크 설정 복구를 확인하지 못함"},
    {"missing", "missing", "x zRelay-Connect did not start | x Not started | - Not connected | - Not checked | Retry", "zRelay-Connect를 시작하지 못함"},
    {"stopped", UP "crash", "x Connect stopped unexpectedly | x Stopped | - Not connected | - Not checked | Retry", "Connect가 예기치 않게 종료됨"},

    {"browser", "searching \n" CONNECTS "browser 192.168.49.1\n+95", "+ Connected · Browser only | + Separate browser window | + Browser only | - Not checked | Disconnect", "연결됨 · 브라우저만"},
    {"browser-lost", "searching \n" CONNECTS "browser 192.168.49.1\n+95\ndisconnected \n+6", ". Reconnecting… | - Ready | . Reconnecting | - Not checked | Cancel", "다시 연결 중…"},
    {"disconnecting", UP "stop", ". Disconnecting… | . Restoring settings | - Not connected | - Not checked", "연결 해제 중…"},
    {"still-checking", UP "quit\n+45", "x Network settings not confirmed | x Check needed | - Not connected | - Not checked | Close window", "네트워크 설정 복구를 확인하지 못함"},
    {"quitting", UP "quit", ". Quitting… | . Restoring settings | - Not connected | - Not checked", "종료 중…"},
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

// What a person sees apart from the sentence.
static char *row(const View *v) {
    static const char marks[] = {[UNKNOWN] = '-', [WAITING] = '.', [GOOD] = '+', [ATTENTION] = '!', [BROKEN] = 'x'};
    GString *out = g_string_new(NULL);
    g_string_append_printf(out, "%c %s", marks[v->mark], v->title);
    for (int i = 0; i < HOPS; i++)
        g_string_append_printf(out, " | %c %s%s%s", marks[v->hops[i].mark], v->hops[i].word, *v->hops[i].value ? " " : "", v->hops[i].value);
    const char *const buttons[] = {v->action_label, v->stop_label, v->other_phone ? TR("Pair another phone", "다른 휴대폰 등록") : NULL};
    const char *before = " | ";
    for (guint i = 0; i < G_N_ELEMENTS(buttons); i++) {
        if (!buttons[i]) continue;
        g_string_append_printf(out, "%s%s", before, buttons[i]);
        before = ", ";
    }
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

// A sentence that the window explains reaches its words in both languages, and
// a scene shows each way in which it can appear.
static void test_reasons(void) {
    for (guint i = 0; i < reason_count; i++) {
        const Reason *why = &reasons[i];
        gboolean error = !why->title.en, again = !why->again.en;
        for (guint k = 0; k < G_N_ELEMENTS(why->engine) && why->engine[k].en; k++) {
            g_autofree char *en = clean_text(why->engine[k].en), *ko = clean_text(why->engine[k].ko);
            g_assert(reason_for(en) == why && reason_for(ko) == why);
        }
        for (gsize n = 0; n < G_N_ELEMENTS(scenes); n++) {
            Status s = {0};
            View v;
            stage(&s, scenes[n].steps, &v);
            if (s.reason == why && (s.phase == TROUBLE || s.phase == FAILURE)) error = TRUE;
            if (s.reason == why && s.phase == LOST) again = TRUE;
            status_clear(&s);
        }
        if (!error || !again) g_error("no scene shows \"%s\"", why->name);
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
    const char *password = TR("password", "암호"), *covers = TR("This also covers reconnecting to this phone until you disconnect.",
                                                              "연결을 해제할 때까지 이 휴대폰에 다시 연결할 때도 적용됩니다.");
    for (gsize i = 0; i < G_N_ELEMENTS(trials); i++) {
        Status s = {0};
        View v;
        g_assert(stage(&s, trials[i].steps, &v));
        if (s.prompt != trials[i].want) g_error("password trial %d: %d, expected %d", (int)i, s.prompt, trials[i].want);
        for (int later = 0; later < 2; later++) {
            gboolean named = strstr(v.sentence, password) != NULL;
            g_assert_cmpint(named, ==, s.prompt != ASKS_NOT);
            g_assert_cmpint(strstr(v.sentence, covers) != NULL, ==, named);
            g_assert_cmpint(strstr(v.sentence, TR("If this laptop asks", "물으면")) != NULL, ==, s.prompt == ASKS_MAYBE);
            g_assert_cmpint(strstr(v.sentence, TR("behind other windows", "다른 창 뒤")) != NULL, ==, later && s.prompt == ASKS);
            look(&s, "+10", &v);
        }
        // The next request of the phone says the same.
        look(&s, "approval 12CD-3456-78EF · 192.168.49.212", &v);
        g_assert_cmpint(strstr(v.sentence, password) != NULL, ==, s.prompt != ASKS_NOT);
        status_clear(&s);
    }
}

// The largest numbers that the parser accepts still fit.
static void test_largest(void) {
#define LARGEST(bytes) "@zrelay\tlinkstats\t{\"v\":1,\"phoneUs\":1500000,\"via\":\"mux\",\"active\":32768,\"pending\":32768," \
        "\"dns\":32768,\"limit\":32768,\"busy\":18446744073709551615,\"lanes\":4,\"iface\":\"utunABCDEF12345\",\"link\":\"enp0ABCDEF12345\"," \
        "\"primary\":true,\"up\":" bytes ",\"down\":" bytes ",\"tcp\":0,\"udp\":32768,\"udpShared\":true}"
    Status s = {0};
    View v;
    int before, after;
    gtk_window_get_size(GTK_WINDOW(panel.window), &before, NULL);
    g_assert(stage(&s, ASKED CONNECTS TUNNELS "+2000000", &v) && status_event(&s, LARGEST("0"), test_clock));
    test_clock += SECOND;
    g_assert(status_event(&s, LARGEST("18446744073709551615"), test_clock));
    status_view(&s, test_clock, &v);
    panel_show(&s, &v);
    settle();
    gtk_window_get_size(GTK_WINDOW(panel.window), &after, NULL);
    g_assert_cmpstr(v.hops[LAPTOP].value, ==, "↓ 18.4 EB/s   ↑ 18.4 EB/s");
    g_assert_cmpstr(v.clock, ==, "555:33:21");
    g_assert_cmpint(before, ==, after);
    look(&s, "disconnected !lost-phone\n+2000000", &v);
    panel_show(&s, &v);
    settle();
    gtk_window_get_size(GTK_WINDOW(panel.window), &after, NULL);
    g_assert_cmpstr(v.clock, ==, TR("Lost 555:33:20 ago", "끊긴 지 555:33:20"));
    g_assert_cmpint(before, ==, after);
    status_clear(&s);
}

static void test_readings(void) {
    Status s = {0};
    View v;
    // Rates need two reports. Before that, a dash and not a zero.
    stage(&s, ASKED CONNECTS TUNNELS "+3\n* 13000 6 3300000 36000000 2", &v);
    g_assert(!*v.hops[LAPTOP].value && v.hops[INTERNET].mark == UNKNOWN);
    g_assert_cmpstr(v.hops[PHONE].value, ==, "13 ms");
    look(&s, "+3\n* 199000 6 3630000 39600000 2", &v);
    g_assert_cmpstr(v.hops[LAPTOP].value, ==, "↓ 1.2 MB/s   ↑ 110 KB/s");
    g_assert_cmpstr(v.hops[INTERNET].value, ==, TR("6 connections", "연결 6개"));
    g_assert(v.mark == GOOD && v.hops[INTERNET].mark == GOOD);
    g_assert_cmpstr(v.clock, ==, "0:06");
    look(&s, "+3\n* 200000 6 3630000 39600000 2", &v);
    g_assert(v.mark == ATTENTION && strstr(v.sentence, TR("“Keep the screen on, dimmed”", "‘화면을 켠 채 어둡게’")));
    // Counters that start over, and a gap, give no rate.
    look(&s, "+3\n* 13000 6 10 20 2", &v);
    g_assert(!*v.hops[LAPTOP].value);
    look(&s, "+10\n* 13000 6 3630000 39600000 2", &v);
    g_assert(!*v.hops[LAPTOP].value);
    // No change is a known zero. Old traffic proves nothing about the Internet.
    for (int i = 0; i < 6; i++) look(&s, "+3\n* 13000 6 3630000 39600000 2", &v);
    g_assert_cmpstr(v.hops[LAPTOP].value, ==, "↓ 0 B/s   ↑ 0 B/s");
    g_assert(v.hops[INTERNET].mark == UNKNOWN);
    // Neither do bytes without an open TCP connection.
    look(&s, "+3\n* 13000 6 3630000 49600000 6", &v);
    g_assert(v.hops[INTERNET].mark == UNKNOWN);

    // One missed check is a reading, two are a break.
    look(&s, "+3\n* 0 6 3630000 49600000 2", &v);
    g_assert(v.mark == GOOD && v.hops[PHONE].mark == ATTENTION && !*v.hops[PHONE].value);
    look(&s, "+3\n* 0 6 3630000 49600000 2", &v);
    g_assert(v.mark == BROKEN && v.hops[PHONE].mark == BROKEN && !v.action_label);
    look(&s, "+3\n* 12000 6 3630000 49600000 2\n+8", &v);
    g_assert(v.mark == GOOD);
    look(&s, "+1", &v);
    g_assert(v.mark == WAITING && !v.action_label && !*v.hops[PHONE].value);
    // No report at all, not even one.
    stage(&s, ASKED CONNECTS TUNNELS "+9", &v);
    g_assert_cmpstr(v.hops[PHONE].word, ==, TR("Checking", "확인 중"));
    status_clear(&s);
}

static void test_recovery(void) {
    Status s = {0};
    View v;
    stage(&s, LOST_PHONE, &v);
    g_assert_cmpstr(v.clock, ==, TR("Lost 0:00 ago", "끊긴 지 0:00"));
    look(&s, "+19", &v);
    g_assert(!v.action_label && v.stop_label);
    look(&s, "+1", &v);
    g_assert(v.action == RETRY_NOW);
    // The command shows that it arrived, and the clock of the loss goes on.
    look(&s, "+1\nretry\nsearching \n+1", &v);
    g_assert(!v.action_label);
    g_assert_cmpstr(v.clock, ==, TR("Lost 0:22 ago", "끊긴 지 0:22"));
    look(&s, "+19", &v);
    g_assert(v.action == RETRY_NOW);
    // Neither an error nor a request on the way hides how long it has been.
    look(&s, "error !data-limit\n+10\n" ASKED "+4\n" CONNECTS "+5", &v);
    g_assert_cmpstr(v.clock, ==, TR("Lost 1:00 ago", "끊긴 지 1:00"));
    // The engine goes from a reason to a tunnel without a word in between.
    static const char *const reasons_up[] = {"disconnected !lost-phone\n", "error !routes\n", "error !data-limit\n", "error !blocked\n"};
    for (gsize i = 0; i < G_N_ELEMENTS(reasons_up); i++) {
        g_autofree char *steps = g_strconcat(UP, reasons_up[i], "+30\n" TUNNELS "+1", NULL);
        g_assert(stage(&s, steps, &v));
        g_assert(v.mark == GOOD && !s.lost && !s.failing && !s.message && s.prompt == ASKS_NOT && !*v.hops[PHONE].value);
        g_assert_cmpstr(v.clock, ==, "0:01");
    }
    // A link that goes away wins over what was wrong before.
    look(&s, "error !routes\n+30\ndisconnected !lost-phone\n+1", &v);
    g_assert(v.mark == WAITING && strstr(v.sentence, TR("does not answer", "응답하지 않습니다")));
    // Another phone starts from nothing.
    look(&s, "pairing ", &v);
    g_assert(v.entry && !*v.clock && !*s.code && !*s.phone);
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
    g_assert(v.action == CLOSE_WINDOW && status_overdue(&s, test_clock));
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
        g_assert(s.phase == APPROVAL && !v.compare && !*s.code && !*s.laptop && strstr(v.sentence, TR("Do not allow", "승인하지 말고")));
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
    View shown;
    if (!stage(&s, scene->steps, &shown)) g_error("%s: an event does not count", scene->name);
    panel_show(&s, &shown);
    gtk_expander_set_expanded(GTK_EXPANDER(panel.details), TRUE);
    settle();
    const View *v = &panel.view;
    g_autofree char *got = row(v);
    if (!korean && strcmp(got, scene->row)) g_error("%s shows\n%s", scene->name, got);
    g_assert_cmpstr(gtk_label_get_text(GTK_LABEL(panel.title)), ==, korean ? scene->ko : v->title);
    g_assert_cmpint(gtk_widget_get_visible(panel.action), ==, v->action != NO_ACTION);
    g_assert_cmpint(gtk_widget_get_visible(panel.other), ==, v->other_phone);
    g_assert_cmpint(gtk_widget_get_visible(panel.pair), ==, s.phase == PAIR);
    g_assert_cmpint(gtk_widget_get_visible(panel.compare), ==, *s.code && s.phase == APPROVAL);
    // The engine's text is text.
    g_assert(!gtk_label_get_use_markup(GTK_LABEL(panel.sentence)));
    if (!strcmp(scene->name, "error"))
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
        static const char *const never[] = {"휴대전화", "컴퓨터", "computer", "Approve", "Windows", "macOS", "-forget", "-autostart"};
        gboolean engine = label == GTK_LABEL(panel.fact_values[ROW_MESSAGE]);
        for (guint k = 0; k < G_N_ELEMENTS(never); k++)
            if (!engine && (!*text || strstr(text, never[k]))) g_error("%s: unexpected words \"%s\"", scene->name, text);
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
    // Only open details may need to scroll.
    gtk_expander_set_expanded(GTK_EXPANDER(panel.details), FALSE);
    settle();
    GtkAdjustment *range = gtk_scrolled_window_get_vadjustment(GTK_SCROLLED_WINDOW(panel.scroll));
    double more = gtk_adjustment_get_upper(range) - gtk_adjustment_get_page_size(range);
    if (more > 0) g_error("%s at %d%% scrolls by %.0f px", scene->name, percent, more);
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
        int width = 0;
        korean = k ? !chosen : chosen;
        test_reasons();
        test_password();
        test_readings();
        test_recovery();
        open_panel(k);
        test_order();
        test_focus();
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
            if (!strcmp(scenes[i].name, "connected") || !strcmp(scenes[i].name, "routes")) {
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
