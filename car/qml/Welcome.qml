// before the car has a server
import QtQuick 2.0

Item {
    Btn { objectName: "full"; visible: app.tile; anchors.right: parent.right; anchors.rightMargin: 12; y: 2; kind: "icon"; icon: "fullscreen"; iconSize: 44; onClicked: app.fullScreenAsked() }
    Column {
        anchors.centerIn: parent; anchors.verticalCenterOffset: app.tile ? 14 : 0; width: parent.width - 96; spacing: app.tile ? 14 : 26
        Image { visible: !app.tile; anchors.horizontalCenter: parent.horizontalCenter; source: "icons/car.png"; width: 130; height: 130; smooth: true }
        T { width: parent.width; horizontalAlignment: Text.AlignHCenter; wrapMode: Text.Wrap; kind: "title"; font.pixelSize: app.tile ? 30 : 38; text: "Your car, on your phone" }
        T { width: parent.width; horizontalAlignment: Text.AlignHCenter; wrapMode: Text.Wrap; font.pixelSize: app.tile ? 22 : 26; color: "#e4ffffff"
            text: "Where it is parked, its trips and its values go to a server of your own, through the VPN app, and to nobody else." }
        Btn { objectName: "pair"; anchors.horizontalCenter: parent.horizontalCenter; kind: "fill"; label: "Connect to my server"; onClicked: app.pair() }
    }
}
