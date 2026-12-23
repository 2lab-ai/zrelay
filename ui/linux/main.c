// GTK stays unprivileged. The paired Connect process owns discovery and cleanup.
#include <glib-unix.h>
#include <gtk/gtk.h>
#include <signal.h>
#include <string.h>
#include "checks.h"
#include "panel.h"

static struct {
    GSubprocess *child;
    char *helper;
    Status status;
    Lines lines;
    char buffer[4096];
    gboolean stopping;
    guint timer;
} app;

static void start(void);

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

static void refresh(void) {
    View view;
    status_view(&app.status, g_get_monotonic_time(), &view);
    panel_show(&app.status, &view);
}

static gboolean tick(gpointer unused) {
    (void)unused;
    refresh();
    return G_SOURCE_CONTINUE;
}

static void event(const char *line, gpointer unused) {
    (void)unused;
    if (app.stopping && !g_str_has_prefix(line, "@zrelay\tfatal\t")) return;
    status_event(&app.status, line, g_get_monotonic_time());
}

static void exited(GObject *child, GAsyncResult *result, gpointer unused) {
    (void)unused;
    gboolean ok = g_subprocess_wait_check_finish(G_SUBPROCESS(child), result, NULL);
    gboolean stopping = app.stopping, closing = app.status.closing;
    g_clear_object(&app.child);
    if (app.timer) g_source_remove(app.timer);
    app.timer = 0;
    app.status.running = app.stopping = app.status.closing = FALSE;
    // Keep the engine's own reason, including cleanup errors on exit.
    if (app.status.phase != FAILURE) {
        if (stopping && ok && closing) {
            gtk_widget_destroy(panel.window);
            return;
        }
        gint64 now = g_get_monotonic_time();
        if (stopping && ok) status_enter(&app.status, IDLE, now);
        else status_fail(&app.status, FAILURE, stopping ? CLEANUP : CRASHED, NULL, now);
    }
    refresh();
}

static void read_output(GObject *source, GAsyncResult *result, gpointer unused) {
    (void)unused;
    gssize size = g_input_stream_read_finish(G_INPUT_STREAM(source), result, NULL);
    if (size <= 0) {
        // Drain stdout before reaping the child so the last diagnostic always wins.
        g_subprocess_wait_check_async(app.child, NULL, exited, NULL);
        return;
    }
    lines_feed(&app.lines, app.buffer, (gsize)size, event, NULL);
    refresh();
    g_input_stream_read_async(G_INPUT_STREAM(source), app.buffer, sizeof app.buffer, G_PRIORITY_DEFAULT, NULL, read_output, NULL);
}

static void start(void) {
    if (app.child) return;
    gint64 now = g_get_monotonic_time();
    if (app.helper)
        app.child = g_subprocess_new(G_SUBPROCESS_FLAGS_STDIN_PIPE | G_SUBPROCESS_FLAGS_STDOUT_PIPE,
                                     NULL, app.helper, "-ui", "-lang", korean ? "ko" : "en", NULL);
    if (!app.child) {
        status_fail(&app.status, FAILURE, INSTALL, NULL, now);
        refresh();
        return;
    }
    app.lines.used = 0;
    app.lines.skip = FALSE;
    status_clear(&app.status);
    app.status.running = TRUE;
    status_retry(&app.status, now);
    // Time alone changes what is known, for example without new statistics.
    app.timer = g_timeout_add_seconds(1, tick, NULL);
    refresh();
    g_input_stream_read_async(g_subprocess_get_stdout_pipe(app.child), app.buffer, sizeof app.buffer,
                              G_PRIORITY_DEFAULT, NULL, read_output, NULL);
}

static void send_command(const char *command) {
    GOutputStream *in = g_subprocess_get_stdin_pipe(app.child);
    g_autofree char *line = g_strconcat(command, "\n", NULL);
    if (!g_output_stream_write_all(in, line, strlen(line), NULL, NULL, NULL))
        g_output_stream_close(in, NULL, NULL);
}

static void stop(void) {
    if (!app.child || app.stopping) return;
    app.stopping = TRUE;
    if (app.status.phase != FAILURE) status_enter(&app.status, STOPPING, g_get_monotonic_time());
    refresh();
    send_command("q");
    g_output_stream_close(g_subprocess_get_stdin_pipe(app.child), NULL, NULL);
}

static void submit(void) {
    char code[13];
    gint64 now = g_get_monotonic_time();
    if (!pairing_code(gtk_entry_get_text(GTK_ENTRY(panel.entry)), code)) {
        status_enter(&app.status, PAIR, now);
        app.status.malformed = TRUE;
    } else {
        app.status.typed = TRUE;
        status_retry(&app.status, now);
        send_command(code);
    }
    refresh();
}

