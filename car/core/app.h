/* app.h - the service of Volvo Remote Access: notes what the car does and sends it to the owner's own server, through the VPN app */
#pragma once
#include "util/util.h"
#include "link.h"

#define APP_ID "0x000000E2"
#define API_PORT 47151
#define VPN_PORT 47150                                /* the proxy of the VPN app, https://github.com/nis057489/sensusvpn */
#define SERVER_PORT 8090                              /* unless another one is typed */

extern char g_app[300], g_data[300];                  /* the app's folder and the one for its data, without a \ at the end */
extern link_block *g_link;

/* ---- queue.c: what has been noted and not yet been taken by the server; kept on the disk while it cannot be sent ---- */
void queue_start(u32 keep_ms);                               /* reads what an earlier run left */
void queue_add(const char *kind, const char *more);   /* more: further members, such as ",\"id\":5", or "" */
u32 queue_count(void);
u32 queue_batch(st_buf *b, u32 *last);                /* the oldest ones, with commas between them; how many. last: for queue_taken */
void queue_taken(u32 last);                           /* the server has all up to this one */
void queue_keep(int now);                             /* writes them down if there is something new; now 0: at most once a minute */
void queue_clear(void);

/* ---- net.c ---------------------------------------------------------------------------------------------- */
/* A POST with JSON through the VPN app's proxy: the HTTP status, or -1 with the reason in err. token 0: none */
int net_post(u16 vpn, const char *host, u16 port, const char *path, const char *token, const char *body, u32 len, st_buf *out, char *err, u32 errcap);

/* ---- car.c ---------------------------------------------------------------------------------------------- */
void car_start(int test, u16 vpn);
void car_state_json(st_buf *b);
/* 0: done, else why not */
const char *car_pair(const char *address, const char *code);      /* begins it; car_state_json tells what comes of it */
const char *car_forget(void);
const char *car_on(int on);                           /* note and send, or neither */
const char *car_dest(u32 id, int go);                 /* the destination from the phone: start the navigation, or leave it */

int api_serve(u16 port);
int api_take_over(u16 port);                          /* 1: the service of another version ran, and ends */
