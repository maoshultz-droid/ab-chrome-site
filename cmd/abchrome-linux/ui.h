#pragma once
#include <stdlib.h>
enum { START, PAUSE, UPDATE, SAVE, QUIT, INIT, DRAIN, SMOKE };
int run_ui(int ru, int background, int smoke);
void wake_ui(void);
void finish(void);
void status_line(const char *text, const char *median, const char *details, int running, int pause, int update);
void message(const char *text);
void check_set(int index, int value);
int check_get(int index);
void interval_set(int hours);
int interval_get(void);
void text_set(int index, const char *text);
char *text_get(int index);
void text_free(char *text);
void test_click(int id);
