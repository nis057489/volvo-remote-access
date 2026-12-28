#!/usr/bin/env python3
"""The car's service, through a stand-in for the VPN app, to the real server.  python tests/test_service.py [part of a name ...]

In tests the service's times are 20 times shorter: it notes that it is alive every 3 s, and sends every half second."""
import json
import os
import sys
import time

from harness import Server, Unit, Vpn, check, finish, until

TESTS = {}
def test(f): TESTS[f.__name__] = f; return f


def ready():
    s = Server(); v = Vpn(s.port); u = Unit(v.port); st = u.pair(s)
    check("paired", st["paired"] and st["name"] == "XC40", st)
    return s, v, u


@test
def pairing():
    s = Server(); v = Vpn(s.port); u = Unit(v.port)
    u.gps(57.7, 11.9); time.sleep(1); st = u.state()
    check("nothing is noted or sent before it is paired", not st["waiting"] and not v.asked and not u.linked()["want"], (st, v.asked))
    for address, code, why in (("", "12345678", "address"), ("example.com", "12345678", "numbers"), ("8.8.8.8", "12345678", "numbers"), ("10.0.0.1:99999", "12345678", "port"), ("10.0.0.1", "1234", "eight")):
        r = u.post("pair", address=address, code=code); check("refused: %s %s" % (address, code), not r["ok"] and why in r["error"], r)
    check("and nothing went out", not v.asked, v.asked)
    right = s.code(); wrong = "%08d" % ((int(right) + 1) % 10**8)
    u.post("pair", address="10.0.0.1", code=wrong); until(lambda: u.state()["pair_error"]); check("a wrong code", "code is wrong" in u.state()["pair_error"], u.state())
    v.say = b"503 not connected"; u.post("pair", address="10.0.0.1", code=right); until(lambda: "VPN" in u.state()["pair_error"]); check("no VPN", u.state()["pair_error"] == "The VPN is not connected.", u.state()); v.say = b"200 ok"
    u.post("pair", address="http://10.0.0.1:8090/", code=right); check("the right one", until(lambda: u.state()["paired"]), u.state())
    check("only ever through the tunnel, to the one address", set(v.asked) == {"CONNECT 10.0.0.1:8090 HTTP/1.1"}, set(v.asked))
    check("it reports by itself", until(lambda: s.car()["seen"]) and s.car()["app"] == "0.1.0-beta", s.car())
    u.end(); s.end()


@test
def reporting():
    s, v, u = ready()
    check("the screen is asked for the position", until(lambda: u.linked()["want"] == 1))
    u.gps(57.7, 11.9); check("where it is", until(lambda: s.car()["pos"]), s.car()); p = s.car()["pos"]
    check("to a metre", abs(p["lat"] - 57700000) <= 10 and abs(p["lon"] - 11900000) <= 10 and abs(p["t"] - time.time()) < 5, p)
    u.gps(-33.85, -151.2); until(lambda: s.car()["pos"]["lat"] < 0); p = s.car()["pos"]; check("south and west", abs(p["lat"] + 33850000) <= 10 and abs(p["lon"] + 151200000) <= 10, p)
    live = bytes(range(40)); u.raw(live, b"\x01" + bytes(13), bytes(31) + b"\xff")
    until(lambda: len(s.call("GET", "cars/1/raw")["blocks"]) == 3); b = {x["name"]: x["hex"] for x in s.call("GET", "cars/1/raw")["blocks"]}
    check("the values, byte for byte", b.get("live") == live.hex() and b.get("more") == "01" + "00" * 13 and b.get("settings") == "00" * 31 + "ff", b)
    check("the queue gets empty", until(lambda: u.state()["waiting"] == 0)); check("the tile", until(lambda: u.linked()["text"] == "Connected"), u.linked()["text"])
    for w in ("57.7", "5770", "10.0.0.1", "8090", json.load(open(os.path.join(u.data, "vra.json")))["token"][:12]): check("not in the log: " + w[:4] + "...", w not in u.log(), u.log())
    u.end(); s.end()


