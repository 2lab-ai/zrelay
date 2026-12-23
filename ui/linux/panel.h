// The one window. It places the values of a View and decides nothing.
#pragma once
#include <gtk/gtk.h>
#include "status.h"

typedef struct {
    GtkWidget *window;
    GtkWidget *state, *badge, *title, *reading;
    GtkWidget *compare, *code, *ip;
    GtkWidget *pair, *entry;
    GtkWidget *path, *word, *sentence;
    GtkWidget *details, *facts, *fact_names[2], *fact_values[2];
    GtkWidget *other, *stop, *action;
    View view;
} Panel;
extern Panel panel;

void panel_build(GtkApplication *application, const char *logo);
void panel_show(const Status *status, const View *view);
