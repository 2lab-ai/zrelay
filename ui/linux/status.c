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

// The engine and this window use one word for the phone.
static char *one_name(char *text) {
    static const char *const words[][2] = {
        {"휴대전화를", "휴대폰을"}, {"휴대전화가", "휴대폰이"}, {"휴대전화는", "휴대폰은"},
        {"휴대전화와", "휴대폰과"}, {"휴대전화로", "휴대폰으로"}, {"휴대전화", "휴대폰"}
    };
    for (gsize i = 0; i < G_N_ELEMENTS(words); i++) {
        if (!strstr(text, words[i][0])) continue;
        g_auto(GStrv) parts = g_strsplit(text, words[i][0], -1);
        g_free(text);
        text = g_strjoinv(words[i][1], parts);
    }
    return text;
}

// One bounded line without control, direction or invisible characters.
char *clean_text(const char *raw) {
    GString *out = g_string_new(NULL);
    int count = 0;
    for (const char *p = raw; *p; p = g_utf8_next_char(p)) {
        gunichar c = g_utf8_get_char(p);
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
    return one_name(g_strstrip(g_string_free(out, FALSE)));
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

// "AABB-CCDD-EEFF · 192.168.49.101". Large type shows nothing else.
static gboolean approval(const char *text, char code[15], char laptop[16]) {
    static const char separator[] = " · ";
    for (int i = 0; i < 14; i++)
        if (i % 5 == 4 ? text[i] != '-' : !g_ascii_isdigit(text[i]) && (text[i] < 'A' || text[i] > 'F')) return FALSE;
    if (!g_str_has_prefix(text + 14, separator) || !address(text + 14 + strlen(separator), laptop)) return FALSE;
    g_strlcpy(code, text, 15);
    return TRUE;
}

// Problems arrive as sentences without a name of their own. One that is not
// listed here is shown as it is.
static const struct { Problem problem; const char *en, *ko; } messages[] = {
    {BLOCKED, "The phone blocked this computer. Unblock the matching IP and try again.",
     "휴대폰에서 이 컴퓨터를 차단했습니다. 일치하는 IP를 차단 해제하고 다시 시도하세요."},
    {OUTDATED, "Update zRelay on your phone to use signed Connect approval.",
     "Connect 서명 승인을 사용하려면 휴대폰의 zRelay를 업데이트하세요."},
    {UNVERIFIED, "Could not verify Connect. If this IP has an earlier approval, block it and unblock it on the phone before retrying.",
     "Connect 승인을 확인하지 못했습니다. 이 IP에 이전 승인이 남아 있으면 휴대폰에서 차단한 뒤 차단 해제하고 다시 시도하세요."},
    {HELPER, "Network helper stopped. Check permissions and retry.",
     "네트워크 연결이 중단됐습니다. 권한을 확인한 뒤 다시 시도하세요."},
    {NO_BROWSER, "No supported browser found in its default location. See manual setup on your phone.",
     "지원하는 브라우저를 기본 설치 위치에서 찾지 못했습니다. 휴대폰의 수동 설정 안내를 확인하세요"},
    {RUNNING, "Connect is already running. Quit it first or check -autostart status.",
     "Connect가 이미 실행 중입니다. 먼저 종료하거나 -autostart status로 확인하세요."},
    {RECORD, "The paired phone record is damaged. Use -forget to clear it and pair again.",
     "저장한 휴대폰 정보가 손상됐습니다. -forget 으로 지우고 다시 연결하세요."},
    {CLEANUP, "Could not verify network cleanup.", "네트워크 설정 복구를 확인하지 못했습니다."},
};

const char *engine_message(Problem problem) {
    for (gsize i = 0; i < G_N_ELEMENTS(messages); i++)
        if (messages[i].problem == problem) return TR(messages[i].en, messages[i].ko);
    return NULL;
}

static Problem recognize(const char *message) {
    for (gsize i = 0; i < G_N_ELEMENTS(messages); i++)
        if (!strcmp(message, messages[i].en) || !strcmp(message, messages[i].ko)) return messages[i].problem;
    return OTHER;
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

static void record(Status *s, const LinkStats *row, gint64 now) {
    gint64 gap = now - s->heard;
    s->rated = s->known && gap > 0 && gap <= PATIENCE && row->down >= s->stats.down && row->up >= s->stats.up &&
               !strcmp(row->iface, s->stats.iface) && !strcmp(row->link, s->stats.link);
    if (s->rated) {
        s->down = (double)(row->down - s->stats.down) * SECOND / (double)gap;
        s->up = (double)(row->up - s->stats.up) * SECOND / (double)gap;
    }
    s->misses = row->phone_us ? 0 : s->misses + 1;
    s->stats = *row;
    s->known = TRUE;
    s->heard = now;
}

// ---- phases

void status_enter(Status *s, Phase phase, gint64 now) {
    if (phase != s->phase) s->since = now;
    s->phase = phase;
    s->malformed = s->mismatched = FALSE;
    if (phase == TUNNEL || phase == BROWSER) {
        s->worked = phase;
        s->approved = phase == TUNNEL;
        s->typed = FALSE;
        s->started = s->since = s->heard = now;
        s->known = s->rated = FALSE;
        s->misses = 0;
    }
    if (phase != RETRY && phase != FAILURE) {
        s->problem = OTHER;
        g_clear_pointer(&s->message, g_free);
    }
    if (phase == IDLE || phase == SEARCH || phase == PAIR) s->worked = IDLE;
    if (phase == IDLE || phase == PAIR) {
        s->approved = s->typed = FALSE;
        *s->code = *s->laptop = *s->phone = 0;
    }
}

void status_fail(Status *s, Phase phase, Problem problem, const char *message, gint64 now) {
    // The engine uses one sentence for everything that ends its network
    // helper. What was going on tells the two cases apart.
    if (problem == HELPER) problem = s->phase == TUNNEL ? LINK : PERMISSION;
    status_enter(s, phase, now);
    s->since = now;
    s->problem = problem;
    g_free(s->message);
    s->message = message ? clean_text(message) : NULL;
}

void status_clear(Status *s) {
    g_free(s->message);
    *s = (Status){0};
}

// The user asks for a new attempt.
void status_retry(Status *s, gint64 now) {
    status_enter(s, s->phase == TUNNEL || s->phase == LOST ? LOST : SEARCH, now);
    s->since = now;
}

gboolean status_event(Status *s, const char *line, gint64 now) {
    if (!g_str_has_prefix(line, "@zrelay\t") || !g_utf8_validate(line, -1, NULL)) return FALSE;
    g_auto(GStrv) parts = g_strsplit(line + strlen("@zrelay\t"), "\t", 2);
    if (!parts[0] || !parts[1]) return FALSE;
    const char *event = parts[0], *detail = parts[1];
    if (!strcmp(event, "fatal")) {
        g_autofree char *text = clean_text(detail);
        status_fail(s, FAILURE, recognize(text), text, now);
        return TRUE;
    }
    // While the engine ends, nothing but its last words counts.
    if (s->phase == STOPPING || s->phase == FAILURE) return FALSE;
    if (!strcmp(event, "linkstats")) {
        // A last report can arrive after the end of its tunnel.
        LinkStats row;
        if (s->phase != TUNNEL || !link_stats_parse(detail, &row)) return FALSE;
        record(s, &row, now);
    } else if (!strcmp(event, "pairing")) {
        status_enter(s, PAIR, now);
    } else if (!strcmp(event, "invalid")) {
        status_enter(s, PAIR, now);
        s->mismatched = TRUE;
    } else if (!strcmp(event, "searching")) {
        status_enter(s, SEARCH, now);
        s->since = now;
    } else if (!strcmp(event, "approval")) {
        status_enter(s, APPROVAL, now);
        s->typed = s->approved = FALSE;
        if (!approval(detail, s->code, s->laptop)) {
            *s->code = *s->laptop = 0;
            s->message = clean_text(detail);
        }
    } else if (!strcmp(event, "connecting") || !strcmp(event, "tunnel") || !strcmp(event, "browser")) {
        // Only the All apps mode asks the phone first.
        if (s->phase == APPROVAL) s->approved = TRUE;
        status_enter(s, *event == 'c' ? CONNECTING : *event == 't' ? TUNNEL : BROWSER, now);
        s->typed = FALSE;
        if (!address(detail, s->phone)) *s->phone = 0;
    } else if (!strcmp(event, "disconnected")) {
        status_enter(s, LOST, now);
        s->typed = FALSE;
    } else if (!strcmp(event, "error")) {
        g_autofree char *text = clean_text(detail);
        status_fail(s, RETRY, recognize(text), text, now);
    } else {
        return FALSE;
    }
    return TRUE;
}

// ---- words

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

static void traffic(char *out, gsize size, double down, double up, const char *per) {
    char a[24], b[24];
    amount(a, sizeof a, down, per);
    amount(b, sizeof b, up, per);
    g_snprintf(out, size, "↓ %s   ↑ %s", a, b);
}

static void hop(Hop *h, Mark mark, const char *word) {
    h->mark = mark;
    h->word = word;
}

static void say(View *v, Mark mark, const char *title, const char *sentence) {
    v->mark = mark;
    v->title = title;
    g_strlcpy(v->sentence, sentence, sizeof v->sentence);
}

static const char *again(void) {
    return TR("Check that the phone is near and still sharing. If you retry, Linux asks for the administrator password again.",
              "휴대폰이 가까이 있고 공유 중인지 확인하세요. 다시 시도하면 관리자 암호를 다시 묻습니다.");
}

static void offer(View *v, Action action, const char *label) {
    v->action = action;
    v->action_label = label;
}

static void retry(View *v) { offer(v, RETRY_NOW, TR("Retry", "다시 시도")); }

static void tunnel_view(const Status *s, gint64 now, View *v) {
    gint64 silence = now - s->heard;
    gboolean fresh = s->known && silence < PATIENCE;
    guint64 ms = MAX((s->stats.phone_us + 500) / 1000, 1);
    gboolean crowded = fresh && s->stats.active * 10 >= s->stats.limit * 9;
    Hop *phone = &v->hops[PHONE], *net = &v->hops[INTERNET];
    v->stop_label = TR("Disconnect", "연결 해제");
    hop(&v->hops[LAPTOP], GOOD, TR("All apps", "모든 앱"));
    hop(net, UNKNOWN, TR("Not known now", "지금은 알 수 없음"));
    say(v, GOOD, TR("Connected · All apps", "연결됨 · 모든 앱"),
        TR("All apps use the phone’s connection.", "모든 앱이 휴대폰 인터넷을 사용합니다."));
    if (silence >= PATIENCE) {
        hop(phone, WAITING, TR("Checking", "확인 중"));
        if (silence < LONG_SILENCE) {
            say(v, WAITING, TR("Checking the connection…", "연결 확인 중…"),
                TR("No status for a few seconds. zRelay checks this by itself.",
                   "몇 초째 연결 상태가 오지 않습니다. zRelay가 스스로 확인합니다."));
        } else {
            say(v, ATTENTION, TR("No status from the connection", "연결 상태가 오지 않음"), again());
            retry(v);
        }
        return;
    }
    if (!fresh) {
        hop(phone, WAITING, TR("Waiting for a reply", "응답 확인 중"));
        hop(net, UNKNOWN, TR("Not checked", "확인 전"));
        return;
    }
    if (s->misses > 1) {
        say(v, BROKEN, TR("Phone is not replying", "휴대폰 응답 없음"), again());
        hop(phone, BROKEN, TR("Not replying", "응답 없음"));
        retry(v);
        return;
    }
    if (s->rated) traffic(v->hops[LAPTOP].value, sizeof v->hops[LAPTOP].value, s->down, s->up, "/s");
    g_snprintf(net->value, sizeof net->value, korean ? "연결 %u개" : s->stats.active == 1 ? "%u connection" : "%u connections",
               (guint)s->stats.active);
    // The phone reports a TCP connection only after its destination accepted it.
    if (s->stats.tcp > s->stats.pending) hop(net, GOOD, TR("In use", "사용 중"));
    else hop(net, UNKNOWN, TR("Not checked", "확인 전"));
    if (s->misses) {
        hop(phone, ATTENTION, TR("Timed out", "시간 초과"));
    } else {
        gboolean slow = ms >= 200;
        hop(phone, slow ? ATTENTION : GOOD, ms >= 1000 ? TR("Very slow", "매우 느림") : slow ? TR("Slow", "느림") :
            TR("Connected", "연결됨"));
        if (ms >= 1000) g_snprintf(phone->value, sizeof phone->value, "%.1f s", (double)ms / 1000);
        else g_snprintf(phone->value, sizeof phone->value, "%u ms", (guint)ms);
        if (slow) say(v, ATTENTION, TR("Connected · Slow", "연결됨 · 느림"),
                      TR("Check the distance to the phone and its power saving.",
                         "휴대폰과의 거리와 휴대폰의 절전 설정을 확인하세요."));
    }
    if (crowded) {
        hop(net, ATTENTION, TR("Near the limit", "한도에 가까움"));
        say(v, ATTENTION, v->title, TR("Near the connection limit. Pause apps that use a lot of traffic.",
                                       "연결 수가 한도에 가깝습니다. 통신량이 많은 앱을 잠시 멈추세요."));
    }
}

static void problem_view(const Status *s, View *v) {
    Hop *laptop = &v->hops[LAPTOP], *phone = &v->hops[PHONE];
    retry(v);
    switch (s->problem) {
    case BLOCKED:
        say(v, BROKEN, TR("The phone blocked this laptop", "휴대폰이 이 노트북을 차단함"),
            TR("On the phone, tap Unblock for this laptop, then retry.", "휴대폰에서 이 노트북을 차단 해제한 뒤 다시 시도하세요."));
        hop(phone, BROKEN, TR("Blocked", "차단됨"));
        break;
    case OUTDATED:
        say(v, BROKEN, TR("The phone app needs an update", "휴대폰 앱 업데이트 필요"),
            TR("Update zRelay on the phone, then retry.", "휴대폰의 zRelay를 업데이트한 뒤 다시 시도하세요."));
        hop(phone, BROKEN, TR("Needs an update", "업데이트 필요"));
        break;
    case UNVERIFIED:
        say(v, BROKEN, TR("Approval not confirmed", "승인을 확인하지 못함"),
            TR("Retry. If it fails again, tap Block and then Unblock for this laptop on the phone.",
               "다시 시도하세요. 또 실패하면 휴대폰에서 이 노트북을 차단했다가 차단 해제하세요."));
        hop(phone, BROKEN, TR("Approval not confirmed", "승인 확인 안 됨"));
        break;
    case PERMISSION:
        say(v, BROKEN, TR("Laptop network not set up", "노트북 네트워크 설정 안 됨"),
            TR("Retry and enter the administrator password. If it fails again, turn off other VPNs.",
               "다시 시도하고 관리자 암호를 입력하세요. 또 실패하면 다른 VPN을 끄세요."));
        hop(laptop, BROKEN, TR("Not set up", "설정 안 됨"));
        if (s->approved) hop(phone, GOOD, TR("Approved", "승인됨"));
        g_strlcpy(v->rows[ROW_NEEDS], "polkit, iproute2, systemd-resolved, IPv6", sizeof v->rows[0]);
        break;
    case LINK:
        say(v, BROKEN, TR("Connection lost", "연결 끊김"), again());
        hop(phone, BROKEN, TR("Disconnected", "끊김"));
        break;
    case NO_BROWSER:
        say(v, BROKEN, TR("No supported browser", "지원하는 브라우저 없음"),
            TR("Turn on All apps on the phone, or install Chrome, Chromium or Edge.",
               "휴대폰에서 모든 앱을 켜거나 Chrome, Chromium, Edge 중 하나를 설치하세요."));
        hop(laptop, BROKEN, TR("No browser", "브라우저 없음"));
        break;
    case RUNNING:
        say(v, BROKEN, TR("Connect is already running", "Connect가 이미 실행 중"),
            TR("Quit the other zRelay window or terminal session, then retry.",
               "다른 zRelay 창이나 터미널의 Connect를 종료한 뒤 다시 시도하세요."));
        hop(laptop, BROKEN, TR("Running elsewhere", "다른 곳에서 실행 중"));
        break;
    case RECORD:
        say(v, BROKEN, TR("The saved phone cannot be read", "저장된 휴대폰을 읽지 못함"),
            TR("Pair the phone again with its code.", "휴대폰 코드를 입력해 다시 등록하세요."));
        hop(laptop, BROKEN, TR("Saved phone damaged", "저장된 정보 손상"));
        offer(v, PAIR_AGAIN, TR("Pair again", "다시 등록"));
        break;
    case CLEANUP:
        say(v, BROKEN, TR("Network settings not confirmed", "네트워크 복구 확인 안 됨"),
            TR("If this laptop has no Internet now, restart it.", "지금 이 노트북에서 인터넷이 안 되면 노트북을 재시작하세요."));
        hop(laptop, BROKEN, TR("Not confirmed", "확인 안 됨"));
        break;
    case INSTALL:
        say(v, BROKEN, TR("zRelay files are missing", "zRelay 파일 없음"),
            TR("Keep zRelay-Connect next to zrelay and allow it to run, then retry.",
               "zRelay-Connect를 zrelay와 같은 폴더에 두고 실행 권한을 확인한 뒤 다시 시도하세요."));
        hop(laptop, BROKEN, TR("Files missing", "파일 없음"));
        break;
    case CRASHED:
        say(v, BROKEN, TR("Connect stopped", "Connect가 멈춤"),
            TR("It ended by itself. Retry to connect again.", "스스로 종료됐습니다. 다시 시도하면 새로 연결합니다."));
        hop(laptop, BROKEN, TR("Stopped", "멈춤"));
        break;
    default:
        say(v, BROKEN, TR("Connection issue", "연결 문제"),
            s->message && *s->message ? s->message : TR("Retry to connect again.", "다시 시도하세요."));
        return;
    }
    if (s->message) g_strlcpy(v->rows[ROW_MESSAGE], s->message, sizeof v->rows[0]);
}

static void rows_view(const Status *s, View *v) {
    const LinkStats *row = &s->stats;
    gsize size = sizeof v->rows[0];
    g_strlcpy(v->rows[ROW_PHONE], s->phone, size);
    if (s->phase != APPROVAL) {
        g_strlcpy(v->rows[ROW_LAPTOP], s->laptop, size);
        g_strlcpy(v->rows[ROW_CODE], s->code, size);
    } else if (s->message) {
        g_strlcpy(v->rows[ROW_MESSAGE], s->message, size);
    }
    if (s->phase != TUNNEL || !s->known) return;
    g_snprintf(v->rows[ROW_IFACE], size, "%s%s%s", row->iface, *row->iface && *row->link ? " → " : "", row->link);
    if (row->mux) g_snprintf(v->rows[ROW_TRANSPORT], size, TR("Multiplexed · %u Wi-Fi links", "다중화 · Wi-Fi 연결 %u개"), (guint)row->lanes);
    else g_strlcpy(v->rows[ROW_TRANSPORT], TR("Separate streams", "개별 연결"), size);
    g_snprintf(v->rows[ROW_FLOWS], size, "%u / %u · TCP %u · UDP %u", (guint)row->active, (guint)row->limit,
               (guint)row->tcp, (guint)row->udp);
    g_snprintf(v->rows[ROW_OPENING], size, TR("Opening %u · DNS %u · Delayed %" G_GUINT64_FORMAT, "대기 %u · DNS %u · 지연 누적 %" G_GUINT64_FORMAT "회"),
               (guint)row->pending, (guint)row->dns, row->busy);
    traffic(v->rows[ROW_TOTAL], size, (double)row->down, (double)row->up, "");
}

void status_view(const Status *s, gint64 now, View *v) {
    Hop *laptop = &v->hops[LAPTOP], *phone = &v->hops[PHONE];
    gboolean late = now - s->since >= NOT_FOUND;
    memset(v, 0, sizeof *v);
    hop(laptop, UNKNOWN, TR("Not connected", "연결 안 됨"));
    hop(phone, UNKNOWN, TR("Not connected", "연결 안 됨"));
    hop(&v->hops[INTERNET], UNKNOWN, TR("Not checked", "확인 전"));
    if (s->running && s->phase != FAILURE && s->phase != STOPPING) v->stop_label = TR("Cancel", "취소");
    switch (s->phase) {
    case IDLE:
        say(v, UNKNOWN, TR("Not connected", "연결 안 됨"),
            TR("Turn on sharing on your phone and join its Wi-Fi with this laptop.",
               "휴대폰에서 공유를 켜고 이 노트북을 그 Wi-Fi에 연결하세요."));
        offer(v, CONNECT, TR("Connect", "연결"));
        break;
    case SEARCH:
        hop(phone, WAITING, TR("Looking", "찾는 중"));
        say(v, WAITING, TR("Looking for your phone…", "휴대폰 찾는 중…"),
            TR("Stay on the phone’s Wi-Fi, even if it says “No internet”.",
               "‘인터넷 없음’이 떠도 휴대폰 Wi-Fi에 그대로 두세요."));
        if (!late) break;
        hop(phone, BROKEN, TR("Not found · still looking", "찾지 못함 · 계속 찾는 중"));
        say(v, ATTENTION, TR("Phone not found", "휴대폰을 찾지 못함"),
            TR("Check that sharing is on and that this laptop is on the phone’s Wi-Fi.",
               "휴대폰의 공유가 켜져 있고 이 노트북이 그 Wi-Fi에 연결됐는지 확인하세요."));
        v->other_phone = !s->typed;
        retry(v);
        break;
    case PAIR:
        hop(phone, WAITING, TR("Needs its code", "코드 입력 필요"));
        say(v, s->malformed || s->mismatched ? ATTENTION : WAITING, TR("Pair your phone", "휴대폰 등록"),
            s->malformed ? TR("The phone code has 12 characters, 0–9 and A–F.", "휴대폰 코드는 숫자와 A~F로 된 12자리입니다.") :
            s->mismatched ? TR("No phone on this Wi-Fi has that code. Check it on the phone.",
                               "이 Wi-Fi에 그 코드를 쓰는 휴대폰이 없습니다. 휴대폰에서 코드를 확인하세요.") :
            TR("Enter the phone code that zRelay shows on your phone. You do this once.",
               "휴대폰의 zRelay에 표시된 휴대폰 코드를 입력하세요. 처음 한 번만 필요합니다."));
        v->entry = TRUE;
        offer(v, SUBMIT, TR("Pair", "등록"));
        break;
    case APPROVAL:
        hop(phone, WAITING, TR("Waiting for approval", "승인 대기 중"));
        v->compare = *s->code != 0;
        say(v, WAITING, TR("Approve on your phone", "휴대폰 승인 대기 중"),
            v->compare ? TR("Allow it on the phone only if both values match. Linux then asks for the administrator password.",
                            "휴대폰에 같은 값이 보일 때만 승인하세요. 그다음 이 노트북이 관리자 암호를 묻습니다.") :
            TR("Open zRelay on the phone to see the request.", "휴대폰에서 zRelay를 열어 요청을 확인하세요."));
        break;
    case CONNECTING:
        hop(laptop, WAITING, s->approved ? TR("Waiting for the password", "암호 입력 대기 중") : TR("Setting up", "설정 중"));
        if (s->approved) hop(phone, GOOD, TR("Approved", "승인됨"));
        else hop(phone, WAITING, TR("Connecting", "연결 중"));
        say(v, WAITING, TR("Connecting…", "연결 중…"),
            s->approved ? TR("Enter the administrator password in the system window. Linux asks each time you connect.",
                             "시스템 창에 관리자 암호를 입력하세요. 연결할 때마다 다시 묻습니다.") :
            TR("If Linux asks for the administrator password, enter it in the system window. It asks each time you connect.",
               "관리자 암호를 물으면 시스템 창에 입력하세요. 연결할 때마다 다시 묻습니다."));
        break;
    case TUNNEL:
        tunnel_view(s, now, v);
        break;
    case BROWSER:
        hop(laptop, GOOD, TR("Browser only", "브라우저만"));
        hop(phone, GOOD, TR("Connected", "연결됨"));
        say(v, GOOD, TR("Browser proxy ready", "브라우저 프록시 준비됨"),
            TR("Only the new browser window uses the phone. If the phone shows a request, allow it there.",
               "새로 열린 브라우저 창만 휴대폰 인터넷을 씁니다. 휴대폰에 요청이 보이면 승인하세요."));
        v->stop_label = TR("Disconnect", "연결 해제");
        break;
    case LOST:
        phone->cut = TRUE;
        if (s->worked == IDLE) {
            hop(phone, WAITING, TR("Trying again", "다시 시도 중"));
            say(v, WAITING, TR("Trying again…", "다시 시도 중…"),
                TR("The phone did not answer. zRelay tries again by itself.", "휴대폰이 응답하지 않았습니다. 자동으로 다시 시도합니다."));
        } else {
            hop(phone, WAITING, TR("Reconnecting", "다시 연결 중"));
            say(v, WAITING, TR("Reconnecting…", "다시 연결 중…"), s->worked == BROWSER ?
                TR("When the phone is back, a new browser window opens.", "휴대폰이 돌아오면 브라우저 창이 새로 열립니다.") :
                TR("When the phone is back, Linux asks for the administrator password again.",
                   "휴대폰이 돌아오면 관리자 암호를 다시 묻습니다."));
        }
        if (!late) break;
        g_strlcat(v->sentence, TR(" Check sharing and Wi-Fi on the phone.", " 휴대폰의 공유와 Wi-Fi를 확인하세요."), sizeof v->sentence);
        retry(v);
        break;
    case RETRY:
    case FAILURE:
        problem_view(s, v);
        if (s->phase == FAILURE && s->running) offer(v, NO_ACTION, NULL);  // It is still on its way out.
        break;
    case STOPPING:
        hop(laptop, WAITING, TR("Restoring", "되돌리는 중"));
        say(v, WAITING, s->closing ? TR("Quitting…", "종료 중…") : TR("Disconnecting…", "연결 해제 중…"), s->closing ?
            TR("Restoring your network settings. This window then closes by itself.", "네트워크 설정을 되돌리고 있습니다. 끝나면 이 창이 닫힙니다.") :
            TR("Restoring your network settings.", "네트워크 설정을 되돌리고 있습니다."));
        break;
    }
    if (s->phase == TUNNEL || s->phase == BROWSER) {
        guint total = (guint)(MAX(now - s->started, 0) / SECOND);
        if (total >= 3600) g_snprintf(v->elapsed, sizeof v->elapsed, "%u:%02u:%02u", total / 3600, total / 60 % 60, total % 60);
        else g_snprintf(v->elapsed, sizeof v->elapsed, "%u:%02u", total / 60, total % 60);
    }
    rows_view(s, v);
}
