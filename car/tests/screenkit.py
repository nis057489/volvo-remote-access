"""screenkit.py - the real screens, off the screen, in front of the real service"""
import os
import re
import sys

os.environ.setdefault("QT_QPA_PLATFORM", "offscreen")
if os.name == "nt": os.environ.setdefault("QT_QPA_FONTDIR", r"C:\Windows\Fonts")
os.environ.setdefault("QT_LOGGING_RULES", "qt.qpa.*=false")
try:
    from PySide6.QtCore import QEventLoop, QPoint, QPointF, Qt, QTimer, QUrl
    from PySide6.QtGui import QFont, QGuiApplication
    from PySide6.QtQuick import QQuickView
    from PySide6.QtTest import QTest
except ImportError:
    print("not run: needs PySide6 (pip install PySide6-Essentials)")
    sys.exit(1)

from harness import HERE, check  # noqa: E402

QML = os.path.join(HERE, "qml")
# what the unit's Qt 5.1 lacks. Naming any of the first line stops the whole screen from loading; the second is JavaScript that came later
LACKING = re.compile(r"\bdrag\s*[.{]|\bDrag\b|\bDropArea\b|import QtQuick 2\.[1-9]|import Qt(?!Quick 2\.0)|\bCanvas\b|\bmipmap\b|\b(left|right|top|bottom)?[pP]adding:"
                     r"|=>|`|\blet\s+\w+\s*=|\bconst\s+\w|\.(includes|startsWith|endsWith|repeat|padStart|padEnd|find|findIndex|fill|entries|values)\(|Object\.(assign|values|entries)|Number\.is|Math\.(sign|trunc|log10|hypot)|\bfor\s*\([^;)]* of ")


def lacking():
    out = []
    for f in sorted(os.listdir(QML)):
        if f.endswith((".qml", ".js")):
            for n, line in enumerate(open(os.path.join(QML, f), encoding="utf-8"), 1):
                m = LACKING.search(re.sub(r'"(\\.|[^"\\])*"', '""', line if "import" in line else line.split("//")[0]))
                if m:
                    out.append("%s:%d %s" % (f, n, m.group(0)))
    return out


class Screen:
    def __init__(self, unit, tile=False, pictures=None):
        self.app = QGuiApplication.instance() or QGuiApplication([])
        self.app.setFont(QFont("Segoe UI" if os.name == "nt" else "Open Sans"))      # a plain font, about as wide as the unit's; without this it is the first in the folder
        self.warnings, self.pictures = [], pictures
        self.view = QQuickView()
        self.view.engine().warnings.connect(lambda w: self.warnings.extend(x.toString() for x in w))
        self.view.setSource(QUrl.fromLocalFile(os.path.join(QML, "main.qml")))
        if self.view.errors():
            raise SystemExit("\n".join(e.toString() for e in self.view.errors()))
        self.plane = self.view.rootObject()
        self.core = [c for c in self.plane.childItems() if c.property("base") is not None][0]
        self.core.setProperty("base", "http://127.0.0.1:%d/api/" % unit.port)
        self.place(tile)
        self.view.show()

    def place(self, tile):
        """where the unit puts the app: its place on the home screen, or full screen"""
        for k, v in dict(safeX=10, safeY=84, safeWidth=748, safeHeight=576 if tile else 856, touchY=263 if tile else 84, layoutState=3 if tile else 4).items():
            self.plane.setProperty(k, v)

    def wait(self, s):
        loop = QEventLoop()
        QTimer.singleShot(int(s * 1000), loop.quit)
        loop.exec()

    def until(self, what, seconds=15):
        for _ in range(int(seconds * 10)):
            if what():
                return True
            self.wait(0.1)
        return bool(what())

    def items(self, root=None):
        todo = [root or self.plane]
        while todo:
            i = todo.pop()
            if i.isVisible() and i.opacity() > 0:
                yield i
                todo += i.childItems()

    def find(self, name):
        """the item with this objectName or label, the topmost of them"""
        got = [i for i in self.items() if i.objectName() == name or i.property("label") == name]
        return got[0] if got else None

    def texts(self):
        return [i.property("text") for i in self.items() if isinstance(i.property("text"), str) and i.property("font") is not None]

    def says(self, words):
        return any(words in t for t in self.texts())

    def spot(self, i, dx=None):
        p = i.mapToScene(QPointF(i.width() / 2 if dx is None else dx, i.height() / 2))
        return QPoint(int(p.x()), int(p.y()))

    def tap(self, name, pause=0.35, seconds=6):
        self.until(lambda: self.find(name), seconds)
        i = self.find(name)
        if not i:
            check("there is something to tap: " + name, False, self.texts()[:60])
            return False
        self.show(i)
        QTest.mouseClick(self.view, Qt.MouseButton.LeftButton, Qt.KeyboardModifier.NoModifier, self.spot(i))
        self.wait(pause)
        return True

    def show(self, i):
        """scrolls the list or page around an item so that it can be tapped, as a finger would"""
        f = i.parentItem()
        while f and f.property("contentY") is None:
            f = f.parentItem()
        if not f or f.metaObject().className().startswith("Scroll"):
            return
        y = i.mapToItem(f, QPointF(0, i.height() / 2)).y()
        if y < 40 or y > f.height() - 60:
            most = max(0, f.property("contentHeight") - f.height())
            f.setProperty("contentY", max(f.property("originY") or 0, min(most + (f.property("originY") or 0), f.property("contentY") + y - f.height() / 2)))
            self.wait(0.1)

    def type(self, text):
        for c in text:
            self.tap("key:" + c.lower(), 0.02)

    def picture(self, name):
        if self.pictures:
            self.wait(0.3)
            self.view.grabWindow().copy(10, 84, 748, self.plane.property("safeHeight")).save(os.path.join(self.pictures, name + ".png"))

    def narrow(self):
        """texts that are cut off, although nothing was to be cut, or that stand outside the screen"""
        out = []
        for i in self.items():
            t = i.property("text")
            if not t or i.property("font") is None or i.width() <= 0:
                continue
            p = i.mapToScene(QPointF(0, 0))
            if p.x() < 8 or p.x() + min(i.width(), i.property("contentWidth") or 0) > 762:
                f = i.parentItem()
                while f and f.property("contentX") is None:
                    f = f.parentItem()
                if not f:
                    out.append(t[:50])
        return out
