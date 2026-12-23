#include "status.h"
#include <string.h>

gboolean korean;

// ---- text from the engine

void lines_feed(Lines *l, const char *data, gsize size, void (*line)(const char *, gpointer), gpointer user) {
    for (gsize i = 0; i < size; i++) {
        if (data[i] == '\n') {
            l->text[l->used] = 0;
            if (!l->skip) line(l->text, user);
            l->used = 0;
            l->skip = FALSE;
        } else if (!data[i] || l->used == LINE_MOST) {
            l->skip = TRUE;
        } else {
            l->text[l->used++] = data[i];
        }
    }
}

// One bounded line without control, direction or invisible characters.
char *clean_text(const char *raw) {
    GString *out = g_string_new(NULL);
    g_autofree char *valid = g_utf8_make_valid(raw, -1);
    int count = 0;
    for (const char *p = valid; *p; p = g_utf8_next_char(p)) {
        gunichar c = g_utf8_get_char(p);
        if (c == 0xfffd) continue;
        switch (g_unichar_type(c)) {
        case G_UNICODE_CONTROL: case G_UNICODE_FORMAT: case G_UNICODE_SURROGATE:
        case G_UNICODE_PRIVATE_USE: case G_UNICODE_UNASSIGNED:
        case G_UNICODE_LINE_SEPARATOR: case G_UNICODE_PARAGRAPH_SEPARATOR:
            continue;
        default:
            break;
        }
        if (count++ == TEXT_MOST) {
            g_string_append(out, "…");
            break;
        }
        g_string_append_unichar(out, c);
    }
    return g_strstrip(g_string_free(out, FALSE));
}

gboolean pairing_code(const char *text, char code[13]) {
    gsize n = 0;
    for (const char *p = text; *p; p++) {
        if (*p == '-' || *p == ' ') continue;
        if (n == 12 || !g_ascii_isxdigit(*p)) return FALSE;
        code[n++] = g_ascii_toupper(*p);
    }
    code[n] = 0;
    return n == 12;
}

static gboolean address(const char *text, char out[16]) {
    if (strlen(text) > 15 || !g_hostname_is_ip_address(text) || strchr(text, ':')) return FALSE;
    g_strlcpy(out, text, 16);
    return TRUE;
}

// "AABB-CCDD-EEFF · 192.168.49.101" and nothing else.
static gboolean approval(const char *text, char code[15], char laptop[16]) {
    static const char separator[] = " · ";
    for (int i = 0; i < 14; i++)
        if (i % 5 == 4 ? text[i] != '-' : !g_ascii_isdigit(text[i]) && (text[i] < 'A' || text[i] > 'F')) return FALSE;
    if (!g_str_has_prefix(text + 14, separator) || !address(text + 14 + strlen(separator), laptop)) return FALSE;
    g_strlcpy(code, text, 15);
    return TRUE;
}

// ---- link statistics: one flat JSON object of numbers, names and booleans

static gboolean name(const char **p, char out[16]) {
    if (**p != '"') return FALSE;
    const char *start = ++*p, *end = start;
    while (g_ascii_isalnum(*end)) end++;
    if (*end != '"' || end - start > 15) return FALSE;
    memcpy(out, start, (gsize)(end - start));
    out[end - start] = 0;
    *p = end + 1;
    return TRUE;
}

static gboolean number(const char **p, guint64 *out) {
    const char *s = *p;
    guint64 n = 0;
    if (!g_ascii_isdigit(*s) || (*s == '0' && g_ascii_isdigit(s[1]))) return FALSE;
    for (; g_ascii_isdigit(*s); s++) {
        guint64 digit = (guint64)(*s - '0');
        if (n > (G_MAXUINT64 - digit) / 10) return FALSE;
        n = n * 10 + digit;
    }
    *p = s;
    *out = n;
    return TRUE;
}

static gboolean truth(const char **p, gboolean *out) {
    *out = g_str_has_prefix(*p, "true");
    if (!*out && !g_str_has_prefix(*p, "false")) return FALSE;
    *p += *out ? 4 : 5;
    return TRUE;
}

