/* link.h - what the two programs of the app tell each other, in a block of shared memory.
 *
 * Only the view can ask the unit for its position, its signals and its tile: the unit knows an app by the run its view was
 * started with. The service does everything else. Numbers that belong together are guarded by a counter that is odd
 * while they are being written. */
#pragma once

#define LINK_MAP L"VolvoRemoteLink"
#define LINK_LOAD(p) __atomic_load_n(&(p), __ATOMIC_ACQUIRE)
#define LINK_STORE(p, v) __atomic_store_n(&(p), (v), __ATOMIC_RELEASE)

enum { GPS_OFF, GPS_ASKED, GPS_MISSING };
/* The unit's own blocks of car values, byte for byte. Their fields have no names, so the server gets all of it and the owner finds out there
 * which is which. The third is made of eleven settings, see signals.cpp. */
enum { RAW_LIVE = 40, RAW_MORE = 14, RAW_SET = 32, RAW_ALL = RAW_LIVE + RAW_MORE + RAW_SET };
enum { HAVE_LIVE = 1, HAVE_MORE = 2, HAVE_SET = 4 };

typedef struct {
  unsigned want;                            /* service: 1 while the position and the signals are wanted */
  unsigned gps_state;                       /* view: GPS_... */
  unsigned gps_seq;                         /* view: grows with each position */
  int gps_lat, gps_lon;                     /* view: thousandths of an arcsecond, as the unit gives them */
  unsigned raw_seq;                         /* view: grows with each change */
  unsigned raw_have;                        /* view: HAVE_... */
  unsigned char raw[88];                    /* view: RAW_ALL bytes, live, more and set one after the other */
  unsigned nav_seq;                         /* service: grows with each destination for the car's navigation */
  int nav_lat, nav_lon;                     /* service: thousandths of an arcsecond */
  unsigned nav_done, nav_ok;                /* view: the nav_seq it has handed over, and whether the unit took it */
  unsigned tile_seq;                        /* service: grows with each new text */
  char tile_text[64];                       /* service: UTF-8; "" for only the app's name */
  unsigned view_beat;                       /* view: the unit's clock, twice a second, also while something else is on the screen */
} link_block;
