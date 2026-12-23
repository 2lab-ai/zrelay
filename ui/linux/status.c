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
    guint64 version = 0;
    gboolean primary = FALSE, shared = FALSE;
    char via[16] = "";
    const struct { const char *key; guint64 *number; char *name; gboolean *truth; } fields[] = {
        {"v", &version, NULL, NULL}, {"phoneUs", &v.phone_us, NULL, NULL}, {"via", NULL, via, NULL},
        {"active", &v.active, NULL, NULL}, {"pending", &v.pending, NULL, NULL}, {"dns", &v.dns, NULL, NULL},
        {"limit", &v.limit, NULL, NULL}, {"busy", &v.busy, NULL, NULL}, {"lanes", &v.lanes, NULL, NULL},
        {"iface", NULL, v.iface, NULL}, {"link", NULL, v.link, NULL}, {"primary", NULL, NULL, &primary},
        {"up", &v.up, NULL, NULL}, {"down", &v.down, NULL, NULL}, {"tcp", &v.tcp, NULL, NULL},
        {"udp", &v.udp, NULL, NULL}, {"udpShared", NULL, NULL, &shared}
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
    v.mux = !strcmp(via, "mux");
    if (version != 1 || (!v.mux && strcmp(via, "direct")) || v.phone_us > 1500000 ||
        v.limit < 16 || v.limit > 32768 || v.active > 32768 || v.pending > v.active || v.dns > v.active ||
        v.tcp > v.active || v.udp != v.active - v.tcp || v.lanes > 4 || (shared && !v.lanes) ||
        (v.mux ? v.active > v.limit : v.lanes || v.limit > 192)) return FALSE;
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
    s->rated = s->heard && gap > 0 && gap <= STATS_PATIENCE && row->down >= s->stats.down && row->up >= s->stats.up;
    if (s->rated) {
        s->down = (double)(row->down - s->stats.down) * SECOND / (double)gap;
        s->up = (double)(row->up - s->stats.up) * SECOND / (double)gap;
        // Bytes per second. Bare acknowledgements stay far below this.
        if (row->tcp > row->pending && s->down >= 1000) s->traffic = now;
    }
    if (row->phone_us) {
        s->misses = 0;
        s->replied = now;
    } else {
        s->misses++;
    }
    s->stats = *row;
    s->heard = now;
}

// A connection works. What was wrong before does not matter any more.
static void works(Status *s, gboolean browser, gint64 now) {
    s->browser = browser;
    s->connected = now;
    s->lost = s->failing = s->heard = s->replied = s->traffic = 0;
    s->misses = 0;
    s->rated = s->entered = FALSE;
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
    if (s->phase == TUNNEL || s->phase == BROWSER) s->lost = now;
    switch (phase) {
    case TUNNEL:
    case BROWSER:
        works(s, phase == BROWSER, now);
        break;
    case PAIR:
        s->lost = 0;
        s->malformed = s->entered = FALSE;
        s->mismatched = !strcmp(parts[0], "invalid");
        s->prompt = ASKS_MAYBE;
        *s->code = *s->laptop = *s->phone = 0;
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
        } else if (why && (why->helper || why->again.en)) {
            s->prompt = ASKS;  // The engine has given up what it does by itself with the permission.
        }
        break;
    case FAILURE:
        s->entered = FALSE;
        break;
    default:
        break;
    }
    if (phase == CONNECTING || phase == TUNNEL || phase == BROWSER)
        if (!address(detail, s->phone)) *s->phone = 0;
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

static void amount(char *out, gsize size, double bytes, const char *per) {
    static const char *const units[] = {"B", "KB", "MB", "GB", "TB", "PB", "EB"};
    gsize i = 0;
    // 999.5 KB must not become 1000 KB.
    while (i + 1 < G_N_ELEMENTS(units) && bytes >= (i < 2 ? 999.5 : 999.95)) {
        bytes /= 1000;
        i++;
    }
    g_snprintf(out, size, i < 2 ? "%.0f %s%s" : "%.1f %s%s", bytes, units[i], per);
}