@test
def phone_gone():
    """the owner parks and walks off with the phone: the rest is told on the next trip, also if the unit is cut off meanwhile"""
    s, v, u = ready()
    u.gps(57.7, 11.9); until(lambda: s.car()["pos"]); v.say = b"504 no answer"
    before = s.call("GET", "cars/1/runs")["runs"][0]["last"]
    for i in range(1, 6): u.gps(57.7 + i / 1000, 11.9); time.sleep(0.5)
    check("offline is said", until(lambda: u.state()["offline"] and "does not answer" in u.state()["error"]), u.state()); check("on the tile too", until(lambda: u.linked()["text"] == "Offline"))
    time.sleep(6.5)                                        # signs of life while it is alone, and one saving
    f = os.path.join(u.data, "queue.txt"); check("written down", os.path.exists(f) and open(f).read().count('"pos"') >= 3, os.listdir(u.data)); u.kill()
    with open(f, "a") as q: q.write('{"b":"zz","n":1,"t":17')      # cut in half
    u.start(); check("still there after a restart", u.state()["waiting"] >= 5, u.state()); v.say = b"200 ok"
    check("all of it arrives", until(lambda: u.state()["waiting"] == 0 and not u.state()["offline"], 20) and s.car()["pos"]["lat"] > 57704000, (u.state(), s.car()))
    check("the file goes", until(lambda: not os.path.exists(f)), os.listdir(u.data))
    r = s.call("GET", "cars/1/runs")["runs"]; check("the server knows how long the first run went on", len(r) == 2 and r[-1]["last"] >= before + 5, (r, before))
    s.proc.kill(); s.proc.wait(); until(lambda: u.state()["offline"]); s.start(); check("a restart of the server is nothing", until(lambda: not u.state()["offline"], 20), u.state())
    u.end(); s.end()


@test
def destination():
    s, v, u = ready()
    s.call("POST", "cars/1/dest", name="Käse \"& Brot\" <b>", lat=57712345, lon=-11912345)
    check("it comes", until(lambda: u.state()["dest"] and u.state()["dest_name"] == "Käse \"& Brot\" <b>"), u.state()); check("on the tile", until(lambda: u.linked()["text"].startswith("To: K")), u.linked()["text"])
    check("nothing starts by itself", u.linked()["nav_seq"] == 0); i = u.state()["dest"]
    check("not another one", not u.post("dest", id=i + 1, go=1)["ok"]); u.post("dest", id=i, go=1); l = u.linked()
    check("handed to the navigation", l["nav_seq"] == 2 and abs(l["nav_lat"] - 57712345 * 3.6) < 4 and abs(l["nav_lon"] + 11912345 * 3.6) < 4, l); u.nav_done()
    check("said so", until(lambda: "Handed over" in u.get("state")["said"]), u.state()); check("the phone knows", until(lambda: s.car()["dest"] is None and s.car()["told"]["state"] == "started"), s.car())
    time.sleep(1.5); check("it does not come again", u.state()["dest"] == 0)
    s.call("POST", "cars/1/dest", name="Two", lat=1000000, lon=1000000); until(lambda: u.state()["dest"]); u.post("dest", id=u.state()["dest"], go=0); check("dismissed", until(lambda: s.car()["told"]["state"] == "dismissed") and u.linked()["nav_seq"] == 2, s.car())
    u.end(); s.end()


@test
def off_and_away():
    s, v, u = ready()
    u.post("on", on=0); check("off: the position is no longer asked for", until(lambda: not u.linked()["want"])); time.sleep(0.7); n = len(v.asked)
    u.gps(57.7, 11.9); time.sleep(1.5); check("and nothing is sent", len(v.asked) == n and u.state()["waiting"] == 0, u.state()); u.kill(); u.start(); check("also after a restart", not u.state()["on"]); u.post("on", on=1)
    u.gps(57.71, 11.9); check("on again", until(lambda: s.car()["pos"]), s.car())
    s.call("DELETE", "cars/1"); check("removed on the phone", until(lambda: "Pair it again" in u.state()["error"]), u.state())
    st = u.pair(s); check("paired anew", st["paired"] and until(lambda: s.car() and s.car()["seen"]), st); u.post("forget"); st = u.state(); check("forgotten", not st["paired"] and not st["host"] and "token\":\"\"" in open(os.path.join(u.data, "vra.json")).read(), st)
    u.end(); s.end()


for name, f in TESTS.items():
    if len(sys.argv) < 2 or any(a in name for a in sys.argv[1:]): print("--", name); f()
finish()
