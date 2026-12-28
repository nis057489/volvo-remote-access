/* posix.c - the platform for tests and the preview on Linux and macOS, in place of all the other files of this folder. */
#if !defined(ST_IHU) && !defined(_WIN32)
#include <arpa/inet.h>
#include <dirent.h>
#include <errno.h>
#include <fcntl.h>
#include <netdb.h>
#include <poll.h>
#include <pthread.h>
#include <signal.h>
#include <stdio.h>
#include <stdlib.h>
#include <sys/file.h>
#include <sys/mman.h>
#include <sys/socket.h>
#include <sys/stat.h>
#include <time.h>
#include <unistd.h>
#include "platform/platform.h"

static char g_root[600];
static FILE *g_log;
static pthread_mutex_t g_mutex, g_logmutex = PTHREAD_MUTEX_INITIALIZER;
static int (*g_stopped)(void);

static const char *real(const char *p, char *out)      /* "\\HDD3\\x" -> "<root>/HDD3/x" */
{
  char *w;
  snprintf(out, 1200, "%s%s", g_root, p);
  for (w = out; *w; w++) if (*w == '\\') *w = '/';
  return out;
}

void pl_init(const char *root)
{
  pthread_mutexattr_t a;
  snprintf(g_root, sizeof g_root, "%s", root ? root : "");
  pthread_mutexattr_init(&a); pthread_mutexattr_settype(&a, PTHREAD_MUTEX_RECURSIVE);
  pthread_mutex_init(&g_mutex, &a);
  signal(SIGPIPE, SIG_IGN);
}
void *pl_alloc(u32 n) { return calloc(1, n ? n : 1); }
void pl_free(void *p) { free(p); }
u32 pl_ticks(void) { struct timespec t; clock_gettime(CLOCK_MONOTONIC, &t); return (u32)((uint64_t)t.tv_sec * 1000u + (uint64_t)t.tv_nsec / 1000000u); }
void pl_sleep(u32 ms) { usleep(ms * 1000u); }
void pl_lock(void) { pthread_mutex_lock(&g_mutex); }
void pl_unlock(void) { pthread_mutex_unlock(&g_mutex); }

void *pl_shared(const wchar_t *name, u32 size)         /* the name is that of a file the test has made */
{
  char p[600];
  int fd, i;
  void *m;
  for (i = 0; name[i] && i < 599; i++) p[i] = (char)name[i];
  p[i] = 0;
  fd = open(p, O_RDWR);
  if (fd < 0) return 0;
  m = mmap(0, size, PROT_READ | PROT_WRITE, MAP_SHARED, fd, 0);
  close(fd);
  return m == MAP_FAILED ? 0 : m;
}

int pl_single_instance(void)
{
  char p[700];
  int fd;
  snprintf(p, sizeof p, "%s/.lock", g_root);
  fd = open(p, O_CREAT | O_RDWR, 0600);
  return fd < 0 || flock(fd, LOCK_EX | LOCK_NB) == 0;
}

typedef struct { void (*fn)(void *); void *arg; } start_t;
static void *tramp(void *p) { start_t t = *(start_t *)p; free(p); t.fn(t.arg); return 0; }
int pl_thread(void (*fn)(void *), void *arg)
{
  pthread_t id;
  start_t *t = malloc(sizeof *t);
  if (!t) return -1;
  t->fn = fn; t->arg = arg;
  if (pthread_create(&id, 0, tramp, t)) { free(t); return -1; }
  pthread_detach(id);
  return 0;
}

int pl_log_open(const char *path) { char p[1200]; g_log = fopen(real(path, p), "a"); return g_log ? 0 : -1; }
void pl_log(const char *fmt, ...)
{
  char line[600];
  __builtin_va_list ap;
  __builtin_va_start(ap, fmt); st_vfmt(line, sizeof line, fmt, ap); __builtin_va_end(ap);
  pthread_mutex_lock(&g_logmutex);
  if (g_log) { fprintf(g_log, "[%u] %s\n", pl_ticks() / 1000u, line); fflush(g_log); }
  pthread_mutex_unlock(&g_logmutex);
}

u32 pl_unix(void) { return (u32)time(0); }
void pl_now(u32 *days, u32 *seconds) { u32 t = pl_unix(); *days = t / 86400u + 719528u; *seconds = t % 86400u; }
void pl_random(u8 *buf, u32 n) { FILE *f = fopen("/dev/urandom", "rb"); if (!f || fread(buf, 1, n, f) != n) abort(); fclose(f); }

