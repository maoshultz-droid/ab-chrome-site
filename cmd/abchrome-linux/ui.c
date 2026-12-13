//go:build linux && cgo && gtk

#include "ui.h"
#include <gtk/gtk.h>
#include <libayatana-appindicator/app-indicator.h>

extern void action(int);
static GtkApplication *app;
static AppIndicator *indicator;
static GtkWidget *window, *status, *notice, *buttons[3], *items[3], *summary, *latency, *latency_item;
static GtkWidget *checks[13], *hours;
static GtkTextBuffer *buffers[2];
static int russian, background, smoke;
#define TR(en,ru) (russian ? (ru) : (en))

static void clicked(GtkWidget *widget, gpointer data) {
    action(GPOINTER_TO_INT(data));
}
static void present(void) {
    gtk_widget_show_all(window);
    gtk_window_present(GTK_WINDOW(window));
}
static GtkWidget *box(GtkOrientation orientation, int gap) {
    return gtk_box_new(orientation, gap);
}
static void add(GtkWidget *parent, GtkWidget *child, gboolean expand) {
    gtk_box_pack_start(GTK_BOX(parent), child, expand, TRUE, 0);
}
static GtkWidget *button(GtkWidget *parent, const char *label, int id) {
    GtkWidget *b = gtk_button_new_with_label(label);
    g_signal_connect(b, "clicked", G_CALLBACK(clicked), GINT_TO_POINTER(id));
    add(parent, b, FALSE);
    return b;
}
static GtkWidget *menu_item(GtkWidget *menu, const char *label, int id) {
    GtkWidget *w = gtk_menu_item_new_with_label(label);
    gtk_menu_shell_append(GTK_MENU_SHELL(menu), w);
    if (id >= 0)
        g_signal_connect(w, "activate", G_CALLBACK(clicked), GINT_TO_POINTER(id));
    return w;
}
static GtkWidget *page(GtkWidget *book, const char *title) {
    GtkWidget *p = box(GTK_ORIENTATION_VERTICAL, 9);
    gtk_container_set_border_width(GTK_CONTAINER(p), 14);
    gtk_notebook_append_page(GTK_NOTEBOOK(book), p, gtk_label_new(title));
    return p;
}
static gboolean drain(gpointer unused) {
    action(DRAIN);
    return G_SOURCE_REMOVE;
}
void wake_ui(void) { g_idle_add(drain, NULL); }
void finish(void) { g_application_quit(G_APPLICATION(app)); }
void message(const char *text) { gtk_label_set_text(GTK_LABEL(notice), text); }
void check_set(int i, int v) { gtk_toggle_button_set_active(GTK_TOGGLE_BUTTON(checks[i]), v); }
int check_get(int i) { return gtk_toggle_button_get_active(GTK_TOGGLE_BUTTON(checks[i])); }
void interval_set(int h) { gtk_spin_button_set_value(GTK_SPIN_BUTTON(hours), h); }
int interval_get(void) {
    gtk_spin_button_update(GTK_SPIN_BUTTON(hours));
    return gtk_spin_button_get_value_as_int(GTK_SPIN_BUTTON(hours));
}
void text_set(int i, const char *text) { gtk_text_buffer_set_text(buffers[i], text, -1); }
char *text_get(int i) {
    GtkTextIter start, end;
    gtk_text_buffer_get_bounds(buffers[i], &start, &end);
    return gtk_text_buffer_get_text(buffers[i], &start, &end, FALSE);
}
void text_free(char *text) { g_free(text); }