gboolean link_stats_parse(const char *p, LinkStats *out) {
    LinkStats v = {0};
    guint64 version = 0, dns = 0, busy = 0, lanes = 0, udp = 0;
    gboolean primary = FALSE, shared = FALSE;
    char via[16] = "", device[16];
    const struct { const char *key; guint64 *number; char *name; gboolean *truth; } fields[] = {
        {"v", &version, NULL, NULL}, {"phoneUs", &v.phone_us, NULL, NULL}, {"via", NULL, via, NULL},
        {"active", &v.active, NULL, NULL}, {"pending", &v.pending, NULL, NULL}, {"dns", &dns, NULL, NULL},
        {"limit", &v.limit, NULL, NULL}, {"busy", &busy, NULL, NULL}, {"lanes", &lanes, NULL, NULL},
        {"iface", NULL, device, NULL}, {"link", NULL, device, NULL}, {"primary", NULL, NULL, &primary},
        {"up", &v.up, NULL, NULL}, {"down", &v.down, NULL, NULL}, {"tcp", &v.tcp, NULL, NULL},
        {"udp", &udp, NULL, NULL}, {"udpShared", NULL, NULL, &shared}
    };
    guint seen = 0;
    if (strlen(p) > 512 || *p++ != '{') return FALSE;
    do {
        char key[16], text[16];
        guint64 n;
        gboolean b;
        if (!name(&p, key) || *p++ != ':') return FALSE;
        gsize i = 0;
        while (i < G_N_ELEMENTS(fields) && strcmp(key, fields[i].key)) i++;
        if (i < G_N_ELEMENTS(fields)) {
            if (seen & 1u << i) return FALSE;
            seen |= 1u << i;
            if (fields[i].number ? !number(&p, fields[i].number) :
                fields[i].name ? !name(&p, fields[i].name) : !truth(&p, fields[i].truth)) return FALSE;
        } else if (!number(&p, &n) && !name(&p, text) && !truth(&p, &b)) {
            return FALSE;
        }
    } while (*p++ == ',');
    if (p[-1] != '}' || *p || seen != (1u << G_N_ELEMENTS(fields)) - 1) return FALSE;
    gboolean mux = !strcmp(via, "mux");
    if (version != 1 || (!mux && strcmp(via, "direct")) || v.phone_us > 1500000 ||
        v.limit < 16 || v.limit > 32768 || v.active > 32768 || v.pending > v.active || dns > v.active ||
        v.tcp > v.active || udp != v.active - v.tcp || lanes > 4 || (shared && !lanes) ||
        (mux ? v.active > v.limit : lanes || v.limit > 192)) return FALSE;
    *out = v;
    return TRUE;
}

// ---- phases

static void enter(Status *s, Phase phase, const char *detail, gint64 now) {
    if (phase != s->phase) s->since = now;
    s->phase = phase;
    g_free(s->message);
    s->message = detail && *detail ? g_strdup(detail) : NULL;
    s->reason = s->message ? reason_for(s->message) : NULL;
}

void status_clear(Status *s) {
    g_free(s->message);
    *s = (Status){0};
}

void status_begin(Status *s, gint64 now) {
    status_clear(s);
    s->running = TRUE;
    enter(s, SEARCH, NULL, now);
    s->since = now;
}

static void record(Status *s, const LinkStats *row, gint64 now) {
    gint64 gap = now - s->heard;
    // At least 1000 bytes per second. Bare acknowledgements stay far below this.
    if (s->heard && gap > 0 && gap <= STATS_PATIENCE && row->tcp > row->pending && row->down >= s->stats.down &&
        (double)(row->down - s->stats.down) * SECOND >= 1000. * (double)gap) s->traffic = now;
    s->misses = row->phone_us ? 0 : s->misses + 1;
    s->stats = *row;
    s->heard = now;
}

// A connection works. What was wrong before does not matter any more.
static void works(Status *s, gboolean browser, gint64 now) {
    s->connected = now;
    s->failing = s->heard = s->traffic = 0;
    s->misses = 0;
    s->lost = s->entered = FALSE;
    // The permission outlives a browser session.
    if (!browser) s->prompt = ASKS_NOT;
    else if (s->prompt == ASKS) s->prompt = ASKS_MAYBE;
}