static void both_ways(char *out, gsize size, double down, double up, const char *per) {
    char a[24], b[24];
    amount(a, sizeof a, down, per);
    amount(b, sizeof b, up, per);
    g_snprintf(out, size, "↓ %s   ↑ %s", a, b);
}

static void duration(char *out, gsize size, gint64 time) {
    guint total = (guint)(MAX(time, 0) / SECOND);
    if (total >= 3600) g_snprintf(out, size, "%u:%02u:%02u", total / 3600, total / 60 % 60, total % 60);
    else g_snprintf(out, size, "%u:%02u", total / 60, total % 60);
}

static void hop(View *v, int i, Mark mark, const char *word) {
    v->hops[i].mark = mark;
    g_strlcpy(v->hops[i].word, word, sizeof v->hops[i].word);
}

static void say(View *v, Mark mark, const char *title, const char *sentence) {
    v->mark = mark;
    v->title = title;
    g_strlcpy(v->sentence, sentence, sizeof v->sentence);
}

static void offer(View *v, Action action, const char *label) {
    v->action = action;
    v->action_label = label;
}

// Only shortens a wait. The engine connects without it too.
static void retry_now(View *v) { offer(v, RETRY_NOW, TR("Retry now", "지금 다시 시도")); }

static void act(View *v, Action action) {
    offer(v, action, action == PAIR_AGAIN ? TR("Pair again", "다시 등록") : TR("Retry", "다시 시도"));
}

// The engine has tried by itself for a while.
static gboolean late(const Status *s, gint64 now) { return now - (s->failing ? s->failing : s->since) >= RETRY_PATIENCE; }

// Everything that the engine does by itself after a loss or a failed attempt.
// The reason stays as long as it is the last one.
static void retry_view(const Status *s, gint64 now, View *v) {
    const char *title = TR("Trying again…", "다시 시도 중…");
    hop(v, PHONE, WAITING, TR("Trying again", "다시 시도 중"));
    if (s->lost) {
        char time[24];
        title = TR("Reconnecting…", "다시 연결 중…");
        hop(v, PHONE, WAITING, TR("Reconnecting", "다시 연결 중"));
        duration(time, sizeof time, now - s->lost);
        g_snprintf(v->clock, sizeof v->clock, TR("Lost %s ago", "끊긴 지 %s"), time);
        g_strlcpy(v->spoken_clock, v->clock, sizeof v->spoken_clock);
    }
    if (s->phase == CONNECTING) {
        say(v, WAITING, s->lost ? title : TR("Connecting…", "연결 중…"),
            TR("The phone answered. Setting up the network on this laptop.", "휴대폰이 응답했습니다. 이 노트북의 네트워크를 설정하고 있습니다."));
        hop(v, LAPTOP, WAITING, TR("Setting up", "설정 중"));
        hop(v, PHONE, GOOD, TR("Found", "찾음"));
        return;
    }
    v->hops[PHONE].cut = TRUE;
    gboolean waited = late(s, now);
    const Reason *why = s->reason;
    const char *note =
        waited && why && why->late.en ? pick(why->late) :
        why && why->again.en ? pick(why->again) :
        s->message ? s->message :  // The engine's own words.
        waited ? TR("Check that the phone is near and still sharing. zRelay keeps trying.",
                    "휴대폰이 가까이 있고 공유 중인지 확인하세요. 계속 시도하고 있습니다.") :
        s->browser && s->lost ? TR("zRelay connects when the phone answers. A new browser window then opens.",
                                   "휴대폰이 응답하면 자동으로 연결합니다. 그때 새 브라우저 창이 열립니다.") :
        TR("zRelay connects by itself when the phone answers.", "휴대폰이 응답하면 자동으로 연결합니다.");
    say(v, WAITING, title, note);
    if (why && why->hop == LAPTOP && why->word.en) hop(v, LAPTOP, ATTENTION, pick(why->word));
    if (waited) retry_now(v);
}

