/* car.c - notes what the car does, and sends it to the owner's own server.
 *
 * One thread notes: where the car is, the unit's raw values when they change, and once a minute that the app is still alive. Another one sends
 * them, soon: the car is online only while the phone is in it, and it is gone a minute after parking. What does not get out in time stays in
 * the queue. The server may answer with a destination from the phone; the navigation starts only when somebody taps it here.
 * Neither the address, the token nor a position is ever in the log. */
#include "app.h"
#include "platform/platform.h"

#define MOVED_M 25                                    /* a new position is noted after so many metres, */
#define STILL_MS 60000u                               /* or after so long */
#define FIX_MS 3000u                                  /* but no more often than this */
#define RAW_MS 5000u
#define BEAT_MS 60000u
#define SEND_MS 10000u

typedef struct { u32 id; char name[80]; int lat, lon; } place;      /* millionths of a degree */

static int g_test, g_on = 1, g_quick;                 /* quick: send without waiting */
static u16 g_vpn, g_port;
static char g_host[20], g_token[80], g_name[60];      /* the server's address, the car's key to it and its name there */
static enum { P_NONE, P_START, P_BUSY, P_DONE } g_pair;
static char g_pair_host[20], g_pair_code[12], g_pair_error[160];
static u16 g_pair_port;
static char g_error[160];                             /* why the last sending did not work */
static u32 g_sent_at, g_fail, g_tried_at, g_run_no;   /* run_no: another server or none: what is under way counts no more */
static place g_dest;                                  /* id 0: none */
static u32 g_dest_last, g_nav_wait;                   /* the last one answered; the nav_seq the view has not yet handed over */
static char g_said[160];
static u32 g_said_n;
static u32 g_gps_seq, g_fix_at, g_raw_seq;
static int g_raw_have;

static u32 pace(u32 ms) { return g_test ? ms / 20u : ms; }
static u32 since(u32 t) { u32 d = pl_ticks() - t; return (int)d < 0 ? 0 : d; }      /* times are kept with their last bit set: 0 is "never" */
static int over(u32 t, u32 ms) { return !t || since(t) >= ms; }
static void say(const char *text) { st_copy(g_said, sizeof g_said, text); g_said_n++; }

/* ---- the disk ------------------------------------------------------------------------- */

static void save(void)
{
  st_buf b;
  char path[340];
  sb_init(&b);
  sb_fmt(&b, "{\"on\":%s,\"port\":%u,\"dest_last\":%u,\"host\":", g_on ? "true" : "false", (u32)g_port, g_dest_last); sb_json(&b, g_host);
  sb_str(&b, ",\"token\":"); sb_json(&b, g_token); sb_str(&b, ",\"name\":"); sb_json(&b, g_name); sb_str(&b, "}\n");
  st_fmt(path, sizeof path, "%s\\vra.json", g_data);
  if (b.failed || pl_write_all(path, b.p, b.len)) pl_log("the settings could not be saved");
  if (b.p) memset(b.p, 0, b.len);
  sb_free(&b);
}

static void load(void)
{
  char path[340], *t;
  u32 n = 0;
  js_arena a;
  js_node *o;
  st_fmt(path, sizeof path, "%s\\vra.json", g_data);
  t = pl_read_all(path, &n, 8192);
  if (!t) { st_cat(path, sizeof path, ".tmp"); t = pl_read_all(path, &n, 8192); }
  if (!t) return;
  if ((o = js_parse(t, n, &a)) != 0) {
    g_on = js_bool(o, "on", 1); g_port = (u16)js_num(o, "port", 0); g_dest_last = js_num(o, "dest_last", 0);
    st_copy(g_host, sizeof g_host, js_str(o, "host", "")); st_copy(g_token, sizeof g_token, js_str(o, "token", "")); st_copy(g_name, sizeof g_name, js_str(o, "name", ""));
    js_free(&a);
  } else pl_log("vra.json cannot be read: starting anew");
  pl_free(t);
}

/* ---- noting --------------------------------------------------------------------------- */

