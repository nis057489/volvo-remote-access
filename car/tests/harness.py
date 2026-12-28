"""harness.py - the real service of the car (the PC build), a stand-in for the VPN app's proxy, and the real server"""
import atexit
import http.cookiejar
import json
import mmap
import os
import shutil
import socket
import struct
import subprocess
import sys
import tempfile
import threading
import time
import urllib.error
import urllib.parse
import urllib.request

HERE = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SVC = os.path.join(HERE, "build", "host", "vrasvc.exe")
SERVER = os.path.join(HERE, "build", "host", "server.exe")
PASSWORD = "correct horse"
sys.path.insert(0, HERE)
sys.path.insert(0, os.path.join(HERE, "tests"))
failed, count = [], 0


def check(name, ok, detail=""):
    global count
    count += 1
    if not ok:
        failed.append(name)
    print("%s  %s%s" % ("ok  " if ok else "FAIL", name, "" if ok else "  -> %s" % (str(detail)[:600],)), flush=True)
    return ok


def finish():
    print("%d checks, %d failed%s" % (count, len(failed), ": " + "; ".join(failed) if failed else ""), flush=True)
    os._exit(1 if failed else 0)


def free_port():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


def until(what, seconds=12):
    end = time.time() + seconds
    while time.time() < end:
        if what(): return True
        time.sleep(0.05)
    return bool(what())


class Server:
    """the real one, as it runs in Docker; and a phone that is signed in to it"""
    def __init__(self):
        self.dir, self.port, self.proc = tempfile.mkdtemp(prefix="vra-server-"), free_port(), None
        atexit.register(lambda: self.proc and self.proc.kill())
        self.phone = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
        self.start()
        self.call("POST", "login", password=PASSWORD)

    def start(self):
        self.proc = subprocess.Popen([SERVER], env=dict(os.environ, PASSWORD=PASSWORD, DATA=self.dir, LISTEN="127.0.0.1:%d" % self.port), stderr=subprocess.DEVNULL)
        def up():
            try: urllib.request.urlopen("http://127.0.0.1:%d/api/health" % self.port, timeout=5).read(); return True
            except OSError: return False
        if not until(up): raise SystemExit("the server does not start")

    def call(self, method, path, **body):
        r = urllib.request.Request("http://127.0.0.1:%d/api/%s" % (self.port, path), method=method, data=json.dumps(body).encode() if method == "POST" else None, headers={"Content-Type": "application/json"})
        with self.phone.open(r, timeout=20) as a: return json.loads(a.read())

    def code(self, name="XC40"): return self.call("POST", "pair", name=name)["code"]
    def car(self): c = self.call("GET", "cars")["cars"]; return c[-1] if c else None
    def end(self): self.proc.kill(); self.proc.wait(); shutil.rmtree(self.dir, ignore_errors=True)


class Vpn:
    """the VPN app's proxy: CONNECT, then straight through to the server on this PC, whatever address of the tunnel is asked for"""
    def __init__(self, port_there):
        self.there, self.say, self.asked = port_there, b"200 Connected", []
        self.s = socket.socket(); self.s.bind(("127.0.0.1", 0)); self.s.listen(20); self.port = self.s.getsockname()[1]
        threading.Thread(target=self.run, daemon=True).start()

    def run(self):
        while True:
            c, _ = self.s.accept()
            threading.Thread(target=self.one, args=(c,), daemon=True).start()

    def one(self, c):
        q = b""
        while b"\r\n\r\n" not in q:
            d = c.recv(1000)
            if not d: c.close(); return
            q += d
        self.asked.append(q.split(b"\r\n")[0].decode())
        o = None
        if self.say.startswith(b"200"):
            try: o = socket.create_connection(("127.0.0.1", self.there), timeout=5)
            except OSError: pass
        c.sendall(b"HTTP/1.1 " + (self.say if o or not self.say.startswith(b"200") else b"504 Nothing answers there") + b"\r\n\r\n")
        if not o: c.close(); return
        def pump(a, b):
            try:
                while True:
                    d = a.recv(65536)
                    if not d: break
                    b.sendall(d)
            except OSError: pass
            for x in (a, b):
                try: x.shutdown(socket.SHUT_RDWR)
                except OSError: pass
        threading.Thread(target=pump, args=(o, c), daemon=True).start(); pump(c, o)