static void tunnel_view(const Status *s, gint64 now, View *v) {
    const LinkStats *row = &s->stats;
    gint64 silence = now - (s->heard ? s->heard : s->connected);
    Hop *phone = &v->hops[PHONE], *net = &v->hops[INTERNET];
    char last[48] = "";
    if (s->replied) g_snprintf(last, sizeof last, TR(" · last reply %u s ago", " · 마지막 응답 %u초 전"), (guint)((now - s->replied) / SECOND));
    v->stop_label = TR("Disconnect", "연결 해제");
    hop(v, LAPTOP, GOOD, TR("All apps", "모든 앱"));
    // The engine gives a silent phone up after a few seconds and connects
    // again by itself. Until then only the reading is missing.
    if (s->misses > 1 || silence >= STATS_PATIENCE) {
        gboolean silent = s->misses > 1;
        if (silent) say(v, BROKEN, TR("Phone is not replying", "휴대폰 응답 없음"),
                        TR("zRelay keeps checking. It reconnects by itself if the phone stays silent.",
                           "계속 확인하고 있습니다. 응답이 없으면 자동으로 다시 연결합니다."));
        else say(v, WAITING, TR("Checking the connection…", "연결 확인 중…"),
                 TR("No status for a few seconds. zRelay checks this by itself.",
                    "몇 초째 연결 상태가 오지 않습니다. zRelay가 스스로 확인합니다."));
        hop(v, PHONE, silent ? BROKEN : WAITING, silent ? TR("Not replying", "응답 없음") : TR("Checking", "확인 중"));
        g_strlcat(phone->word, last, sizeof phone->word);
        return;
    }
    say(v, GOOD, TR("Connected · All apps", "연결됨 · 모든 앱"), TR("All apps use the phone’s connection.", "모든 앱이 휴대폰 인터넷을 사용합니다."));
    hop(v, PHONE, WAITING, TR("Waiting for a reply", "응답 확인 중"));
    if (!s->heard) return;
    if (s->rated) both_ways(v->hops[LAPTOP].value, sizeof v->hops[LAPTOP].value, s->down, s->up, "/s");
    g_snprintf(net->value, sizeof net->value, korean ? "연결 %u개" : row->active == 1 ? "%u connection" : "%u connections", (guint)row->active);
    // Open connections that carry data are the only sign of the Internet that
    // the engine gives. Without them nothing is known about it.
    if (s->traffic && now - s->traffic < TRAFFIC_PATIENCE) hop(v, INTERNET, GOOD, TR("In use", "사용 중"));
    if (s->misses) {
        hop(v, PHONE, ATTENTION, TR("Timed out", "시간 초과"));
        return;
    }
    guint ms = (guint)MAX((row->phone_us + 500) / 1000, 1);
    if (ms >= 1000) g_snprintf(phone->value, sizeof phone->value, "%.1f s", ms / 1000.);
    else g_snprintf(phone->value, sizeof phone->value, "%u ms", ms);
    hop(v, PHONE, GOOD, TR("Connected", "연결됨"));
    if (ms >= 200) hop(v, PHONE, ATTENTION, ms >= 1000 ? TR("Very slow", "매우 느림") : TR("Slow", "느림"));
    if (row->active * 10 >= row->limit * 9) {
        say(v, ATTENTION, TR("Connected · Crowded", "연결됨 · 혼잡"),
            TR("Close to the connection limit. Pause apps that use a lot of traffic.",
               "연결 수가 한도에 가깝습니다. 통신량이 많은 앱을 잠시 멈추세요."));
        hop(v, INTERNET, ATTENTION, TR("Near the limit", "한도 임박"));
        g_snprintf(net->value, sizeof net->value, "%u / %u", (guint)row->active, (guint)row->limit);
    } else if (ms >= 200) {
        say(v, ATTENTION, TR("Connected · Slow", "연결됨 · 느림"),
            TR("In zRelay on the phone, turn on “Keep the screen on, dimmed”, or move closer.",
               "휴대폰의 zRelay에서 ‘화면을 켠 채 어둡게’를 켜거나 더 가까이 두세요."));
    }
}