static double cosine(double degrees)
{
  double x = degrees * 0.017453292519943295, s = x * x;
  return 1 - s / 2 * (1 - s / 12 * (1 - s / 30 * (1 - s / 56 * (1 - s / 90))));
}

static int moved(int lat, int lon, int lat2, int lon2)      /* MOVED_M or more between the two */
{
  double x = (lon2 - lon) * cosine(lat / 1000000.0) * 0.11132, y = (lat2 - lat) * 0.11132;
  return x * x + y * y >= (double)MOVED_M * MOVED_M;
}

static void note_position(void)
{
  static int last_lat, last_lon;
  static u32 noted_at;
  char t[60];
  int lat, lon;
  u32 seq = LINK_LOAD(g_link->gps_seq);
  if (!seq || (seq & 1) || seq == g_gps_seq) return;
  lat = g_link->gps_lat; lon = g_link->gps_lon;
  if (LINK_LOAD(g_link->gps_seq) != seq) return;      /* written meanwhile: the next time */
  if ((!lat && !lon) || lat < -324000000 || lat > 324000000 || lon < -648000000 || lon > 648000000) { g_gps_seq = seq; return; }
  if (!g_fix_at) pl_log("the unit gives a position");
  g_gps_seq = seq; g_fix_at = pl_ticks() | 1u;
  lat = lat / 36 * 10; lon = lon / 36 * 10;           /* thousandths of an arcsecond -> millionths of a degree */
  if (noted_at && !(moved(last_lat, last_lon, lat, lon) ? over(noted_at, pace(FIX_MS)) : over(noted_at, pace(STILL_MS)))) return;
  st_fmt(t, sizeof t, ",\"lat\":%d,\"lon\":%d", lat, lon);
  queue_add("pos", t);
  last_lat = lat; last_lon = lon; noted_at = pl_ticks() | 1u;
}

static void note_raw(void)
{
  static u8 last[RAW_ALL];
  static u32 noted_at;
  static int had;
  u8 now[RAW_ALL];
  char live[2 * RAW_LIVE + 1] = "", more[2 * RAW_MORE + 1] = "", set[2 * RAW_SET + 1] = "", t[260];
  u32 i, seq = LINK_LOAD(g_link->raw_seq);
  int have;
  if (!seq || (seq & 1) || seq == g_raw_seq || !over(noted_at, pace(RAW_MS))) return;
  have = (int)g_link->raw_have; memcpy(now, g_link->raw, RAW_ALL);
  if (LINK_LOAD(g_link->raw_seq) != seq) return;
  g_raw_seq = seq;
  for (i = 0; i < RAW_ALL && now[i] == last[i]; i++) {}
  if (i == RAW_ALL && have == had) return;
  if (have != had) pl_log("the unit gives raw values: %d", have);
  memcpy(last, now, RAW_ALL); had = g_raw_have = have; noted_at = pl_ticks() | 1u;
  if (have & HAVE_LIVE) st_hex(live, now, RAW_LIVE);
  if (have & HAVE_MORE) st_hex(more, now + RAW_LIVE, RAW_MORE);
  if (have & HAVE_SET) st_hex(set, now + RAW_LIVE + RAW_MORE, RAW_SET);
  st_fmt(t, sizeof t, ",\"live\":\"%s\",\"more\":\"%s\",\"set\":\"%s\"", live, more, set);
  queue_add("raw", t);
}

/* once a minute; the server learns from it how long the app goes on after the car is locked, and whether the screen's program does */
static void note_alive(void)
{
  static u32 noted_at, beat, beat_at;
  char t[40];
  if (LINK_LOAD(g_link->view_beat) != beat || !beat_at) { beat = LINK_LOAD(g_link->view_beat); beat_at = pl_ticks() | 1u; }
  if (!over(noted_at, pace(BEAT_MS))) return;
  noted_at = pl_ticks() | 1u;
  st_fmt(t, sizeof t, ",\"view\":%u", since(beat_at) / 1000u);      /* seconds since the screen's program last gave a sign */
  queue_add("beat", t);
}

