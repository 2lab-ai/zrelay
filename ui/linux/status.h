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

typedef enum { UNKNOWN, WAITING, GOOD, ATTENTION, BROKEN } Mark;
enum { LAPTOP, PHONE, INTERNET, HOPS };
typedef enum { NO_ACTION, CONNECT, SUBMIT, RETRY_NOW, PAIR_AGAIN, QUIT } Action;
typedef enum { NO_DETAILS,
               THIS_LAPTOP,  // what finds this laptop among the devices on the phone
               NEEDED        // what this laptop needs for a connection
} Details;

// Explains what the engine said: the place, what happened and what helps.
typedef struct {
    const char *name;       // for checks
    Words engine[3];        // the engine sends a sentence without a code
    int hop;
    Words word;             // for a loss, at the hop
    Words title, note;      // a person has to change something
    Action action;
    gboolean retried;       // the engine tries again without the action too
    Words late;             // what helps if a loss lasts
    // Only a helper that has the administrator's permission leads to this. An
    // error that is not retried means that this helper is gone. So does one
    // without a title, which is otherwise a loss.
    gboolean helper;
    Details details;
} Reason;
extern const Reason reasons[];
extern const guint reason_count;
const Reason *reason_named(const char *name);
const Reason *reason_for(const char *sentence);

typedef struct {
    guint64 phone_us, active, pending, limit, down, tcp;
} LinkStats;

// All times are of one clock that never shows 0. There, 0 means never.
typedef struct {
    Phase phase;
    gint64 since;                           // start of the phase
    char *message;                          // of the engine, one clean line
    const Reason *reason;                   // of the message, if it is a known one
    char code[15], laptop[16];              // checked before display
    gboolean running;                       // the engine is alive
    gboolean closing;                       // the window goes with the engine
    gboolean malformed, mismatched;         // a pairing code was refused here, by the engine
    gboolean entered;                       // looking for the phone of a code just entered
    Prompt prompt;
    gint64 connected;                       // a connection works since then
    gboolean lost;                          // one that worked has ended, and none has since
    gint64 failing;                         // the engine tries in vain since then
    LinkStats stats;
    gint64 heard, traffic;                  // last statistics, data
    guint misses;
} Status;

typedef struct {
    Mark mark;
    const char *title;
    char sentence[1024];                    // empty if nobody has to do anything
    char reading[16];                       // response time of the phone, empty without one
    gboolean compare, entry, path;
    Mark hops[HOPS];
    const char *word;                       // at the broken hop, on screen unless the title says it
    Action action;
    const char *action_label, *stop_label;  // NULL hides the button
    gboolean other_phone;
    Details details;
} View;

#define SECOND G_GINT64_CONSTANT(1000000)
// The engine sends no event for a phone that it cannot find, and it says a
// reason once.
#define SEARCH_PATIENCE (15 * SECOND)
#define RETRY_PATIENCE (20 * SECOND)
#define STATS_PATIENCE (9 * SECOND)     // three reports fit into this time
#define TRAFFIC_PATIENCE (30 * SECOND)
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