void status_line(const char *text, const char *median, const char *details, int running, int pause, int update) {
    gtk_label_set_text(GTK_LABEL(status), text);
    gtk_label_set_text(GTK_LABEL(latency), details);
    gtk_menu_item_set_label(GTK_MENU_ITEM(latency_item), median);
    gtk_menu_item_set_label(GTK_MENU_ITEM(summary), text);
    const char *labels[] = {
        running ? TR("Stop Chrome","Остановить Chrome") : TR("Start Chrome","Запустить Chrome"),
        pause == 2 ? TR("Resume","Продолжить") : TR("Pause","Пауза"),
        TR("Update lists","Обновить списки")
    };
    int enabled[] = {running != 2, pause != 0, update};
    for (int i=0; i<3; i++) {
        gtk_button_set_label(GTK_BUTTON(buttons[i]), labels[i]);
        gtk_menu_item_set_label(GTK_MENU_ITEM(items[i]), labels[i]);
        gtk_widget_set_sensitive(buttons[i], enabled[i]);
        gtk_widget_set_sensitive(items[i], enabled[i]);
    }
}
static gboolean test_ui(gpointer data) {
    gtk_notebook_set_current_page(GTK_NOTEBOOK(data), 2);
    action(SMOKE);
    return G_SOURCE_REMOVE;
}
static void activate(GtkApplication *application, gpointer unused) {
    if (window) { present(); return; }
    window = gtk_application_window_new(application);
    gtk_window_set_title(GTK_WINDOW(window), "AB Chrome");
    gtk_window_set_icon_name(GTK_WINDOW(window), "security-high");
    gtk_window_set_default_size(GTK_WINDOW(window), 530, 490);
    g_signal_connect(window, "delete-event", G_CALLBACK(gtk_widget_hide_on_delete), NULL);
    GtkWidget *root = box(GTK_ORIENTATION_VERTICAL, 12);
    gtk_container_set_border_width(GTK_CONTAINER(root), 16);
    gtk_container_add(GTK_CONTAINER(window), root);
    status = gtk_label_new(NULL);
    add(root, status, FALSE);
    GtkWidget *row = box(GTK_ORIENTATION_HORIZONTAL, 8);
    gtk_box_set_homogeneous(GTK_BOX(row), TRUE);
    add(root, row, FALSE);
    GtkWidget *menu = gtk_menu_new();
    summary = menu_item(menu, "", -1);
    gtk_widget_set_sensitive(summary, FALSE);
    latency_item = menu_item(menu, "", -1);
    gtk_widget_set_sensitive(latency_item, FALSE);
    for (int i=0; i<3; i++) {
        buttons[i] = button(row, "", i);
        items[i] = menu_item(menu, "", i);
    }
    GtkWidget *prefs = menu_item(menu, TR("Settings…","Настройки…"), -1);
    g_signal_connect_swapped(prefs, "activate", G_CALLBACK(present), NULL);
    menu_item(menu, TR("Quit","Выход"), QUIT);
    gtk_widget_show_all(menu);
    indicator = app_indicator_new("abchrome","security-high",APP_INDICATOR_CATEGORY_APPLICATION_STATUS);
    app_indicator_set_menu(indicator, GTK_MENU(menu));
    app_indicator_set_status(indicator, APP_INDICATOR_STATUS_ACTIVE);

    GtkWidget *book = gtk_notebook_new();
    add(root, book, TRUE);
    GtkWidget *general = page(book, TR("General","Общие"));
    GtkWidget *lists = page(book, TR("Filters","Фильтры"));
    const char *labels[] = {
        TR("Enable protection","Включить защиту"), TR("Network filtering","Сетевая фильтрация"),
        TR("Hide elements","Скрывать элементы"), TR("Session statistics","Статистика сеанса"),
        TR("Log without page URLs","Журнал без адресов страниц"),
        TR("Start AB Chrome on login","Запускать AB Chrome при входе"),
        "EasyList","EasyPrivacy","RU AdList","EasyList Cookie","Fanboy’s Annoyance",
        TR("Update lists automatically","Автообновление списков"),
        TR("Update AB Chrome on quit","Обновлять AB Chrome при выходе")
    };
    for (int i=0; i<13; i++) {
        checks[i] = gtk_check_button_new_with_label(labels[i]);
        add(i<6 || i==12 ? general : lists, checks[i], FALSE);
    }
    row = box(GTK_ORIENTATION_HORIZONTAL, 8);
    add(lists, row, FALSE);
    add(row, gtk_label_new(TR("Interval (hours)","Интервал (ч)")), FALSE);
    hours = gtk_spin_button_new_with_range(1,8760,1);
    add(row, hours, FALSE);
    for (int i=0; i<2; i++) {
        GtkWidget *p = page(book, i ? TR("Rules","Правила") : TR("Exceptions","Исключения"));
        add(p, gtk_label_new(i ? TR("One rule per line","По одному правилу на строку") :
            TR("One domain per line","По одному домену на строку")), FALSE);
        GtkWidget *scroll = gtk_scrolled_window_new(NULL,NULL);
        GtkWidget *editor = gtk_text_view_new();
        gtk_text_view_set_monospace(GTK_TEXT_VIEW(editor), TRUE);
        buffers[i] = gtk_text_view_get_buffer(GTK_TEXT_VIEW(editor));
        gtk_container_add(GTK_CONTAINER(scroll),editor);
        add(p,scroll,TRUE);
    }
    GtkWidget *stats = page(book, TR("Latency","Задержка"));
    latency = gtk_label_new("");
    gtk_label_set_selectable(GTK_LABEL(latency), TRUE);
    gtk_label_set_line_wrap(GTK_LABEL(latency), TRUE);
    gtk_label_set_xalign(GTK_LABEL(latency), 0);
    add(stats, latency, TRUE);
    notice = gtk_label_new("");
    gtk_label_set_line_wrap(GTK_LABEL(notice),TRUE);
    add(root,notice,FALSE);
    row = box(GTK_ORIENTATION_HORIZONTAL, 8);
    add(root,row,FALSE);
    button(row,TR("Quit","Выход"),QUIT);
    GtkWidget *save = button(row,TR("Save","Сохранить"),SAVE);
    gtk_style_context_add_class(gtk_widget_get_style_context(save), GTK_STYLE_CLASS_SUGGESTED_ACTION);
    gtk_box_set_child_packing(GTK_BOX(row),save,FALSE,TRUE,0,GTK_PACK_END);
    action(INIT);
    if (!background || smoke) present();
    if (smoke) g_idle_add(test_ui,book);
}
int run_ui(int ru, int bg, int test) {
    russian=ru; background=bg; smoke=test;
    app=gtk_application_new("io.github.maoshultz.ABChrome",smoke ? G_APPLICATION_NON_UNIQUE : G_APPLICATION_FLAGS_NONE);
    g_signal_connect(app,"activate",G_CALLBACK(activate),NULL);
    char *args[]={"abchrome-linux",NULL};
    int result=g_application_run(G_APPLICATION(app),1,args);
    if (indicator) g_object_unref(indicator);
    g_object_unref(app);
    return result;
}

void test_click(int id) {
    g_assert(gtk_widget_get_sensitive(buttons[id]));
    if (id == PAUSE)
        gtk_menu_item_activate(GTK_MENU_ITEM(items[id]));
    else
        gtk_button_clicked(GTK_BUTTON(buttons[id]));
}
