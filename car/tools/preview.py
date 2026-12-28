#!/usr/bin/env python3
"""See and use the app on a PC: its real screen in a window and the real service behind it.

    python build.py host           once, and after changing the service
    python tools/preview.py        [--half] [--fresh]

  --half      the half screen (748 x 397, the free part of the app's place on the home screen) and not the full one
  --fresh     forget the settings of the preview
  H in the window changes between the two sizes. Needs PySide6 (pip install PySide6-Essentials)."""
import os
import shutil
import subprocess
import sys

HERE = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
ROOT = os.path.join(HERE, "build", "preview", "unit")
SVC = os.path.join(HERE, "build", "host", "vrasvc.exe")
sys.path.insert(0, HERE)


def main():
    if not os.path.isfile(SVC):
        sys.exit("build the PC service first: python build.py host")
    try:
        from PySide6.QtCore import QUrl
        from PySide6.QtGui import QGuiApplication, QKeySequence, QShortcut
        from PySide6.QtQuick import QQuickView
    except ImportError:
        sys.exit("the preview needs PySide6: pip install PySide6-Essentials")
    if "--fresh" in sys.argv:
        shutil.rmtree(ROOT, ignore_errors=True)
    os.makedirs(os.path.join(ROOT, "HDD3", "Qt", "0x000000E2", "app"), exist_ok=True)
    service = subprocess.Popen([SVC, "--root", ROOT], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    try:
        app = QGuiApplication(sys.argv[:1])
        view = QQuickView()
        view.setTitle("Volvo Remote Access - preview on a PC")
        view.setResizeMode(QQuickView.ResizeMode.SizeRootObjectToView)
        view.setSource(QUrl.fromLocalFile(os.path.join(HERE, "qml", "main.qml")))
        if view.errors():
            sys.exit("\n".join(e.toString() for e in view.errors()))

        def size(half):
            view.rootObject().setProperty("layoutState", 3 if half else 4)
            view.resize(748, 397 if half else 856)
        size("--half" in sys.argv)
        view.rootObject().fullScreenAsked.connect(lambda: size(False))
        QShortcut(QKeySequence("H"), view).activated.connect(lambda: size(view.rootObject().property("layoutState") == 4))
        view.show()
        app.exec()
    finally:
        service.kill()


if __name__ == "__main__":
    main()
