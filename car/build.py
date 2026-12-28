#!/usr/bin/env python3
"""Build Volvo Remote Access for the Sensus head unit.

  python build.py host      the service as a program for this PC, and the server (needs Go), for the tests and the preview
  python build.py ihu       the two programs for the head unit
  python build.py package   build/pkg: the app folder as it sits on the unit
  python build.py car <XX>  build/car: a VBF for a USB stick; XX = version letters, higher every time
  python build.py repo <folder>   puts the package into a Homebrew repository, with SPAppstore's repo-tool.py
  python build.py all       host + package

Needs Python and `pip install ziglang` (zig is the compiler, linker and archiver)."""
import glob
import os
import re
import shutil
import subprocess
import sys
from concurrent.futures import ThreadPoolExecutor

HERE = os.path.dirname(os.path.abspath(__file__))
SDK = os.path.join(HERE, "ihu", "openihu")
OUT = os.path.join(HERE, "build")
PART = os.environ.get("VRA_PART", "31667039")               # the unit's Gracenote part; some cars have another, 32218469 for one
CONF = os.path.join(HERE, "app.conf")
CORE = sorted(glob.glob(os.path.join(HERE, "core", "**", "*.c"), recursive=True))
# on Linux and macOS posix.c stands in for all the Windows files of platform/
PC = CORE if os.name == "nt" else [f for f in CORE if os.sep + "platform" + os.sep not in f or f.endswith("posix.c")]
HEADERS = glob.glob(os.path.join(HERE, "core", "**", "*.h"), recursive=True)
INC = ["-I", os.path.join(HERE, "core")]
WARN = ["-Wall", "-Wextra", "-Wno-missing-field-initializers"]
VIEW = [os.path.join(HERE, "view", f) for f in ("main.cpp", "shell.cpp", "unit.cpp", "signals.cpp", "stick_logs.cpp")]

sys.path.insert(0, os.path.join(HERE, "ihu"))
import manifest  # noqa: E402
import toolchain  # noqa: E402


def version():
    c = manifest.read_conf(CONF)
    return c["VersionName"], int(c["Version"])


def flags():
    name, code = version()
    return ['-DST_VERSION="%s"' % name, "-DST_VERSION_CODE=%d" % code, '-DST_BUILD_W=L"%s"' % name]


def compile_all(cc, opts, srcs, objdir, label, also=()):
    """compiles what is newer than its object; returns the objects"""
    os.makedirs(objdir, exist_ok=True)
    newest = max(os.path.getmtime(f) for f in list(also) + [toolchain.__file__])
    todo, objs, failed = [], [], []
    for src in srcs:
        obj = os.path.join(objdir, os.path.splitext(os.path.basename(src))[0] + ".o")
        objs.append(obj)
        if not os.path.isfile(obj) or max(newest, os.path.getmtime(src)) > os.path.getmtime(obj):
            todo.append((src, obj))
    if todo:
        print("compiling %d file(s) for %s" % (len(todo), label), flush=True)

    def one(job):
        r = subprocess.run(cc + opts + ["-c", "-o", job[1], job[0]], capture_output=True, text=True)
        if r.returncode:
            failed.append(os.path.basename(job[0]) + "\n" + r.stderr.strip())
        elif r.stderr.strip():
            print(r.stderr.strip())
    with ThreadPoolExecutor(os.cpu_count() or 4) as pool:
        list(pool.map(one, todo))
    if failed:
        sys.exit("FAILED:\n" + "\n".join(failed))
    return objs


def host():
    out = os.path.join(OUT, "host")
    cc = toolchain.zig("cc")
    cpu = "-mcpu=baseline"                                   # for any PC, not only the one it is built on
    objs = compile_all(cc, [cpu, "-O2", "-g"] + WARN + INC + flags(), PC, os.path.join(out, "core"), "the PC", HEADERS + [CONF])
    exe = os.path.join(out, "vrasvc.exe")
    toolchain.run_rsp(cc, [cpu, "-o", exe] + objs + (["-lws2_32"] if os.name == "nt" else ["-lpthread"]), out)
    print("built", exe)
    subprocess.check_call(["go", "build", "-o", os.path.join(out, "server.exe"), "."], cwd=os.path.join(os.path.dirname(HERE), "server"))      # for the tests
    return exe