static void forgotten(GObject *child, GAsyncResult *result, gpointer unused) {
    (void)unused;
    g_subprocess_wait_finish(G_SUBPROCESS(child), result, NULL);
    g_object_unref(child);
    start();
}

// The engine cannot start with a damaged record, so clear it first.
static void pair_again(void) {
    GSubprocess *child = app.helper ? g_subprocess_new(G_SUBPROCESS_FLAGS_STDOUT_SILENCE, NULL, app.helper, "-forget", NULL) : NULL;
    if (!child) {
        start();
        return;
    }
    status_retry(&app.status, g_get_monotonic_time());
    refresh();
    g_subprocess_wait_async(child, NULL, forgotten, NULL);
}

static void act(GtkWidget *widget, gpointer unused) {
    (void)widget;
    (void)unused;
    if (app.stopping) return;
    switch (panel.view.action) {
    case CONNECT:
        start();
        break;
    case PAIR_AGAIN:
        pair_again();
        break;
    case SUBMIT:
        submit();
        break;
    case RETRY_NOW:
        if (!app.child) {
            start();
        } else if (app.status.typed) {
            submit();  // The phone was not there yet. Its code is still in the entry.
        } else {
            status_retry(&app.status, g_get_monotonic_time());
            refresh();
            send_command("r");
        }
        break;
    default:
        break;
    }
}

static void other_phone(GtkWidget *widget, gpointer unused) {
    (void)widget;
    (void)unused;
    if (app.child && !app.stopping) send_command("pair");
}

static void request_stop(GtkWidget *widget, gpointer unused) {
    (void)widget;
    (void)unused;
    stop();
}

static gboolean request_close(GtkWidget *window, GdkEvent *ev, gpointer unused) {
    (void)window;
    (void)ev;
    (void)unused;
    if (!app.child) return FALSE;
    app.status.closing = TRUE;
    stop();
    refresh();
    return TRUE;
}

static gboolean quit_signal(gpointer window) {
    gtk_window_close(GTK_WINDOW(window));
    return G_SOURCE_CONTINUE;
}

static void quit(GSimpleAction *action, GVariant *value, gpointer unused) {
    (void)action;
    (void)value;
    (void)unused;
    gtk_window_close(GTK_WINDOW(panel.window));
}

static void activate(GtkApplication *application, gpointer unused) {
    (void)unused;
    GtkWindow *existing = gtk_application_get_active_window(application);
    if (existing) {
        gtk_window_present(existing);
        return;
    }
    g_autofree char *logo = sibling("zrelay.svg");
    app.helper = sibling("zRelay-Connect");
    panel_build(application, logo);
    g_signal_connect(panel.action, "clicked", G_CALLBACK(act), NULL);
    g_signal_connect(panel.entry, "activate", G_CALLBACK(act), NULL);
    g_signal_connect(panel.stop, "clicked", G_CALLBACK(request_stop), NULL);
    g_signal_connect(panel.other, "clicked", G_CALLBACK(other_phone), NULL);
    g_signal_connect(panel.window, "delete-event", G_CALLBACK(request_close), NULL);
    g_autoptr(GSimpleAction) leave = g_simple_action_new("quit", NULL);
    g_signal_connect(leave, "activate", G_CALLBACK(quit), NULL);
    g_action_map_add_action(G_ACTION_MAP(application), G_ACTION(leave));
    gtk_application_set_accels_for_action(application, "app.quit", (const char *[]){"<Primary>q", "<Primary>w", NULL});
    g_unix_signal_add(SIGINT, quit_signal, panel.window);
    g_unix_signal_add(SIGTERM, quit_signal, panel.window);
    refresh();
    gtk_widget_show(panel.window);
}

int main(int argc, char **argv) {
    if (argc == 2 && !strcmp(argv[1], "--check-installation")) return check_installation();
    signal(SIGPIPE, SIG_IGN);
    g_set_application_name("zRelay");
    const char *lang = g_get_language_names()[0];
    korean = !strncmp(lang, "ko", 2) && strchr("_@.-", lang[2]);
    if (argc == 2 && !strcmp(argv[1], "--self-test")) return self_test();
#ifdef ZRELAY_RENDER
    if (argc == 3 && !strcmp(argv[1], "--render")) return render_states(argv[2]);
#endif
    g_autoptr(GtkApplication) application = gtk_application_new("ai.twolab.zrelay", 0);
    g_signal_connect(application, "activate", G_CALLBACK(activate), NULL);
    int result = g_application_run(G_APPLICATION(application), argc, argv);
    if (app.timer) g_source_remove(app.timer);
    g_clear_object(&app.child);
    status_clear(&app.status);
    g_free(app.helper);
    return result;
}