gboolean status_event(Status *s, const char *line, gint64 now) {
    static const char *const names[] = {
        "pairing", "invalid", "searching", "approval", "connecting", "tunnel", "browser", "disconnected", "error", "fatal", "linkstats"
    };
    static const Phase phases[] = {PAIR, PAIR, SEARCH, APPROVAL, CONNECTING, TUNNEL, BROWSER, LOST, TROUBLE, FAILURE, TUNNEL};
    if (!g_str_has_prefix(line, "@zrelay\t")) return FALSE;
    g_auto(GStrv) parts = g_strsplit(line + strlen("@zrelay\t"), "\t", 2);
    guint i = 0;
    if (!parts[0] || !parts[1]) return FALSE;
    while (i < G_N_ELEMENTS(names) && strcmp(parts[0], names[i])) i++;
    if (i == G_N_ELEMENTS(names)) return FALSE;
    // While the engine ends, nothing but its last words counts.
    Phase phase = phases[i];
    if ((s->phase == STOPPING || s->phase == FAILURE) && phase != FAILURE) return FALSE;
    if (!strcmp(parts[0], "linkstats")) {
        // A last report can arrive after the end of its tunnel.
        LinkStats row;
        if (s->phase != TUNNEL || !link_stats_parse(parts[1], &row)) return FALSE;
        record(s, &row, now);
        return TRUE;
    }
    g_autofree char *detail = clean_text(parts[1]);
    const Reason *why = reason_for(detail);
    gint64 failing = 0;
    if (s->phase == TUNNEL || s->phase == BROWSER) s->lost = TRUE;
    switch (phase) {
    case TUNNEL:
    case BROWSER:
        works(s, phase == BROWSER, now);
        break;
    case PAIR:
        s->lost = FALSE;
        s->malformed = s->entered = FALSE;
        s->mismatched = !strcmp(parts[0], "invalid");
        s->prompt = ASKS_MAYBE;
        *s->code = *s->laptop = 0;
        break;
    case APPROVAL:
        s->entered = FALSE;
        if (s->prompt == ASKS_MAYBE) s->prompt = ASKS;  // Only All apps asks the phone first.
        if (!approval(detail, s->code, s->laptop)) *s->code = *s->laptop = 0;
        break;
    case CONNECTING:
        s->entered = FALSE;
        failing = s->failing;
        break;
    case LOST:
        s->entered = FALSE;
        failing = s->failing ? s->failing : now;
        if (why && why->helper) s->prompt = ASKS_NOT;
        break;
    case TROUBLE:
        s->entered = FALSE;
        if (why && why->retried) {
            failing = s->failing ? s->failing : now;
            if (why->helper) s->prompt = ASKS_NOT;
        } else if (why && (why->helper || !why->title.en)) {
            s->prompt = ASKS;  // The engine has given up what it does by itself with the permission.
        }
        break;
    case FAILURE:
        s->entered = FALSE;
        break;
    default:
        break;
    }
    s->failing = failing;
    enter(s, phase, phase == LOST || phase == TROUBLE || phase == FAILURE ? detail : NULL, now);
    return TRUE;
}

// An invalid code never reaches the engine.
void status_code(Status *s, gboolean valid, gint64 now) {
    enter(s, valid ? SEARCH : PAIR, NULL, now);
    s->entered = valid;
    s->malformed = !valid;
    s->mismatched = FALSE;
}

void status_retry(Status *s, gint64 now) {
    s->failing = 0;
    enter(s, SEARCH, NULL, now);
    s->since = now;
}

void status_stop(Status *s, gint64 now) {
    s->entered = FALSE;
    enter(s, STOPPING, NULL, now);
}

gboolean status_overdue(const Status *s, gint64 now) {
    return s->running && (s->phase == STOPPING || s->phase == FAILURE) && now - s->since >= QUIT_PATIENCE;
}

static void fail(Status *s, const char *reason, gint64 now) {
    s->running = s->closing = s->entered = FALSE;
    enter(s, FAILURE, NULL, now);
    s->reason = reason_named(reason);
}

void status_missing(Status *s, gint64 now) { fail(s, "missing", now); }

// A failure stays visible, also when the window was told to go.
gboolean status_end(Status *s, gboolean ok, gint64 now) {
    gboolean stopping = s->phase == STOPPING, quit = stopping && ok && s->closing;
    s->running = s->closing = FALSE;
    if (s->phase == FAILURE) return FALSE;  // Its last words say why.
    if (stopping && ok) status_clear(s);
    else fail(s, stopping ? "cleanup" : "stopped", now);
    return quit;
}

// ---- words

static const char *pick(Words w) { return TR(w.en, w.ko); }

static void say(View *v, Mark mark, const char *title, const char *sentence) {
    v->mark = mark;
    v->title = title;
    g_strlcpy(v->sentence, sentence ? sentence : "", sizeof v->sentence);
}

static void offer(View *v, Action action, const char *label) {
    v->action = action;
    v->action_label = label;
}

// Only shortens a wait. The engine connects without it too.
static void retry_now(View *v) { offer(v, RETRY_NOW, TR("Retry now", "지금 다시 시도")); }

static void fail_at(View *v, int hop, const char *word) {
    v->hops[hop] = BROKEN;
    v->word = word;
}

static void act(View *v, Action action) {
    offer(v, action, action == PAIR_AGAIN ? TR("Pair again", "다시 등록") : TR("Retry", "다시 시도"));
}

