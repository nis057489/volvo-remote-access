// a button: "fill" the main one, "soft" the others, "icon" only a picture, "bare" text on nothing
import QtQuick 2.0

Rectangle {
    id: b
    property string label: ""
    property string icon: ""
    property string kind: "soft"
    property bool on: true
    property bool busy: false
    property int iconSize: 34
    signal clicked()
    width: kind === "icon" ? 72 : Math.max(120, row.width + 48); height: kind === "icon" ? 72 : 68; radius: 16
    opacity: on ? 1 : 0.45
    color: kind === "fill" ? (touch.pressed ? "#c9dff5" : "#ffffff") : touch.pressed ? "#48ffffff" : kind === "soft" ? "#2effffff" : "transparent"
    Row {
        id: row
        anchors.centerIn: parent; spacing: 12
        Ic { id: ic; name: b.icon; size: b.iconSize; visible: b.icon !== "" && b.kind !== "fill"; anchors.verticalCenter: parent.verticalCenter
             RotationAnimation on rotation { running: b.busy; loops: Animation.Infinite; from: 0; to: 360; duration: 1200; onRunningChanged: if (!running) ic.rotation = 0 } }
        Text { visible: b.label !== "" && b.kind !== "icon"; text: b.label; color: b.kind === "fill" ? "#12304f" : "#ffffff"; font.pixelSize: 24; font.bold: true; anchors.verticalCenter: parent.verticalCenter }
    }
    MouseArea { id: touch; anchors.fill: parent; enabled: b.on; onClicked: b.clicked() }
}