static void tile(void)
{
  static char last[64] = "?";
  char text[64] = "";
  u32 seq;
  if (g_dest.id && g_on) { st_copy(text, sizeof text, "To: "); st_cat(text, 40, g_dest.name); }
  else if (g_token[0] && g_on) st_copy(text, sizeof text, g_fail ? "Offline" : g_sent_at ? "Connected" : "");
  if (st_eq(text, last)) return;
  st_copy(last, sizeof last, text);
  seq = g_link->tile_seq | 1;
  LINK_STORE(g_link->tile_seq, seq);
  st_copy(g_link->tile_text, sizeof g_link->tile_text, text);
  LINK_STORE(g_link->tile_seq, seq + 1);
}

static void navigation(void)
{
  if (!g_nav_wait || LINK_LOAD(g_link->nav_done) != g_nav_wait) return;
  g_nav_wait = 0;
  say(g_link->nav_ok ? "Handed over to the car's navigation" : "The car's navigation did not take it");
  pl_log("a destination for the car's navigation: %u", g_link->nav_ok);
}

static void noter(void *arg)
{
  int active, was = 0;
  (void)arg;
  for (;; pl_sleep(200)) {
    pl_lock();
    active = g_on && g_token[0];
    if (active != was) { LINK_STORE(g_link->want, (unsigned)active); if (active) queue_add("start", ",\"app\":\"" ST_VERSION "\""); was = active; }
    tile(); navigation();
    if (active) { note_position(); note_raw(); note_alive(); }
    pl_unlock();
    if (active && g_fail) queue_keep(0);              /* online it is gone in a few seconds anyway */
  }
}

/* ---- sending -------------------------------------------------------------------------- */

static void take_dest(js_node *d)
{
  u32 id = js_num(d, "id", 0);
  if (!id || id == g_dest.id || id <= g_dest_last) return;
  g_dest.id = id; g_dest.lat = (int)js_real(d, "lat", 0); g_dest.lon = (int)js_real(d, "lon", 0);
  st_copy(g_dest.name, sizeof g_dest.name, js_str(d, "name", "")); if (!g_dest.name[0]) st_copy(g_dest.name, sizeof g_dest.name, "Destination");
  pl_log("a destination has come from the phone");
}

static void do_send(void)
{
  st_buf b, out;
  js_arena a;
  js_node *o = 0;
  char err[160] = "", host[20], token[80];
  u32 last = 0, run;
  u16 port;
  int rc, ok = 0;
  pl_lock(); st_copy(host, sizeof host, g_host); st_copy(token, sizeof token, g_token); port = g_port; run = g_run_no; pl_unlock();
  sb_init(&b); sb_init(&out);
  sb_fmt(&b, "{\"v\":1,\"app\":\"%s\",\"now\":%u,\"items\":[", ST_VERSION, pl_unix());      /* now: the car's clock may be wrong, the server sets it right */
  queue_batch(&b, &last); sb_str(&b, "]}");
  rc = b.failed ? -1 : net_post(g_vpn, host, port, "/api/car/report", token, b.p, b.len, &out, err, sizeof err);
  memset(token, 0, sizeof token);
  if (rc == 200 && (o = js_parse(out.p, out.len - 1, &a)) != 0) ok = js_bool(o, "ok", 0);
  pl_lock();
  g_tried_at = pl_ticks() | 1u;
  if (run == g_run_no) {
    if (ok) {
      queue_taken(last);
      if (g_fail || !g_sent_at) pl_log("the server takes the reports");
      g_fail = 0; g_error[0] = 0; g_sent_at = pl_unix();
      take_dest(js_get(o, "dest"));
    } else {
      if (rc == 401) st_copy(err, sizeof err, "The server no longer knows this car. Pair it again.");
      else if (rc >= 0) st_fmt(err, sizeof err, "The server answered %d.", rc);
      if (!st_eq(err, g_error)) pl_log("not sent: %s", err);
      st_copy(g_error, sizeof g_error, err);
      if (g_fail < 6) g_fail++;
    }
  }
  pl_unlock();
  if (o) js_free(&a);
  sb_free(&b); sb_free(&out);
  if (g_fail == 1) queue_keep(1);                     /* just gone offline: the phone may have left */
}