def ihu():
    out = os.path.join(OUT, "ihu")
    tc = toolchain.Ihu(SDK, out)
    tc.imports("coredll", [os.path.join(SDK, "spec", "coredll.spec"), os.path.join(HERE, "ihu", "coredll_home.spec")])
    tc.imports("ws2", [os.path.join(HERE, "ihu", "ws2.spec")], prelude='#include "ihu_ws2_types.h"')
    tc.cxx_imports("qt", os.path.join(HERE, "view", "qt.imports"))
    tc.cxx_imports("qtcore", os.path.join(HERE, "view", "qtcore.imports"))
    objs = compile_all(tc.cc, tc.cflags + INC + WARN + ["-DST_IHU", "-I", os.path.join(HERE, "ihu")] + flags(), CORE, os.path.join(out, "core"), "the IHU", HEADERS + [CONF])
    vh = glob.glob(os.path.join(HERE, "view", "*.h")) + [os.path.join(HERE, "core", "link.h"), CONF]
    cxx = tc.cflags + tc.cxxflags + ["-Wall", "-I", os.path.join(HERE, "view")] + flags()
    objs += compile_all(tc.cxx, cxx, [os.path.join(HERE, "view", "svc_qt.cpp")], os.path.join(out, "svc"), "the IHU (service registration)", vh)
    svc = tc.link("VolvoRemoteService.exe", objs, ["coredll", "ws2", "qtcore"])
    view = tc.link("VolvoRemote.exe", compile_all(tc.cxx, cxx, VIEW, os.path.join(out, "view"), "the IHU (view)", vh), ["coredll", "qt"])
    return svc, view


def package():
    svc, view = ihu()
    pkg = os.path.join(OUT, "pkg")
    shutil.rmtree(pkg, ignore_errors=True)
    shutil.copytree(os.path.join(HERE, "qml"), os.path.join(pkg, "qml"))
    for f in glob.glob(os.path.join(HERE, "assets", "*.png")):
        shutil.copy(f, pkg)
    for f in (svc, view, os.path.join(HERE, "LICENSE.md"), os.path.join(HERE, "THIRD-PARTY.md")):
        shutil.copy(f, pkg)
    shutil.copytree(os.path.join(HERE, "licenses"), os.path.join(pkg, "licenses"))
    manifest.write_manifest(manifest.read_conf(CONF), os.path.join(pkg, "ManifestFile.ini"))
    size = sum(os.path.getsize(os.path.join(r, f)) for r, _, fs in os.walk(pkg) for f in fs)
    print("package folder %s (%d kB)" % (pkg, size // 1024))
    return pkg


def car(letters):
    if not re.fullmatch("[A-Z]{2}", letters):
        sys.exit("the version letters are two capitals: AA, AB, ...")
    pkg, out = package(), os.path.join(OUT, "car")
    lzss = os.path.join(OUT, "lzss.exe" if os.name == "nt" else "lzss")
    subprocess.check_call(toolchain.zig("cc") + ["-O2", "-w", "-o", lzss, os.path.join(HERE, "tools", "lzss.c")])
    shutil.rmtree(out, ignore_errors=True)
    subprocess.check_call([sys.executable, os.path.join(HERE, "tools", "deploy-vbf.py"), "pack", pkg, out, "--lzss", lzss,
                           "--part", PART, "--sw-version", letters, "--app-version", version()[0]])


def repo(folder):
    tool = os.path.join(os.path.dirname(HERE), "SPAppstore", "tools", "repo-tool.py")
    subprocess.check_call([sys.executable, tool, "add", folder, package(), "--version", version()[0], "--author", "nis057489", "--ihu", "3.0,3.2",
                           "--summary", "Beta. Where the car is parked, its trips and values, on a server of your own. Not yet tried in a car."])
    subprocess.check_call([sys.executable, tool, "check", folder])


if __name__ == "__main__":
    cmd = sys.argv[1] if len(sys.argv) > 1 else "all"
    if cmd == "host": host()
    elif cmd == "ihu": ihu()
    elif cmd == "package": package()
    elif cmd == "car" and len(sys.argv) == 3: car(sys.argv[2])
    elif cmd == "repo" and len(sys.argv) == 3: repo(sys.argv[2])
    elif cmd == "all": host(); package()
    else: sys.exit(__doc__)