// The engine has tried by itself for a while.
static gboolean late(const Status *s, gint64 now) { return now - (s->failing ? s->failing : s->since) >= RETRY_PATIENCE; }

// Everything that the engine does by itself after a loss or a failed attempt.
// The reason stays as long as it is the last one.
static void retry_view(const Status *s, gint64 now, View *v) {
    const Reason *why = s->reason && s->reason->word.en ? s->reason : NULL;
    // The engine's own words are all that is known about anything else.
    say(v, WAITING, s->lost ? TR("Reconnecting", "다시 연결 중") : TR("Connecting", "연결 중"), why ? NULL : s->message);
    v->path = s->lost || s->phase == LOST;
    if (s->phase == CONNECTING) {
        v->hops[LAPTOP] = WAITING;
        v->hops[PHONE] = GOOD;
        return;
    }
    if (why) fail_at(v, why->hop, pick(why->word));
    else v->hops[PHONE] = WAITING;
    if (!late(s, now)) return;
    retry_now(v);
    if (why ? why->hop == PHONE : !s->message)
        g_strlcpy(v->sentence, why && why->late.en ? pick(why->late) :
                  TR("Check that the phone is near and still sharing.", "휴대폰이 가까이 있고 공유 중인지 확인하세요."), sizeof v->sentence);
}

static void tunnel_view(const Status *s, gint64 now, View *v) {
    const LinkStats *row = &s->stats;
    v->path = TRUE;
    v->hops[LAPTOP] = GOOD;
    v->hops[PHONE] = WAITING;
    v->stop_label = TR("Disconnect", "연결 해제");
    if (*s->code) v->details = THIS_LAPTOP;
    // The engine gives a silent phone up after a few seconds and connects
    // again by itself.
    if (s->misses > 1) {
        say(v, BROKEN, TR("Phone is not replying", "휴대폰 응답 없음"), NULL);
        fail_at(v, PHONE, TR("No reply", "응답 없음"));
        return;
    }
    if (now - (s->heard ? s->heard : s->connected) >= STATS_PATIENCE) {
        say(v, WAITING, TR("Checking the connection", "연결 확인 중"), NULL);
        return;
    }
    say(v, GOOD, TR("Connected", "연결됨"), NULL);
    // Open connections that carry data are the only sign of the Internet that
    // the engine gives. Without them nothing is known about it.
    if (s->traffic && now - s->traffic < TRAFFIC_PATIENCE) v->hops[INTERNET] = GOOD;
    if (!s->heard || s->misses) return;
    guint ms = (guint)MAX((row->phone_us + 500) / 1000, 1);
    if (ms >= 1000) g_snprintf(v->reading, sizeof v->reading, "%.1f s", ms / 1000.);
    else g_snprintf(v->reading, sizeof v->reading, "%u ms", ms);
    v->hops[PHONE] = ms >= 200 ? ATTENTION : GOOD;
    if (row->active * 10 >= row->limit * 9) {
        say(v, ATTENTION, TR("Too many connections", "연결이 너무 많음"), TR("Pause apps that use a lot of traffic.", "통신량이 많은 앱을 잠시 멈추세요."));
        v->hops[INTERNET] = ATTENTION;
    } else if (ms >= 200) {
        say(v, ATTENTION, TR("Slow", "느림"),
            TR("In zRelay on the phone, turn on “Keep the screen on, dimmed”.", "휴대폰의 zRelay에서 ‘화면을 켠 채 어둡게’를 켜세요."));
    }
}

// The permission lasts as long as the engine keeps this phone.
static void connecting_view(const Status *s, gint64 now, View *v) {
    if (s->prompt == ASKS_NOT) retry_view(s, now, v);
    else if (s->prompt == ASKS) say(v, WAITING, TR("Allow zRelay-Connect", "zRelay-Connect를 허용하세요"),
        TR("The administrator password also covers reconnecting until you disconnect.",
           "관리자 암호는 연결을 해제할 때까지 다시 연결할 때도 적용됩니다."));
    else say(v, WAITING, TR("Connecting", "연결 중"),
        TR("If this laptop asks for the administrator password, it also covers reconnecting until you disconnect.",
           "이 노트북이 관리자 암호를 물으면, 그 암호는 연결을 해제할 때까지 다시 연결할 때도 적용됩니다."));
}