static void do_pair(void)
{
  char body[60], err[160] = "";
  const char *t;
  st_buf out;
  js_arena a;
  js_node *o = 0;
  int rc;
  sb_init(&out);
  st_fmt(body, sizeof body, "{\"code\":\"%s\"}", g_pair_code);
  rc = net_post(g_vpn, g_pair_host, g_pair_port, "/api/car/pair", 0, body, st_len(body), &out, err, sizeof err);
  if (rc >= 0) o = js_parse(out.p, out.len - 1, &a);
  t = o ? js_str(o, "token", "") : "";
  pl_lock();
  if (rc == 200 && st_len(t) >= 20 && st_len(t) < sizeof g_token) {
    queue_clear();                                    /* another server is not told what was meant for the one before */
    st_copy(g_host, sizeof g_host, g_pair_host); g_port = g_pair_port; st_copy(g_token, sizeof g_token, t); st_copy(g_name, sizeof g_name, js_str(o, "name", ""));
    memset(&g_dest, 0, sizeof g_dest); g_dest_last = 0; g_error[0] = 0; g_fail = g_sent_at = 0; g_on = 1; g_quick = 1; g_run_no++;
    save();
    g_pair = P_DONE; g_pair_error[0] = 0;
  } else {
    if (rc == 403) st_copy(err, sizeof err, "The code is wrong or too old. Make a new one on your phone.");
    else if (rc == 429) st_copy(err, sizeof err, "Too many tries. Wait a minute.");
    else if (rc >= 0) st_copy(err, sizeof err, "This is not a Volvo Remote Access server.");
    g_pair = P_NONE; st_copy(g_pair_error, sizeof g_pair_error, err);
  }
  memset(g_pair_code, 0, sizeof g_pair_code);
  pl_unlock();
  pl_log("pairing: %s", g_pair == P_DONE ? "done" : err);
  if (o) js_free(&a);
  if (out.p) memset(out.p, 0, out.len);
  sb_free(&out);
}

static void sender(void *arg)
{
  (void)arg;
  for (;; pl_sleep(100)) {
    int what = 0;
    pl_lock();
    if (g_pair == P_START) { g_pair = P_BUSY; what = 1; }
    else if (g_on && g_token[0] && queue_count()) {
      u32 wait = g_fail ? 5000u << (g_fail - 1 > 3 ? 3 : g_fail - 1) : queue_count() >= 40 ? 1000u : SEND_MS;      /* 5, 10, 20, 40 s after failures */
      if (g_quick || over(g_tried_at, pace(wait))) { what = 2; g_quick = 0; }
    }
    pl_unlock();
    if (what == 1) do_pair(); else if (what == 2) do_send();
  }
}

void car_start(int test, u16 vpn)
{
  g_test = test; g_vpn = vpn;
  load();
  queue_start(pace(55000u));
  g_nav_wait = 0;
  pl_thread(noter, 0);
  pl_thread(sender, 0);
}

/* ---- what the screen asks for ------------------------------------------------------------------- */

static int home_address(const char *h)                /* 10.x, 172.16-31.x, 192.168.x, as numbers */
{
  u32 a[4], i;
  if (g_test && st_eq(h, "127.0.0.1")) return 1;
  for (i = 0; i < 4; i++) {
    u32 n = 0;
    for (a[i] = 0; st_isdigit(*h) && n < 3; n++) a[i] = a[i] * 10 + (u32)(*h++ - '0');
    if (!n || a[i] > 255 || *h != (i < 3 ? '.' : 0)) return 0;
    if (i < 3) h++;
  }
  return a[0] == 10 || (a[0] == 172 && a[1] >= 16 && a[1] <= 31) || (a[0] == 192 && a[1] == 168);
}