class Unit:
    """a folder in place of the unit's drives, the service in it, and the screen's half of core/link.h"""
    LINK = struct.Struct("<IIIiiII88sIiiIII64sI")
    NAMES = "want gps_state gps_seq lat lon raw_seq raw_have raw nav_seq nav_lat nav_lon nav_done nav_ok tile_seq text beat".split()
    AT = dict(zip(NAMES, (0, 4, 8, 12, 16, 20, 24, 28, 116, 120, 124, 128, 132, 136, 140, 204)))

    def __init__(self, vpn=1):
        self.vpn, self.proc = vpn, None
        atexit.register(lambda: self.proc and self.proc.kill())
        self.root = tempfile.mkdtemp(prefix="vra-unit-")
        self.data = os.path.join(self.root, "HDD3", "Qt", "0x000000E2", "data")
        os.makedirs(os.path.join(self.root, "HDD3", "Qt", "0x000000E2", "app"))
        self.port = free_port()
        self.link_name = "/tmp/vra%d" % self.port              # posix.c maps a file; short: the service takes 79 letters
        with open(self.link_name, "w+b") as f:
            f.truncate(self.LINK.size)
            self.link = mmap.mmap(f.fileno(), self.LINK.size)
        self.start()

    def start(self):
        self.proc = subprocess.Popen([SVC, "--root", self.root, "--port", str(self.port), "--server", "test", "--vpn", str(self.vpn), "--link", self.link_name], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        def up():
            try: self.get("log"); return True
            except OSError: return False
        if not until(up): raise SystemExit("the service does not answer")

    def kill(self): self.proc.kill(); self.proc.wait()
    def end(self): self.kill(); self.link.close(); os.remove(self.link_name); shutil.rmtree(self.root, ignore_errors=True)
    def log(self): return open(os.path.join(self.data, "vra.log"), encoding="utf-8", errors="replace").read()

    def call(self, method, path, **q):
        url = "http://127.0.0.1:%d/api/%s" % (self.port, path) + ("?" + urllib.parse.urlencode(q) if q else "")
        try:
            with urllib.request.urlopen(urllib.request.Request(url, method=method), timeout=20) as r: return json.loads(r.read())
        except urllib.error.HTTPError as e: return dict(json.loads(e.read()), http=e.code)

    def get(self, path, **q): return self.call("GET", path, **q)
    def post(self, path, **q): return self.call("POST", path, **q)
    def state(self): return self.get("state")

    def pair(self, server, address="10.0.0.1"):
        r = self.post("pair", address=address, code=server.code())
        if not r["ok"]: return dict(self.state(), pair_error=r["error"])
        until(lambda: self.state()["pair"] != "busy")
        return self.state()

    # the screen's half
    def linked(self):
        d = dict(zip(self.NAMES, self.LINK.unpack(self.link[:self.LINK.size])))
        d["text"] = d["text"].split(b"\0")[0].decode()
        return d

    def _put(self, seq, write):
        a = self.AT[seq]; n = struct.unpack("<I", self.link[a:a + 4])[0]
        self.link[a:a + 4] = struct.pack("<I", n + 1); write(); self.link[a:a + 4] = struct.pack("<I", n + 2)

    def gps(self, lat, lon):
        def w(): self.link[12:20] = struct.pack("<ii", round(lat * 3600000), round(lon * 3600000))
        self._put("gps_seq", w)

    def raw(self, live=bytes(40), more=bytes(14), settings=bytes(32), have=7):
        def w(): self.link[24:28] = struct.pack("<I", have); self.link[28:114] = live + more + settings
        self._put("raw_seq", w)

    def nav_done(self, ok=1):
        self.link[132:136] = struct.pack("<I", ok); self.link[128:132] = struct.pack("<I", self.linked()["nav_seq"])
