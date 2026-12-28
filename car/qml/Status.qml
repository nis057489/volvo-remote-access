// is everything getting through? And the destination that the phone has sent
import QtQuick 2.0

Item {
    id: pg
    property var s: app.st
    property bool good: s.on && !s.offline && s.sent_at > 0
    Btn { objectName: "settings"; visible: !app.tile; anchors.right: parent.right; anchors.rightMargin: 12; y: 8; kind: "icon"; icon: "settings"; onClicked: app.page = "settings" }
    Btn { objectName: "full"; visible: app.tile; anchors.right: parent.right; anchors.rightMargin: 12; y: 2; kind: "icon"; icon: "fullscreen"; iconSize: 44; onClicked: app.fullScreenAsked() }

    Column {
        visible: pg.s.dest === 0
        anchors.centerIn: parent; width: parent.width - 96; spacing: app.tile ? 12 : 24
        Image { visible: !app.tile; anchors.horizontalCenter: parent.horizontalCenter; source: "icons/car.png"; width: 120; height: 120; smooth: true; opacity: pg.good ? 1 : 0.5 }
        T { objectName: "state"; width: parent.width; horizontalAlignment: Text.AlignHCenter; kind: "title"; font.pixelSize: app.tile ? 32 : 40; color: pg.good ? "#7fe7a8" : "#ffffff"
            text: !pg.s.on ? "Switched off" : pg.s.offline ? "Offline" : pg.s.sent_at === 0 ? "Connecting..." : "Connected" }
        T { objectName: "why"; width: parent.width; horizontalAlignment: Text.AlignHCenter; wrapMode: Text.Wrap; color: "#e4ffffff"
            text: !pg.s.on ? "Nothing is noted and nothing is sent." : pg.s.offline ? pg.s.error + (pg.s.waiting ? "\n" + pg.s.waiting + " notes wait and are sent later." : "")
                : pg.s.sent_at === 0 ? "" : "Last sent " + app.ago(pg.s.sent_at) + (pg.s.name !== "" ? " as " + pg.s.name : "") }
        T { objectName: "has"; visible: !app.tile && pg.s.on; width: parent.width; horizontalAlignment: Text.AlignHCenter; wrapMode: Text.Wrap; kind: "small"; lineHeight: 1.2
            text: (pg.s.position ? "The car knows where it is" : "No position yet") + "\n" + (pg.s.signals ? "The car gives its values" : "No values from the car yet") }
        Btn { objectName: "on"; visible: !pg.s.on; anchors.horizontalCenter: parent.horizontalCenter; kind: "fill"; label: "Switch on"; onClicked: app.send("on?on=1") }
    }
    Column {
        visible: pg.s.dest !== 0
        anchors.centerIn: parent; width: parent.width - 96; spacing: app.tile ? 14 : 26
        T { width: parent.width; horizontalAlignment: Text.AlignHCenter; text: "Sent from your phone" }
        T { objectName: "dest"; width: parent.width; horizontalAlignment: Text.AlignHCenter; wrapMode: Text.Wrap; maximumLineCount: 3; kind: "title"; font.pixelSize: app.tile ? 32 : 40; text: pg.s.dest_name }
        Row {
            anchors.horizontalCenter: parent.horizontalCenter; spacing: 16
            Btn { objectName: "go"; kind: "fill"; label: "Navigate"; onClicked: app.send("dest?go=1&id=" + pg.s.dest) }
            Btn { objectName: "no"; label: "Dismiss"; onClicked: app.send("dest?go=0&id=" + pg.s.dest) }
        }
    }
}
