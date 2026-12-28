#!/usr/bin/env python3
"""The real screens in front of the real service and server; pictures in build/look. Needs PySide6.  python tests/test_screens.py"""
import os

from harness import HERE, Server, Unit, Vpn, check, finish
from screenkit import Screen, lacking

out = os.path.join(HERE, "build", "look"); os.makedirs(out, exist_ok=True)
check("nothing the unit's Qt 5.1 lacks", not lacking(), lacking())
srv = Server(); v = Vpn(srv.port); u = Unit(v.port); s = Screen(u, True, out)
def sane(name): s.wait(0.2); s.picture(name); check(name + ": nothing outside the screen", not s.narrow(), s.narrow())
def typed(text):
    for c in text: s.tap("key:" + c, 0.02)
def shows(i): return s.find("typed:%d" % i).property("text")
def state(): i = s.find("state"); return i and i.property("text")

s.until(lambda: s.find("pair")); sane("welcome-half"); s.place(False); sane("welcome")
s.tap("pair"); s.until(lambda: s.find("field:0")); sane("pair-server"); typed("10.0.0.11"); s.tap("key:DEL"); check("typed", shows(0) == "10.0.0.1|", shows(0)); s.tap("key:NEXT")
check("then the code", s.says("eight digits")); code = srv.code(); typed("%08d" % ((int(code) + 1) % 10**8)); sane("pair-code"); s.tap("key:NEXT")
check("a wrong code", s.until(lambda: s.says("code is wrong")) and shows(1) == "|", s.texts()); sane("pair-wrong"); typed(code); s.tap("key:NEXT")
check("connected", s.until(lambda: state() == "Connected"), s.texts()); s.core.setProperty("toast", ""); u.gps(57.7, 11.9); u.raw(b"\1" * 40)
check("what it gets", s.until(lambda: s.says("knows where it is") and s.says("gives its values")), s.texts()); s.until(lambda: s.says("just now as XC40")); sane("status"); s.place(True); s.wait(0.3); sane("status-half"); s.place(False)
srv.call("POST", "cars/1/dest", name="A place with quite a long name in it", lat=57712345, lon=11912345); check("a destination", s.until(lambda: s.find("go")), s.texts()); sane("destination"); s.place(True); s.wait(0.3); sane("destination-half"); s.place(False)
s.tap("go"); u.nav_done(); check("started", s.until(lambda: s.says("Handed over to the car's navigation")) and s.until(lambda: not s.find("go")), s.texts()); s.core.setProperty("toast", "")
v.say = b"503 no"; check("offline, and why", s.until(lambda: state() == "Offline" and s.says("The VPN is not connected") and s.says("notes wait")), s.texts()); sane("offline"); v.say = b"200 ok"; s.until(lambda: state() == "Connected")
s.tap("settings"); s.until(lambda: s.find("server")); sane("settings"); s.tap("switch"); check("off", s.until(lambda: not u.state()["on"])); s.tap("back"); check("and says so", s.until(lambda: state() == "Switched off"), s.texts()); sane("off"); s.tap("on"); check("on", s.until(lambda: state() == "Connected"), s.texts())
s.tap("settings"); s.tap("forget"); check("disconnecting asks once more", u.state()["paired"] and s.until(lambda: s.says("Tap again"))); s.tap("forget"); check("disconnected", s.until(lambda: s.find("pair")) and not u.state()["paired"], s.texts())
check("the screen knows its version", s.core.property("version_") in open(os.path.join(HERE, "app.conf")).read() and s.core.property("old_") is False)
check("no warnings from the QML", not s.warnings, s.warnings[:6])
u.end(); srv.end(); finish()
