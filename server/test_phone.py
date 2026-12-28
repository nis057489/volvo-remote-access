#!/usr/bin/env python3
"""The phone app in a real browser, in front of the real server; pictures in car/build/look. Needs playwright with chromium.  python test_phone.py"""
import os
import struct
import sys
import time

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(os.path.dirname(HERE), "car", "tests"))
import base64  # noqa: E402

import harness  # noqa: E402
from harness import Server, check, finish  # noqa: E402
from playwright.sync_api import expect, sync_playwright  # noqa: E402

out = os.path.join(harness.HERE, "build", "look"); os.makedirs(out, exist_ok=True)
GREY = base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mM8c+bMfwAGgAL+3cvD5QAAAABJRU5ErkJggg==")
srv = Server(); base = "http://127.0.0.1:%d/" % srv.port
now = int(time.time())


def report(token, *items):
    import json, urllib.request
    for i, x in enumerate(items): x.setdefault("b", "aa"); x.setdefault("n", report.n + i + 1)
    report.n += len(items)
    r = urllib.request.Request(base + "api/car/report", method="POST", data=json.dumps({"app": "0.1.0", "now": int(time.time()), "items": items}).encode(), headers={"Authorization": "Bearer " + token})
    return json.loads(urllib.request.urlopen(r).read())
report.n = 0


with sync_playwright() as p:
    b = p.chromium.launch()
    c = b.new_context(viewport={"width": 390, "height": 844}, device_scale_factor=2, locale="en-SE", has_touch=True, is_mobile=True)
    page = c.new_page(); page.set_default_timeout(8000); errors = []
    page.on("pageerror", lambda e: errors.append(str(e))); page.on("console", lambda m: errors.append(m.text) if m.type == "error" and "401" not in m.text and "403" not in m.text else None)
    page.route("https://tile.openstreetmap.org/**", lambda r: r.fulfill(content_type="image/png", body=GREY))
    def see(name):
        page.wait_for_timeout(350); page.screenshot(path=os.path.join(out, "phone-" + name + ".png"))
        wide = page.evaluate("[...document.querySelectorAll('#app *:not(#map *), #login *')].filter(e => e.getClientRects().length && (e.getBoundingClientRect().right > innerWidth + 1 || e.getBoundingClientRect().left < -1)).map(e => e.outerHTML.slice(0, 90))")
        check(name + ": nothing outside the screen", not wide, wide)
    def shows(name, text, ms=12000):
        try: expect(page.get_by_text(text).first).to_be_visible(timeout=ms); check(name, True)
        except AssertionError: check(name, False, page.inner_text("body"))
    page.goto(base); page.fill("#password", "wrong"); page.click("text=Sign in"); shows("a wrong password", "That is not the password"); see("login")
    page.fill("#password", harness.PASSWORD); page.click("text=Sign in"); shows("signed in", "No car yet"); see("empty")
    page.click("text=Add a car"); page.fill("#car-name", "XC40 <b>x</b>"); page.click("text=Show a code"); code = page.inner_text(".code"); check("eight digits", code.isdigit() and len(code) == 8, code); see("code")
    import json, urllib.request
    token = json.loads(urllib.request.urlopen(urllib.request.Request(base + "api/car/pair", data=json.dumps({"code": code}).encode())).read())["token"]
    shows("the phone sees that the car is paired", "The car has not reported yet"); check("a name is no markup", page.inner_text("#sheet h2") == "XC40 <b>x</b>", page.inner_text("#sheet"))
    t0 = now - 7200; lon = 11900000; way = [{"k": "start", "t": t0, "app": "0.1.0-beta"}, {"k": "pos", "t": t0, "lat": 57700000, "lon": lon}]
    for i in range(60): way.append({"k": "pos", "t": t0 + 20 + i * 10, "lat": 57700000 + i * 700 + (i % 7) * 300, "lon": lon + i * 2350})
    way += [{"k": "beat", "t": t0 + 620 + i * 60, "view": 1} for i in range(20)]
    live = struct.pack("<H", 412) + bytes(34) + struct.pack("<I", 50); report(token, *way, {"k": "raw", "t": t0 + 600, "live": live.hex(), "more": "0102020202" + "0101010101" + "06000000", "set": ""}); page.reload()
    shows("parked", "Parked since today") if time.localtime(t0).tm_mday == time.localtime().tm_mday else None; see("parked")
    page.click("nav >> text=Settings"); page.click("text=Values from the car"); shows("the values", "Raw numbers, for finding out more"); check("the raw numbers are folded away", page.get_by_text("Live values").is_hidden()); see("values"); page.click("summary"); shows("the raw numbers", "Live values"); see("raw")
    page.click("[aria-pressed] >> nth=0"); page.select_option("#v-type", "u16"); page.fill("#v-scale", "0,1"); page.press("#v-scale", "Tab"); page.select_option("#v-key", "fuel"); shows("read as such", "41.2"); page.click("button.main >> text=Save"); shows("identified", "Fuel: live 0, 2 bytes")
    page.click(".card:has-text('Doors, windows') [aria-pressed] >> nth=0"); page.select_option("#v-type", "u8"); page.fill("#v-scale", "1"); page.select_option("#v-key", "door_fl"); page.click("button.main >> text=Save"); shows("the door too", "Driver’s door: more 0"); see("identified")
    page.click("nav >> text=Car"); shows("fuel", "41.2 l"); shows("an open door", "driver’s door"); shows("the others closed", "the other doors, tailgate, windows, sunroof"); shows("range", "50 km"); see("car")
    page.click("nav >> text=Trips"); shows("a trip", "10.6 km"); see("trips"); page.click(".trip"); shows("on the map", "Hide the trip"); check("a line", page.locator("#map .leaflet-overlay-pane path").count() == 1); see("trip"); page.click("text=Hide the trip")
    page.click("text=Send destination"); check("no place yet", page.locator("button.main", has_text="Send").is_disabled()); page.click("#map", position={"x": 120, "y": 120}); page.fill("#place-name", "Beach"); page.wait_for_timeout(300); see("placing"); page.click("button.main >> text=Send")
    shows("it waits", "Waiting for the car"); d = report(token)["dest"]; check("the car gets it", d["name"] == "Beach" and 57e6 < d["lat"] < 58e6 and 11e6 < d["lon"] < 13e6, d); see("waiting")
    report(token, {"b": "bb", "k": "dest", "t": now, "id": d["id"], "go": True}); shows("the car has taken it", "navigation asked for in the car")
    page.click("nav >> text=Settings"); page.click("text=How long it stays online"); shows("how long after parking", "After parking"); check("counted", "19 min" in page.inner_text("table"), page.inner_text("table")); see("runs")
    page.click("text=← Settings"); see("settings"); srv.proc.kill(); srv.proc.wait(); page.click("nav >> text=Car"); page.wait_for_timeout(10500); shows("the server is gone", "The server does not answer"); see("offline"); srv.start(); page.wait_for_timeout(10500); check("and back", page.locator("#offline").is_hidden())
    page.emulate_media(color_scheme="dark"); see("dark"); page.set_viewport_size({"width": 1200, "height": 800}); page.wait_for_timeout(300); see("wide")
    page.click("nav >> text=Settings"); page.click("text=Sign out"); page.locator("#login").wait_for(); check("signed out", True)
    errors = [e for e in errors if "ERR_CONNECTION" not in e]; check("no errors in the browser", not errors, errors)
    b.close()
srv.end(); finish()
