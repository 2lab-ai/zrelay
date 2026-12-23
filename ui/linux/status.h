// What the engine reported and what the window says about it. No widgets.
#pragma once
#include <glib.h>

extern gboolean korean;
#define TR(en, ko) (korean ? (ko) : (en))

typedef struct { const char *en, *ko; } Words;

typedef enum { IDLE, SEARCH, PAIR, APPROVAL, CONNECTING, TUNNEL, BROWSER,
               LOST,      // the engine tries again by itself
               TROUBLE,   // an error, the engine still runs
               FAILURE,   // the engine has ended or is about to
               STOPPING } Phase;

// Whether Linux asks for the administrator password on the way to a connection.
typedef enum { ASKS_MAYBE,   // the phone may share with a browser only
               ASKS, ASKS_NOT } Prompt;

// A symbol and a word always carry the state of a hop. Color repeats it.
typedef enum { UNKNOWN, WAITING, GOOD, ATTENTION, BROKEN } Mark;
enum { LAPTOP, PHONE, INTERNET, HOPS };
typedef enum { NO_ACTION, CONNECT, SUBMIT, RETRY_NOW, PAIR_AGAIN, CLOSE_WINDOW } Action;

// Explains what the engine said: the place, what happened and what helps.
typedef struct {
    const char *name;       // for checks
    Words engine[3];        // the engine sends a sentence without a code
    int hop;
    Words word;             // the state of the hop
    Words title, note;      // a person has to change something
    Action action;
    gboolean retried;       // the engine tries again without the action too
    Words again, late;      // nothing to do yet, and the same after a while
    // Only a helper that has the administrator's permission leads to this. An
    // error that is not retried means that this helper is gone. So does an
    // error that has words for again.
    gboolean helper;
    gboolean needs;         // something may be missing on this laptop
} Reason;
extern const Reason reasons[];
extern const guint reason_count;
const Reason *reason_named(const char *name);
const Reason *reason_for(const char *sentence);

typedef struct {
    guint64 phone_us, active, pending, dns, limit, busy, lanes, up, down, tcp, udp;
    gboolean mux;
    char iface[16], link[16];
} LinkStats;

// All times are of one clock that never shows 0. There, 0 means never.
typedef struct {
    Phase phase;
    gint64 since;                           // start of the phase
    char *message;                          // of the engine, one clean line
    const Reason *reason;                   // of the message, if it is a known one
    char code[15], laptop[16], phone[16];   // checked before display
    gboolean running;                       // the engine is alive
    gboolean closing;                       // the window goes with the engine
    gboolean malformed, mismatched;         // a pairing code was refused here, by the engine
    gboolean entered;                       // looking for the phone of a code just entered
    gboolean browser;                       // the last connection was browser-only
    Prompt prompt;
    gint64 connected;                       // a connection works since then
    gint64 lost;                            // one that worked ended then, and none has since
    gint64 failing;                         // the engine tries in vain since then
    LinkStats stats;
    gint64 heard, replied, traffic;         // last statistics, answer of the phone, data
    guint misses;
    gboolean rated;
    double down, up;                        // bytes per second
} Status;

typedef struct {
    Mark mark;
    gboolean cut;                           // the way into this hop is interrupted
    char word[96], value[64];
} Hop;

enum { ROW_PHONE, ROW_LAPTOP, ROW_CODE, ROW_IFACE, ROW_TRANSPORT, ROW_FLOWS, ROW_OPENING,
       ROW_TOTAL, ROW_NEEDS, ROW_MESSAGE, ROWS };

typedef struct {
    Mark mark;
    const char *title;
    char clock[48], spoken_clock[64];       // since the start or the loss of a connection
    char sentence[1200];
    gboolean compare, entry;
    Hop hops[HOPS];
    Action action;
    const char *action_label, *stop_label;  // NULL hides the button
    gboolean other_phone;
    char rows[ROWS][1024];                  // empty hides the row
} View;

#define SECOND G_GINT64_CONSTANT(1000000)
// The engine sends no event for a phone that it cannot find, and it says a
// reason once.
#define SEARCH_PATIENCE (15 * SECOND)
#define RETRY_PATIENCE (20 * SECOND)
#define STATS_PATIENCE (9 * SECOND)     // three reports fit into this time
#define TRAFFIC_PATIENCE (30 * SECOND)
#define PROMPT_PATIENCE (10 * SECOND)
// The engine needs up to 20 seconds to end a tunnel and as many for its helper.
#define QUIT_PATIENCE (45 * SECOND)
#define LINE_MOST 4096
#define TEXT_MOST 240                   // characters of one engine message

// Splits the engine's output. A line that is too long disappears completely,
// so that its rest cannot be mistaken for an event.
typedef struct { char text[LINE_MOST + 1]; gsize used; gboolean skip; } Lines;
void lines_feed(Lines *lines, const char *data, gsize size, void (*line)(const char *text, gpointer), gpointer user);

gboolean link_stats_parse(const char *json, LinkStats *out);
gboolean pairing_code(const char *text, char code[13]);
char *clean_text(const char *raw);

void status_clear(Status *s);
void status_begin(Status *s, gint64 now);               // the engine starts
gboolean status_event(Status *s, const char *line, gint64 now);  // whether the line was an event for this moment
void status_code(Status *s, gboolean valid, gint64 now);  // the user entered a code
void status_retry(Status *s, gint64 now);
void status_stop(Status *s, gint64 now);
void status_missing(Status *s, gint64 now);             // the engine did not start
gboolean status_overdue(const Status *s, gint64 now);    // it should have ended long ago
gboolean status_end(Status *s, gboolean ok, gint64 now);  // it is gone. Returns whether the window goes too.
void status_view(const Status *s, gint64 now, View *v);
