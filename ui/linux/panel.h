// The one window. It places the values of a View and decides nothing.
#pragma once
#include <gtk/gtk.h>
#include "status.h"

typedef struct {
    GtkWidget *window, *header, *scroll, *body, *actions;
    GtkWidget *state, *badge, *title, *elapsed, *sentence;
    GtkWidget *compare, *code_name, *code, *ip_name, *ip;
    GtkWidget *pair, *entry_name, *entry;
    GtkWidget *path, *names[HOPS], *marks[HOPS], *words[HOPS], *values[HOPS];
    GtkWidget *details, *facts, *fact_names[ROWS], *fact_values[ROWS];
    GtkWidget *other, *stop, *action;
    View view;
    int buttons; // height of the row with buttons in it
    int limit;   // height to stay within instead of that of the screen, for checks
} Panel;
extern Panel panel;

void panel_build(GtkApplication *application, const char *logo);
void panel_show(const Status *status, const View *view);