static void connecting_view(const Status *s, gint64 now, View *v) {
    if (s->prompt == ASKS_NOT) {
        retry_view(s, now, v);
        return;
    }
    const char *title = TR("Connecting…", "연결 중…");
    if (s->prompt == ASKS) {
        say(v, WAITING, title, now - s->since < PROMPT_PATIENCE ?
            TR("Enter the administrator password in the system window.", "시스템 창에 관리자 암호를 입력하세요.") :
            TR("No password window? It can be behind other windows.", "암호 창이 안 보이면 다른 창 뒤에 있는지 확인하세요."));
        hop(v, LAPTOP, WAITING, TR("Waiting for the password", "암호 입력 대기 중"));
        hop(v, PHONE, GOOD, TR("Allowed", "승인됨"));
    } else {
        say(v, WAITING, title, TR("If this laptop asks for the administrator password, enter it.", "이 노트북이 관리자 암호를 물으면 입력하세요."));
        hop(v, LAPTOP, WAITING, TR("Setting up", "설정 중"));
        hop(v, PHONE, GOOD, TR("Found", "찾음"));
    }
    // The permission lasts as long as the engine keeps this phone.
    g_strlcat(v->sentence, TR(" This also covers reconnecting to this phone until you disconnect.",
                              " 연결을 해제할 때까지 이 휴대폰에 다시 연결할 때도 적용됩니다."), sizeof v->sentence);
}

static void trouble_view(const Status *s, gint64 now, View *v) {
    const Reason *why = s->reason && s->reason->title.en ? s->reason : NULL;
    if (why) {
        say(v, BROKEN, pick(why->title), pick(why->note));
        hop(v, why->hop, BROKEN, pick(why->word));
        if (why->needs) g_strlcpy(v->rows[ROW_NEEDS], "polkit, iproute2, systemd-resolved, IPv6, /dev/net/tun", sizeof v->rows[0]);
    } else {
        // The engine's own words are all that is known about anything else.
        say(v, BROKEN, TR("Connection issue", "연결 문제"), s->message ? s->message : TR("Try connecting again.", "다시 연결해 주세요."));
        hop(v, LAPTOP, BROKEN, TR("Not connected", "연결 안 됨"));
    }
    if (s->phase == FAILURE && s->running) {  // It is still on its way out.
        if (status_overdue(s, now)) offer(v, CLOSE_WINDOW, TR("Close window", "창 닫기"));
        return;
    }
    if (!why || !why->retried) act(v, why ? why->action : RETRY_NOW);
    // Who has just changed the laptop need not wait.
    else if (why->hop == LAPTOP || late(s, now)) retry_now(v);
}

static void rows_view(const Status *s, View *v) {
    const LinkStats *row = &s->stats;
    gsize size = sizeof v->rows[0];
    if (s->phase == APPROVAL) return;  // Two values to compare are enough.
    g_strlcpy(v->rows[ROW_PHONE], s->phone, size);
    g_strlcpy(v->rows[ROW_LAPTOP], s->laptop, size);
    g_strlcpy(v->rows[ROW_CODE], s->code, size);
    if (s->reason && s->message) g_strlcpy(v->rows[ROW_MESSAGE], s->message, size);
    if (s->phase != TUNNEL || !s->heard) return;
    g_snprintf(v->rows[ROW_IFACE], size, "%s%s%s", row->iface, *row->iface && *row->link ? " → " : "", row->link);
    if (row->mux) g_snprintf(v->rows[ROW_TRANSPORT], size, TR("Multiplexed · %u Wi-Fi links", "다중화 · Wi-Fi 연결 %u개"), (guint)row->lanes);
    else g_strlcpy(v->rows[ROW_TRANSPORT], TR("Separate streams", "개별 연결"), size);
    g_snprintf(v->rows[ROW_FLOWS], size, "%u / %u · TCP %u · UDP %u", (guint)row->active, (guint)row->limit, (guint)row->tcp, (guint)row->udp);
    g_snprintf(v->rows[ROW_OPENING], size, TR("Opening %u · DNS %u · Delayed %" G_GUINT64_FORMAT, "대기 %u · DNS %u · 지연 누적 %" G_GUINT64_FORMAT "회"),
               (guint)row->pending, (guint)row->dns, row->busy);
    both_ways(v->rows[ROW_TOTAL], size, (double)row->down, (double)row->up, "");
}