const char *car_pair(const char *address, const char *code)
{
  char host[20], digits[12];
  u32 port = SERVER_PORT, n = 0, d = 0;
  const char *e = 0;
  while (*address == ' ') address++;
  if (st_istarts(address, "http://")) address += 7;
  for (; *address && *address != ':' && *address != '/' && *address != ' ' && n + 1 < sizeof host; address++) host[n++] = *address;
  host[n] = 0;
  if (*address == ':') for (port = 0, address++; st_isdigit(*address) && port < 65536; address++) port = port * 10 + (u32)(*address - '0');
  for (; *code; code++) if (st_isdigit(*code) && d + 1 < sizeof digits) digits[d++] = *code;
  digits[d] = 0;
  if (!n) return "Type the address of your server.";
  if (!home_address(host) || (*address && *address != '/' && *address != ' ')) return "Type the address in numbers, as the VPN reaches it, such as 192.168.1.1.";
  if (!port || port > 65535) return "This port does not exist.";
  if (d != 8) return "The code has eight digits.";
  pl_lock();
  if (g_pair == P_START || g_pair == P_BUSY) e = "One moment, it is still being tried.";
  else { st_copy(g_pair_host, sizeof g_pair_host, host); st_copy(g_pair_code, sizeof g_pair_code, digits); g_pair_port = (u16)port; g_pair_error[0] = 0; g_pair = P_START; }
  pl_unlock();
  return e;
}

const char *car_forget(void)
{
  pl_lock();
  memset(g_token, 0, sizeof g_token); g_host[0] = g_name[0] = g_error[0] = g_pair_error[0] = 0; g_pair = P_NONE; g_fail = g_sent_at = 0; g_dest_last = 0; g_run_no++;
  memset(&g_dest, 0, sizeof g_dest);
  queue_clear(); save();
  pl_unlock();
  pl_log("the server is forgotten");
  return 0;
}

const char *car_on(int on)
{
  pl_lock();
  g_on = on; g_error[0] = 0; g_fail = 0; g_quick = on;
  if (!on) queue_clear();                             /* what has not gone out yet does not go out later */
  save();
  pl_unlock();
  pl_log("noting and sending: %s", on ? "on" : "off");
  return 0;
}

const char *car_dest(u32 id, int go)
{
  char t[60];
  const char *e = 0;
  pl_lock();
  if (!id || id != g_dest.id) e = "This destination is gone.";
  else {
    if (go) {
      u32 seq = g_link->nav_seq | 1;
      LINK_STORE(g_link->nav_seq, seq);
      g_link->nav_lat = g_dest.lat / 5 * 18 + g_dest.lat % 5 * 18 / 5; g_link->nav_lon = g_dest.lon / 5 * 18 + g_dest.lon % 5 * 18 / 5;      /* times 3.6, without leaving 32 bits */
      LINK_STORE(g_link->nav_seq, seq + 1);
      g_nav_wait = seq + 1;
    }
    st_fmt(t, sizeof t, ",\"id\":%u,\"go\":%s", id, go ? "true" : "false");
    queue_add("dest", t);
    g_dest_last = id; g_dest.id = 0; g_quick = 1;
    save();
  }
  pl_unlock();
  return e;
}

void car_state_json(st_buf *b)
{
  pl_lock();
  sb_fmt(b, "{\"version\":\"%s\",\"now\":%u,\"on\":%s,\"paired\":%s,\"pair\":\"%s\",\"pair_error\":", ST_VERSION, pl_unix(), g_on ? "true" : "false", g_token[0] ? "true" : "false",
         g_pair == P_NONE ? "" : g_pair == P_DONE ? "done" : "busy");
  sb_json(b, g_pair_error);
  sb_str(b, ",\"name\":"); sb_json(b, g_name); sb_str(b, ",\"host\":"); sb_json(b, g_host);
  sb_fmt(b, ",\"port\":%u,\"sent_at\":%u,\"waiting\":%u,\"offline\":%s,\"position\":%s,\"signals\":%s,\"error\":", (u32)g_port, g_sent_at, queue_count(), g_fail ? "true" : "false",
         g_fix_at && since(g_fix_at) < 60000u ? "true" : "false", g_raw_have ? "true" : "false");
  sb_json(b, g_error);
  sb_fmt(b, ",\"said_n\":%u,\"said\":", g_said_n); sb_json(b, g_said);
  sb_fmt(b, ",\"dest\":%u,\"dest_name\":", g_dest.id); sb_json(b, g_dest.name); sb_str(b, "}");
  pl_unlock();
}
