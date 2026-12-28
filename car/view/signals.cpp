/* signals.cpp - the values that the unit's own libraries hold about the car, byte for byte, for the service.
 *
 * QtVictoriaIF.dll copies two blocks of 40 and 14 bytes out of the unit's shared memory; AppSettingLib.dll gives eleven settings, the average
 * fuel consumption and the tyres among them. All of it comes from the names and the code of the libraries of a 3.2. The fields of the blocks
 * have no names there: the owner finds out on the server which is which.
 * Before a group of calls is made for the first time a file "trying-N" is made, which goes when they have come back: a start that finds one
 * leaves that group out, as the app ended in it. Never asked for: the car's identification number, the route. */
#include "view.h"
#include "../core/link.h"

enum { LIVE, MORE, SET, GROUPS };
static int group[GROUPS];                                /* 0: not tried; 1: works; 2: left out */
static unsigned char raw[RAW_ALL], sent[RAW_ALL];
static unsigned sent_have;

static void *(*signal_get)();
static void (*signal_init)(void *);
static void *(*signal_live)(void *self, void *to), *(*signal_more)(void *self, void *to);      /* a member function that gives a struct: this, then where to */
static void (*aps_make)(void *), (*aps_unmake)(void *);
static int (*aps_value[7])(void *);
static int (*aps_tyre)(void *, int which);

static const wchar_t *mark_of(int g) { static wchar_t w[320]; wsprintfW(w, L"%sdata\\trying-%d", g_base, g); return w; }

static bool may(int g)
{
  if (group[g]) return group[g] == 1;
  if (GetFileAttributesW(mark_of(g)) != 0xFFFFFFFFu) { group[g] = 2; ihu_log(L"[car] group %d is left out, as an earlier start ended while it asked for it", g); return false; }
  HANDLE h = CreateFileW(mark_of(g), GENERIC_WRITE, 0, 0, CREATE_ALWAYS, FILE_ATTRIBUTE_NORMAL, 0);
  if (h == INVALID_HANDLE_VALUE) { group[g] = 2; ihu_log(L"[car] no mark can be made, so group %d is not asked for", g); return false; }
  FlushFileBuffers(h); CloseHandle(h);
  ihu_log(L"[car] asking for group %d for the first time", g);
  return true;
}
static void came_back(int g) { if (group[g]) return; group[g] = 1; DeleteFileW(mark_of(g)); ihu_log(L"[car] group %d: the calls came back", g); }

static void find()
{
  static const wchar_t *const names[7] = {
    L"?GetAvgFuelConsumption@APS_UserDataSetting@@QAAHXZ", L"?GetCurrentFuelConsumption@APS_UserDataSetting@@QAAHXZ", L"?GetFuelConsumptionUnit@APS_UserDataSetting@@QAAEXZ",
    L"?GetSpeedUnit@APS_UserDataSetting@@QAAEXZ", L"?GetDistanceLongUnit@APS_UserDataSetting@@QAAEXZ", L"?GetTempUnit@APS_UserDataSetting@@QAAEXZ", L"?GetTempDriver@APS_UserDataSetting@@QAAFXZ" };
  HANDLE q = LoadLibraryW(L"QtVictoriaIF.dll"), a = LoadLibraryW(L"AppSettingLib.dll");
  if (q) {
    *(void **)&signal_get = GetProcAddressW(q, L"?GetInstance@QVICIFCarSignal@@SAPAV1@XZ");
    *(void **)&signal_init = GetProcAddressW(q, L"?Initialize@QVICIFCarSignal@@QAAXXZ");
    *(void **)&signal_live = GetProcAddressW(q, L"?GetInfo@QVICIFCarSignal@@QBA?AUQVICIF_CarSignal_Info@@XZ");
    *(void **)&signal_more = GetProcAddressW(q, L"?GetInfoExtension@QVICIFCarSignal@@QBA?AUQVICIF_CarSignal_Info_Extension@@XZ");
  }
  if (a) {
    *(void **)&aps_make = GetProcAddressW(a, L"??0APS_UserDataSetting@@QAA@XZ");
    *(void **)&aps_unmake = GetProcAddressW(a, L"??1APS_UserDataSetting@@UAA@XZ");
    for (int i = 0; i < 7; i++) *(void **)&aps_value[i] = GetProcAddressW(a, names[i]);
    *(void **)&aps_tyre = GetProcAddressW(a, L"?GetTirePressure@APS_UserDataSetting@@QAAEE@Z");
  }
  if (!signal_get || !signal_init || !signal_live) group[LIVE] = 2;
  if (!signal_get || !signal_init || !signal_more) group[MORE] = 2;
  if (!aps_make || !aps_unmake) group[SET] = 2;
  ihu_log(L"[car] on this unit: live %d, more %d, settings %d", group[LIVE] != 2, group[MORE] != 2, group[SET] != 2);
}

/* on the thread of the window, once a second while the service wants it */
void signals_look(link_block *link)
{
  static bool looked;
  unsigned long long room[64];                             /* more than any of them needs, and aligned for all */
  unsigned have = 0;
  int i;
  if (!looked) { looked = true; find(); }
  if (may(LIVE)) {
    void *o = signal_get();
    signal_init(o);                                        /* does nothing the second time */
    for (i = 0; i < 64; i++) room[i] = 0;
    signal_live(o, room);
    came_back(LIVE);
    for (i = 0; i < RAW_LIVE; i++) raw[i] = ((unsigned char *)room)[i];
    have |= HAVE_LIVE;
  }
  if (group[LIVE] == 1 && may(MORE)) {
    for (i = 0; i < 64; i++) room[i] = 0;
    signal_more(signal_get(), room);
    came_back(MORE);
    for (i = 0; i < RAW_MORE; i++) raw[RAW_LIVE + i] = ((unsigned char *)room)[i];
    have |= HAVE_MORE;
  }
  if (may(SET)) {
    unsigned char *to = raw + RAW_LIVE + RAW_MORE;
    for (i = 0; i < 64; i++) room[i] = 0;
    aps_make(room);
    for (i = 0; i < 7; i++) {
      int v = aps_value[i] ? aps_value[i](room) : -1;
      if (i >= 2 && i < 6) v &= 0xFF; else if (i == 6) v = (short)v;
      for (int k = 0; k < 4; k++) to[4 * i + k] = (unsigned char)((unsigned)v >> 8 * k);
    }
    for (i = 0; i < 4; i++) to[28 + i] = aps_tyre ? (unsigned char)aps_tyre(room, i) : 0;
    aps_unmake(room);
    came_back(SET);
    have |= HAVE_SET;
  }
  for (i = 0; i < RAW_ALL && raw[i] == sent[i]; i++) {}
  if (!have || (i == RAW_ALL && have == sent_have)) return;
  unsigned q = link->raw_seq | 1;                          /* also when a view before this one ended while writing */
  LINK_STORE(link->raw_seq, q);
  for (i = 0; i < RAW_ALL; i++) link->raw[i] = sent[i] = raw[i];
  link->raw_have = sent_have = have;
  LINK_STORE(link->raw_seq, q + 1);
}
