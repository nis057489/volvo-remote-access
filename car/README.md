The app for the head unit. What it does, and how it is installed, is in [the README above](../README.md).

- `core/`: the service. It notes, keeps and sends; plain C without a C library
- `view/`: the program with the screen. Only it can ask the unit for the position and the values
- `qml/`: the screens, for the unit's Qt 5.1
- `ihu/`: the toolchain for the unit

`python tools/preview.py` shows the app on a PC (needs PySide6).

Required Notice: Copyright (c) 2026 aaayd (https://github.com/aaayd)
