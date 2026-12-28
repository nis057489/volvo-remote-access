/* view.h - what the files of the view process share */
#pragma once
#include <ihu/ihu.h>
#include "qt_min.h"

inline void *operator new(unsigned int, void *p) { return p; }

extern const QMetaObject *const qobject_meta_import __asm__("__imp_?staticMetaObject@QObject@@2UQMetaObject@@B");

/* shell.cpp */
class WeatherShell;
WeatherShell *shell_start(QQuickView *view);           /* before the QML is loaded */
void shell_qml_loaded(WeatherShell *shell);            /* after it */
void shell_tile(WeatherShell *shell, const wchar_t *text, const wchar_t *picture);      /* what the collapsed tile shows from now on; "" for the app's own */

/* unit.cpp */
void unit_start(WeatherShell *shell);
void unit_stop();

/* signals.cpp */
#include "../core/link.h"
void signals_look(link_block *link);                 /* reads the car's raw values once */

/* stick_logs.cpp */
void logs_to_stick();                                /* the two logs, to a stick that has a folder "VolvoRemote-logs" */
DWORD helper(void *);                                /* thread: starts the service */
extern wchar_t g_base[260];                          /* the package folder, "\\HDD3\\Qt\\0x000000E2\\" */
