// Volvo Remote Access - the whole screen of the unit, see-through, with the app inside the area it was given.
//
// The window always covers all 768 x 1024 pixels and never moves (view/shell.cpp). The unit says where on it the app may
// draw: 748 x 576 on the home screen (the half screen), 748 x 856 in full screen. On the home screen the unit's own banner
// lies over the top 179 pixels of that and takes the touches there; touchY tells where the free part starts.
import QtQuick 2.0

Item {
    id: plane
    width: 768; height: 1024

    property int safeX: 0
    property int safeY: 0
    property int safeWidth: 0
    property int safeHeight: 0
    property int touchY: 0
    property int banner: (layoutState === 3 && touchY > safeY && touchY < safeY + safeHeight - 100) ? touchY - safeY : 0
    property int layoutState: 0                   // 3: a place on the home screen, 4: full screen, 0: not told
    signal fullScreenAsked()                      // the view process passes it on to the unit

    Rectangle {
        x: plane.safeX; y: plane.safeY
        width: core.width; height: core.height + plane.banner
        gradient: Gradient { GradientStop { position: 0; color: "#16232e" } GradientStop { position: 1; color: "#0d151c" } }
        Text { visible: plane.banner > 0; x: 28; y: plane.banner - height - 14; text: "Volvo Remote Access"; color: "#ffffff"; font.pixelSize: 34; font.bold: true }
    }
    App {
        id: core
        x: plane.safeX; y: plane.safeY + plane.banner
        width: plane.safeWidth > 0 ? plane.safeWidth : plane.width
        height: plane.safeHeight > 0 ? plane.safeHeight - plane.banner : plane.height
        tile: plane.layoutState === 3
        onScreen: plane.layoutState === 0 || plane.layoutState === 3 || plane.layoutState === 4
        onFullScreenAsked: plane.fullScreenAsked()
    }
}