void status_view(const Status *s, gint64 now, View *v) {
    memset(v, 0, sizeof *v);
    hop(v, LAPTOP, UNKNOWN, TR("Ready", "준비됨"));
    hop(v, PHONE, UNKNOWN, TR("Not connected", "연결 안 됨"));
    hop(v, INTERNET, UNKNOWN, TR("Not checked", "확인 전"));
    if (s->running && s->phase != FAILURE && s->phase != STOPPING) v->stop_label = TR("Cancel", "취소");
    if (s->phase == TUNNEL || s->phase == BROWSER) {
        duration(v->clock, sizeof v->clock, now - s->connected);
        g_snprintf(v->spoken_clock, sizeof v->spoken_clock, TR("Connected for %s", "연결 시간 %s"), v->clock);
    }
    switch (s->phase) {
    case IDLE:
        say(v, UNKNOWN, TR("Not connected", "연결 안 됨"),
            TR("Join this laptop to the zRelay Wi-Fi of your phone, then choose Connect.",
               "이 노트북을 휴대폰의 zRelay Wi-Fi에 연결한 뒤 연결을 누르세요."));
        offer(v, CONNECT, TR("Connect", "연결"));
        break;
    case SEARCH:
        if (s->lost) {
            retry_view(s, now, v);
            break;
        }
        say(v, WAITING, TR("Looking for your phone…", "휴대폰 찾는 중…"),
            TR("Stay on the phone’s Wi-Fi, even if this laptop says “No internet”.",
               "노트북에 ‘인터넷 없음’이 보여도 휴대폰 Wi-Fi 연결을 유지하세요."));
        hop(v, PHONE, WAITING, TR("Looking", "찾는 중"));
        if (now - s->since < SEARCH_PATIENCE) break;
        hop(v, PHONE, ATTENTION, TR("Not found", "찾지 못함"));
        v->hops[PHONE].cut = TRUE;
        if (s->entered) {
            say(v, ATTENTION, TR("Phone not found", "휴대폰을 찾지 못함"),
                TR("Check the code and join the phone’s Wi-Fi on this laptop. zRelay keeps looking.",
                   "코드를 확인하고 이 노트북을 휴대폰 Wi-Fi에 연결하세요. 계속 찾고 있습니다."));
            offer(v, RETRY_NOW, TR("Enter the code again", "코드 다시 입력"));  // The engine asks for it after a retry.
        } else {
            say(v, ATTENTION, TR("Phone not found", "휴대폰을 찾지 못함"),
                TR("Turn on sharing on the phone and join its Wi-Fi on this laptop. zRelay keeps looking.",
                   "휴대폰에서 공유를 켜고 이 노트북을 그 Wi-Fi에 연결하세요. 계속 찾고 있습니다."));
            v->other_phone = TRUE;
            retry_now(v);
        }
        break;
    case PAIR:
        v->entry = TRUE;
        hop(v, PHONE, WAITING, TR("Waiting for the code", "코드 기다리는 중"));
        if (s->malformed) {
            say(v, ATTENTION, TR("Check the code", "코드 확인 필요"),
                TR("The code has 12 characters, 0–9 and A–F.", "코드는 숫자와 A~F로 된 12자리입니다."));
        } else if (s->mismatched) {
            say(v, ATTENTION, TR("Check the code", "코드 확인 필요"),
                TR("The phone found on this Wi-Fi has a different code. Read it on the phone again.",
                   "이 Wi-Fi에서 찾은 휴대폰의 코드와 다릅니다. 휴대폰에서 다시 확인하세요."));
            hop(v, PHONE, ATTENTION, TR("Code does not match", "코드가 맞지 않음"));
        } else {
            say(v, WAITING, TR("Pair your phone", "휴대폰 등록"),
                TR("Enter the code that zRelay shows on the phone. You do this once.",
                   "휴대폰의 zRelay에 보이는 코드를 입력하세요. 처음 한 번만 하면 됩니다."));
        }
        offer(v, SUBMIT, TR("Pair", "등록"));
        break;
    case APPROVAL:
        hop(v, LAPTOP, GOOD, TR("On the phone’s Wi-Fi", "휴대폰 Wi-Fi 연결됨"));
        hop(v, PHONE, WAITING, TR("Waiting for approval", "승인 대기 중"));
        v->compare = *s->code != 0;
        if (v->compare) {
            say(v, WAITING, TR("Allow on your phone", "휴대폰 승인 대기 중"), s->prompt == ASKS_NOT ?
                TR("Allow it on the phone only if both values match. zRelay then connects by itself.",
                   "휴대폰에 같은 값이 보일 때만 승인하세요. 그러면 자동으로 연결됩니다.") :
                TR("Allow it on the phone only if both values match. This laptop then asks for the administrator password.",
                   "휴대폰에 같은 값이 보일 때만 승인하세요. 그다음 이 노트북이 관리자 암호를 묻습니다."));
        } else {
            // Without the values nobody can compare anything.
            say(v, ATTENTION, TR("Allow on your phone", "휴대폰 승인 대기 중"),
                TR("The code cannot be shown. Do not allow it on the phone. Retry.", "코드를 표시할 수 없습니다. 휴대폰에서 승인하지 말고 다시 시도하세요."));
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
        say(v, GOOD, TR("Connected · Browser only", "연결됨 · 브라우저만"),
            TR("Only the separate browser window uses the phone. If the phone asks, tap Allow web.",
               "따로 열린 브라우저 창만 휴대폰 인터넷을 사용합니다. 휴대폰에 요청이 보이면 웹 승인을 누르세요."));
        hop(v, LAPTOP, GOOD, TR("Separate browser window", "전용 브라우저 창"));
        hop(v, PHONE, GOOD, TR("Browser only", "브라우저만 연결됨"));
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
        say(v, WAITING, s->closing ? TR("Quitting…", "종료 중…") : TR("Disconnecting…", "연결 해제 중…"), s->closing ?
            TR("Restoring your network settings. This window then closes by itself.", "네트워크 설정을 되돌리고 있습니다. 끝나면 이 창이 닫힙니다.") :
            TR("Restoring your network settings.", "네트워크 설정을 되돌리고 있습니다."));
        hop(v, LAPTOP, WAITING, TR("Restoring settings", "설정 되돌리는 중"));
        if (status_overdue(s, now)) {
            // Nobody can retry before the engine has ended. It goes on without
            // the window too.
            const Reason *why = reason_named("cleanup");
            say(v, BROKEN, pick(why->title), TR("zRelay is still checking. If this laptop is offline without zRelay, restart it.",
                                                "아직 확인하고 있습니다. zRelay 없이도 인터넷이 안 되면 노트북을 다시 시작하세요."));
            hop(v, LAPTOP, BROKEN, pick(why->word));
            offer(v, CLOSE_WINDOW, TR("Close window", "창 닫기"));
        }
        break;
    }
    rows_view(s, v);
}