pl_file pl_open(const char *path, int write) { char p[1200]; return fopen(real(path, p), write ? "wb" : "rb"); }
int pl_read(pl_file f, void *buf, u32 n) { return (int)fread(buf, 1, n, f); }
int pl_write(pl_file f, const void *buf, u32 n) { return fwrite(buf, 1, n, f) == n ? 0 : -1; }
int pl_seek(pl_file f, u32 pos) { return fseek(f, (long)pos, SEEK_SET); }
u32 pl_size(pl_file f) { struct stat s; return fstat(fileno(f), &s) ? 0xFFFFFFFFu : (u32)s.st_size; }
void pl_close(pl_file f) { if (f) fclose(f); }
int pl_exists(const char *path) { char p[1200]; return access(real(path, p), F_OK) == 0; }
int pl_isdir(const char *path) { char p[1200]; struct stat s; return stat(real(path, p), &s) == 0 && S_ISDIR(s.st_mode); }
int pl_mkdirs(const char *path)
{
  char p[1200], *w;
  real(path, p);
  for (w = p + 1; ; w++) if (*w == '/' || !*w) { char c = *w; *w = 0; mkdir(p, 0755); *w = c; if (!c) break; }
  return pl_isdir(path) ? 0 : -1;
}
int pl_delete(const char *path) { char p[1200]; return remove(real(path, p)); }
int pl_rename(const char *a, const char *b) { char p[1200], q[1200]; return rename(real(a, p), real(b, q)); }
int pl_list(const char *dir, pl_list_fn fn, void *ctx)
{
  char p[1200], one[500];
  struct dirent *e;
  DIR *d = opendir(real(dir, p));
  if (!d) return -1;
  while ((e = readdir(d)) != 0) {
    if (e->d_name[0] == '.') continue;
    snprintf(one, sizeof one, "%s\\%s", dir, e->d_name);
    fn(ctx, e->d_name, pl_isdir(one));
  }
  closedir(d);
  return 0;
}
void *pl_read_all(const char *path, u32 *size, u32 max)
{
  pl_file f = pl_open(path, 0);
  u32 n;
  u8 *b;
  if (!f) return 0;
  n = pl_size(f);
  b = n > max ? 0 : pl_alloc(n + 2);
  if (b && pl_read(f, b, n) != (int)n) { pl_free(b); b = 0; }
  pl_close(f);
  if (b && size) *size = n;
  return b;
}
int pl_write_all(const char *path, const void *data, u32 n)
{
  char tmp[400];
  pl_file f;
  int rc;
  st_fmt(tmp, sizeof tmp, "%s.tmp", path);
  if (!(f = pl_open(tmp, 1))) return -1;
  rc = pl_write(f, data, n);
  pl_close(f);
  return rc ? -1 : pl_rename(tmp, path);
}

int pl_net_init(void) { return 0; }
int pl_net_blocked(void) { return 0; }
void pl_net_stop(int (*stopped)(void)) { g_stopped = stopped; }

static int ready(int s, short what, u32 ms) { struct pollfd p = { s, what, 0 }; int r = poll(&p, 1, (int)ms); return r == 0 ? -2 : r < 0 ? -1 : 0; }

int pl_connect(const char *host, u16 port, u32 timeout_ms, char *why, u32 whycap)
{
  struct addrinfo hint, *list, *a;
  char num[8];
  int s = -1, e = 0;
  memset(&hint, 0, sizeof hint);
  hint.ai_family = AF_INET; hint.ai_socktype = SOCK_STREAM;
  snprintf(num, sizeof num, "%u", port);
  if (getaddrinfo(host, num, &hint, &list)) { st_copy(why, whycap, "name lookup: name not found"); return -1; }
  for (a = list; a; a = a->ai_next) {
    socklen_t n = sizeof e;
    s = socket(AF_INET, SOCK_STREAM, 0);
    fcntl(s, F_SETFL, O_NONBLOCK);
    e = connect(s, a->ai_addr, a->ai_addrlen) ? errno : 0;
    if (e == EINPROGRESS) { e = ready(s, POLLOUT, timeout_ms) ? ETIMEDOUT : 0; if (!e) getsockopt(s, SOL_SOCKET, SO_ERROR, &e, &n); }
    if (!e) { fcntl(s, F_SETFL, 0); break; }
    close(s); s = -1;
  }
  freeaddrinfo(list);
  if (s < 0) st_fmt(why, whycap, "connection: error %d", e);
  return s;
}

int pl_listen_loopback(u16 port)
{
  struct sockaddr_in sa;
  int s = socket(AF_INET, SOCK_STREAM, 0), on = 1;
  memset(&sa, 0, sizeof sa);
  sa.sin_family = AF_INET; sa.sin_port = htons(port); sa.sin_addr.s_addr = htonl(INADDR_LOOPBACK);
  setsockopt(s, SOL_SOCKET, SO_REUSEADDR, &on, sizeof on);
  if (bind(s, (void *)&sa, sizeof sa) || listen(s, 8)) { close(s); return -1; }
  return s;
}
int pl_accept(int ls, u32 ms) { int r = ready(ls, POLLIN, ms); return r ? r : accept(ls, 0, 0); }
int pl_send(int s, const void *buf, u32 n)
{
  const char *p = buf;
  while (n) { ssize_t r = send(s, p, n, 0); if (r <= 0) return -1; p += r; n -= (u32)r; }
  return 0;
}
int pl_recv(int s, void *buf, u32 n, u32 ms) { int r = ready(s, POLLIN, ms); return r ? r : (int)recv(s, buf, n, 0); }
void pl_closesock(int s) { close(s); }
#endif
