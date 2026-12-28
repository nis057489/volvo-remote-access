/* stick_logs.cpp - the helper thread: starts the service; and a way to the logs without a screen. */
#include "view.h"

wchar_t g_base[260];                               /* "\\HDD3\\Qt\\0x000000E2\\" */

static void copy_log(const wchar_t *stick, const wchar_t *name)
{
  static BYTE buf[4096];
  wchar_t from[320], to[320];
  DWORD n, put;
  wsprintfW(from, L"%sdata\\%s", g_base, name);
  wsprintfW(to, L"\\%s\\VolvoRemote-logs\\%s", stick, name);
  HANDLE a = CreateFileW(from, GENERIC_READ, FILE_SHARE_READ | FILE_SHARE_WRITE, 0, OPEN_EXISTING, FILE_ATTRIBUTE_NORMAL, 0);
  if (a == INVALID_HANDLE_VALUE) return;
  HANDLE b = CreateFileW(to, GENERIC_WRITE, 0, 0, CREATE_ALWAYS, FILE_ATTRIBUTE_NORMAL, 0);
  if (b != INVALID_HANDLE_VALUE) {
    while (ReadFile(a, buf, sizeof buf, &n, 0) && n) WriteFile(b, buf, n, &put, 0);
    FlushFileBuffers(b);
    CloseHandle(b);
  }
  CloseHandle(a);
}

/* When nothing appears on the screen, the logs are the only help. They are copied only to a stick on which somebody has
 * made the folder "VolvoRemote-logs" for it: nothing goes to a stick that nobody asked for. */
void logs_to_stick()
{
  WIN32_FIND_DATAW fd;
  wchar_t path[320];
  HANDLE h = FindFirstFileW(L"\\UH*", &fd);
  if (h == INVALID_HANDLE_VALUE) return;
  do {
    if (!(fd.dwFileAttributes & FILE_ATTRIBUTE_DIRECTORY)) continue;
    wsprintfW(path, L"\\%s\\VolvoRemote-logs", fd.cFileName);
    if (GetFileAttributesW(path) == 0xFFFFFFFFu) continue;
    copy_log(fd.cFileName, L"view.log"); copy_log(fd.cFileName, L"vra.log");
  } while (FindNextFileW(h, &fd));
  FindClose(h);
}

DWORD helper(void *)
{
  wchar_t path[320];
  /* The manifest does not name the service, so the unit never starts it by itself: one that crashed at the car's start
   * could make the unit restart again and again. It ends by itself if one runs. */
  wsprintfW(path, L"%sapp\\VolvoRemoteService.exe", g_base);
  ihu_log(L"[vra] service start: %d", (int)ihu_spawn(path, 0));
  for (;;) { Sleep(30000); logs_to_stick(); }        /* only to a stick that asks for them, see above */
}
