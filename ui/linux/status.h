// What the engine reported and what the window says about it. No widgets.
#pragma once
#include <glib.h>

extern gboolean korean;
#define TR(en, ko) (korean ? (ko) : (en))

typedef enum { IDLE, SEARCH, PAIR, APPROVAL, CONNECTING, TUNNEL, BROWSER,
               LOST, RETRY, FAILURE, STOPPING } Phase;

// Why a connection cannot go on. The engine names only some of these.
typedef enum { OTHER, BLOCKED, OUTDATED, UNVERIFIED, HELPER, PERMISSION, LINK, NO_BROWSER,
               RUNNING, RECORD, CLEANUP, INSTALL, CRASHED } Problem;

// A symbol and a word always carry the state of a hop. Color repeats it.
typedef enum { UNKNOWN, WAITING, GOOD, ATTENTION, BROKEN } Mark;

typedef struct {
    guint64 phone_us, active, pending, dns, limit, busy, lanes, up, down, tcp, udp;
    gboolean mux;
    char iface[16], link[16];
} LinkStats;

typedef struct {
    Phase phase;
    Problem problem;
    char *message;                          // of the engine, one clean line
    char code[15], laptop[16], phone[16];   // to compare, checked before display
    gboolean running;                       // the engine is alive
    gboolean closing;                       // the window goes with the engine
    gboolean typed;                         // a pairing code waits for its phone
    gboolean malformed, mismatched;         // that code was refused
    gboolean approved;                      // the phone said yes, the system asks next
    Phase worked;                           // TUNNEL or BROWSER once one was up
    gint64 since, started;                  // the phase, the connection
    LinkStats stats;
    gboolean known;                         // stats describe the running tunnel
    gint64 heard;
    guint misses;
    gboolean rated;
    double down, up;                        // bytes per second
} Status;

typedef struct {
    Mark mark;
    gboolean cut;                           // the way into this hop is interrupted
    const char *word;
    char value[64];
} Hop;

typedef enum { NO_ACTION, CONNECT, SUBMIT, RETRY_NOW, PAIR_AGAIN } Action;
enum { LAPTOP, PHONE, INTERNET, HOPS };
enum { ROW_PHONE, ROW_LAPTOP, ROW_CODE, ROW_IFACE, ROW_TRANSPORT, ROW_FLOWS, ROW_OPENING,
       ROW_TOTAL, ROW_NEEDS, ROW_MESSAGE, ROWS };

typedef struct {
    Mark mark;
    const char *title;
    char elapsed[24];
    char sentence[1200];
    gboolean compare, entry;
    Hop hops[HOPS];
    Action action;
    const char *action_label, *stop_label;  // NULL hides the button
    gboolean other_phone;
    char rows[ROWS][1024];                  // empty hides the row
} View;

#define SECOND G_GINT64_CONSTANT(1000000)
#define PATIENCE (9 * SECOND)       // three phone checks fit into this time
#define LONG_SILENCE (30 * SECOND)
#define NOT_FOUND (15 * SECOND)
#define LINE_MOST 4096
#define TEXT_MOST 240               // characters of one engine message

// Splits the engine's output. A line that is too long disappears completely,
// so that its rest cannot be mistaken for an event.
typedef struct { char text[LINE_MOST + 1]; gsize used; gboolean skip; } Lines;
void lines_feed(Lines *lines, const char *data, gsize size, void (*line)(const char *text, gpointer), gpointer user);

gboolean link_stats_parse(const char *json, LinkStats *out);
gboolean pairing_code(const char *text, char code[13]);
char *clean_text(const char *raw);

// Returns whether the line was an event for this moment.
gboolean status_event(Status *s, const char *line, gint64 now);
void status_enter(Status *s, Phase phase, gint64 now);
void status_fail(Status *s, Phase phase, Problem problem, const char *message, gint64 now);
void status_retry(Status *s, gint64 now);
void status_clear(Status *s);
void status_view(const Status *s, gint64 now, View *v);
const char *engine_message(Problem problem);  // as the engine writes it, or NULL
