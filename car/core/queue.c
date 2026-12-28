/* queue.c - what has been noted and not yet been taken by the server.
 *
 * The car is online only while the phone is in it, so whatever happens after its owner walks away waits here for the next trip. Each entry
 * is a piece of JSON with the run (b) and a number in it (n): the server knows by these what it has had already, so sending twice does no harm. */
#include "app.h"
#include "platform/platform.h"

#define QUEUE_MAX 6000u                               /* about eight hours of driving; then the oldest go */
#define BATCH_MAX 60u
#define FILE_MAX (4u << 20)

typedef struct { char *text; u32 no; } entry;
static entry g_q[QUEUE_MAX];
static u32 g_first, g_n, g_no, g_keep_ms, g_kept_at, g_lost;
static int g_new, g_file;                             /* something is not on the disk; there is a file */
static char g_run[9];

static const char *file(void) { static char p[340]; st_fmt(p, sizeof p, "%s\\queue.txt", g_data); return p; }
static entry *at(u32 i) { return &g_q[(g_first + i) % QUEUE_MAX]; }
static void drop(void) { pl_free(at(0)->text); at(0)->text = 0; g_first = (g_first + 1) % QUEUE_MAX; g_n--; }

static void put(const char *text, u32 len)
{
  char *t = pl_alloc(len + 1);
  if (!t) return;
  memcpy(t, text, len);
  if (g_n == QUEUE_MAX) { drop(); if (!g_lost++) pl_log("the queue is full: the oldest entries go"); }
  at(g_n)->text = t; at(g_n)->no = ++g_no; g_n++;
}

void queue_start(u32 keep_ms)
{
  u8 r[4];
  u32 n = 0, i, from = 0;
  char tmp[350], *t = pl_read_all(file(), &n, FILE_MAX);
  if (!t) { st_fmt(tmp, sizeof tmp, "%s.tmp", file()); t = pl_read_all(tmp, &n, FILE_MAX); }      /* the power went between the old and the new one */
  g_keep_ms = keep_ms;
  pl_random(r, 4); st_hex(g_run, r, 4);
  for (i = 0; t && i < n; i++) {
    if (t[i] != '\n') continue;
    t[i] = 0;
    if (i > from && t[from] == '{' && t[i - 1] == '}' && js_sound(t + from, i - from)) put(t + from, i - from);      /* a line cut in half is left out */
    from = i + 1;
  }
  g_file = t != 0;
  pl_free(t);
  if (g_n) pl_log("%u entries wait from before", g_n);
}

void queue_add(const char *kind, const char *more)
{
  static u32 no;
  char t[420];
  int n;
  pl_lock();
  n = st_fmt(t, sizeof t, "{\"b\":\"%s\",\"n\":%u,\"t\":%u,\"k\":\"%s\"%s}", g_run, ++no, pl_unix(), kind, more);
  if (n > 0 && n < (int)sizeof t - 1) { put(t, (u32)n); g_new = 1; }
  pl_unlock();
}

u32 queue_count(void) { return g_n; }

u32 queue_batch(st_buf *b, u32 *last)
{
  u32 i;
  pl_lock();
  for (i = 0; i < g_n && i < BATCH_MAX; i++) { if (i) sb_str(b, ","); sb_str(b, at(i)->text); *last = at(i)->no; }
  pl_unlock();
  return i;
}

void queue_taken(u32 last)
{
  pl_lock();
  while (g_n && (int)(last - at(0)->no) >= 0) drop();
  if (!g_n && g_file) { pl_delete(file()); g_file = 0; }
  if (g_file) g_new = 1;                              /* the file still has those: it is written anew */
  pl_unlock();
}

void queue_keep(int now)
{
  st_buf b;
  u32 i;
  if (!g_new || (!now && g_kept_at && pl_ticks() - g_kept_at < g_keep_ms)) return;
  sb_init(&b);
  pl_lock();
  for (i = 0; i < g_n; i++) { sb_str(&b, at(i)->text); sb_str(&b, "\n"); }
  g_new = 0;
  pl_unlock();
  g_kept_at = pl_ticks() | 1u;
  if (b.failed || pl_write_all(file(), b.p ? b.p : "", b.len)) pl_log("the queue could not be saved"); else g_file = 1;
  sb_free(&b);
}

void queue_clear(void)
{
  pl_lock();
  while (g_n) drop();
  if (g_file) pl_delete(file());
  g_file = g_new = 0;
  pl_unlock();
}
