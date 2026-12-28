/* net.c - one POST to the owner's server, through the VPN app's proxy on this unit and never past it.
 *
 * The connection does not leave the unit, so it needs no permission and no firewall rule: the VPN app has them. The tunnel encrypts the way
 * to the server, and the address is one of a home network, so plain HTTP is enough. */
#include "app.h"
#include "platform/platform.h"

#define ANSWER_MS 15000u
#define ANSWER_MAX 16384u

static int take(int s, char *p, u32 n, u32 t0)
{
  int r;
  do r = pl_recv(s, p, n, 250); while (r == -2 && pl_ticks() - t0 < ANSWER_MS);
  return r;
}

static int through(u16 vpn, const char *host, u16 port, char *err, u32 cap)
{
  char b[300], why[120];
  u32 n = 0, t0 = pl_ticks(), len = (u32)st_fmt(b, sizeof b, "CONNECT %s:%u HTTP/1.1\r\nHost: %s:%u\r\n\r\n", host, (u32)port, host, (u32)port);
  int s = pl_connect("127.0.0.1", vpn, 2000, why, sizeof why);
  if (s < 0) { st_copy(err, cap, "The VPN app is not running. Open it once."); return -1; }
  if (!pl_send(s, b, len)) while (n + 1 < sizeof b && take(s, b + n, 1, t0) == 1) {      /* letter by letter: what follows is the server's */
    b[++n] = 0;
    if (n < 4 || !st_eq(b + n - 4, "\r\n\r\n")) continue;
    if (st_starts(b, "HTTP/1.1 200")) return s;
    st_copy(err, cap, st_starts(b + 9, "503") ? "The VPN is not connected." : st_starts(b + 9, "403") ? "The VPN does not lead to this address." : "The server does not answer.");
    pl_closesock(s);
    return -1;
  }
  st_copy(err, cap, "The VPN app does not answer.");
  pl_closesock(s);
  return -1;
}

int net_post(u16 vpn, const char *host, u16 port, const char *path, const char *token, const char *body, u32 len, st_buf *out, char *err, u32 cap)
{
  st_buf q;
  char *a = 0;
  const char *start;
  u32 n = 0, t0;
  int s, r = 0, status = -1;
  if ((s = through(vpn, host, port, err, cap)) < 0) return -1;
  sb_init(&q);
  sb_fmt(&q, "POST %s HTTP/1.0\r\nHost: %s:%u\r\nUser-Agent: vra\r\n", path, host, (u32)port);      /* 1.0: the answer ends with the connection, never in chunks */
  if (token) { sb_str(&q, "Authorization: Bearer "); sb_str(&q, token); sb_str(&q, "\r\n"); }
  sb_fmt(&q, "Content-Type: application/json\r\nContent-Length: %u\r\n\r\n", len);
  sb_add(&q, body, len);
  st_copy(err, cap, "The connection was lost.");
  t0 = pl_ticks();
  if (!q.failed && (a = pl_alloc(ANSWER_MAX + 1)) != 0 && !pl_send(s, q.p, q.len)) while (n < ANSWER_MAX && (r = take(s, a + n, ANSWER_MAX - n, t0)) > 0) n += (u32)r;
  pl_closesock(s);
  if (a && r == 0 && n > 12 && st_starts(a, "HTTP/1.") && (start = st_find(a, "\r\n\r\n")) != 0) {
    a[12] = 0;
    status = (a[9] - '0') * 100 + (a[10] - '0') * 10 + a[11] - '0';
    sb_add(out, start + 4, n - (u32)(start + 4 - a)); sb_add(out, "", 1);
    if (out->failed) status = -1;
  }
  if (q.p) memset(q.p, 0, q.len);
  if (a) memset(a, 0, n);                              /* a token may have been in it */
  sb_free(&q); pl_free(a);
  return status;
}