static void trouble_view(const Status *s, gint64 now, View *v) {
    const Reason *why = s->reason && s->reason->title.en ? s->reason : NULL;
    if (why) {
        say(v, BROKEN, pick(why->title), pick(why->note));
        if (why->details != THIS_LAPTOP || *s->code) v->details = why->details;
    } else {
        // The engine's own words are all that is known about anything else.
        say(v, BROKEN, TR("Connection issue", "연결 문제"), s->message);
    }
    if (s->phase == FAILURE && s->running) {  // It is still on its way out.
        if (status_overdue(s, now)) offer(v, QUIT, TR("Quit zRelay", "zRelay 종료"));
        return;
    }
    if (!why || !why->retried) act(v, why ? why->action : RETRY_NOW);
    // Who has just changed the laptop need not wait.
    else if (why->hop == LAPTOP || late(s, now)) retry_now(v);
}

void status_view(const Status *s, gint64 now, View *v) {
    memset(v, 0, sizeof *v);
    if (s->running && s->phase != FAILURE && s->phase != STOPPING) v->stop_label = TR("Cancel", "취소");
    switch (s->phase) {
    case IDLE:
        say(v, UNKNOWN, TR("Not connected", "연결 안 됨"),
            TR("Join this laptop to the phone’s Wi-Fi first.", "먼저 이 노트북을 휴대폰 Wi-Fi에 연결하세요."));
        offer(v, CONNECT, TR("Connect", "연결"));
        break;
    case SEARCH:
        if (s->lost) {
            retry_view(s, now, v);
        } else if (now - s->since < SEARCH_PATIENCE) {
            say(v, WAITING, TR("Looking for your phone", "휴대폰 찾는 중"), NULL);
        } else if (s->entered) {
            say(v, ATTENTION, TR("Phone not found", "휴대폰을 찾지 못함"),
                TR("Check the code and join the phone’s Wi-Fi on this laptop.", "코드를 확인하고 이 노트북을 휴대폰 Wi-Fi에 연결하세요."));
            offer(v, RETRY_NOW, TR("Enter the code again", "코드 다시 입력"));  // The engine asks for it after a retry.
        } else {
            say(v, ATTENTION, TR("Phone not found", "휴대폰을 찾지 못함"),
                TR("Turn on sharing on the phone and join its Wi-Fi on this laptop.", "휴대폰에서 공유를 켜고 이 노트북을 그 Wi-Fi에 연결하세요."));
            v->other_phone = TRUE;
            retry_now(v);
        }
        break;
    case PAIR:
        v->entry = TRUE;
        if (s->malformed) say(v, ATTENTION, TR("Check the code", "코드 확인 필요"),
            TR("The code has 12 characters, 0–9 and A–F.", "코드는 숫자와 A~F로 된 12자리입니다."));
        else if (s->mismatched) say(v, ATTENTION, TR("Check the code", "코드 확인 필요"),
            TR("The phone on this Wi-Fi has a different code.", "이 Wi-Fi에 있는 휴대폰의 코드와 다릅니다."));
        else say(v, WAITING, TR("Pair your phone", "휴대폰 등록"), NULL);
        offer(v, SUBMIT, TR("Pair", "등록"));
        break;
    case APPROVAL:
        v->compare = *s->code != 0;
        if (v->compare) {
            say(v, WAITING, TR("Allow on your phone", "휴대폰에서 승인하세요"), TR("Allow only if both match.", "둘 다 같을 때만 승인하세요."));
        } else {
            // Without the values nobody can compare anything.
            say(v, ATTENTION, TR("Device code not available", "기기 코드를 표시할 수 없음"),
                TR("Do not allow this laptop on the phone.", "휴대폰에서 이 노트북을 승인하지 마세요."));
            act(v, RETRY_NOW);
        }
        break;
    case CONNECTING:
        connecting_view(s, now, v);
        break;
    case TUNNEL:
        tunnel_view(s, now, v);
        break;
    case BROWSER:
        say(v, GOOD, TR("Only the browser is connected", "브라우저만 연결됨"),
            TR("Use the browser window that zRelay opened.", "zRelay가 연 브라우저 창을 사용하세요."));
        v->path = TRUE;
        v->hops[LAPTOP] = v->hops[PHONE] = GOOD;
        v->stop_label = TR("Disconnect", "연결 해제");
        break;
    case LOST:
        retry_view(s, now, v);
        break;
    case TROUBLE:
    case FAILURE:
        trouble_view(s, now, v);
        break;
    case STOPPING:
        say(v, WAITING, s->closing ? TR("Quitting", "종료 중") : TR("Disconnecting", "연결 해제 중"), NULL);
        if (status_overdue(s, now)) {
            // Nobody can retry before the engine has ended. It goes on without
            // the window too.
            const Reason *why = reason_named("cleanup");
            say(v, BROKEN, pick(why->title), pick(why->note));
            offer(v, QUIT, TR("Quit zRelay", "zRelay 종료"));
        }
        break;
    }
}
