import QtQuick 2.0

Item {
    id: pg
    property bool sure: false                     // "disconnect" has been tapped once
    Head { id: head; title: "Settings"; onBack: app.page = "" }
    Flickable {
        y: head.height; width: parent.width; height: parent.height - y; clip: true; boundsBehavior: Flickable.StopAtBounds
        contentWidth: width; contentHeight: col.height + 30; flickableDirection: Flickable.VerticalFlick
        Column {
            id: col
            x: 24; width: parent.width - 48; spacing: 22
            Item {
                width: parent.width; height: 80
                T { x: 4; y: 8; text: "Note and send" }
                T { x: 4; y: 42; kind: "small"; width: parent.width - 140; text: "The position, trips and values of the car" }
                Rectangle {
                    property bool on: app.st !== null && app.st.on
                    anchors.right: parent.right; y: 10; width: 116; height: 60; radius: 30; color: on ? "#ffffff" : "#40000000"; border.width: 2; border.color: "#b0ffffff"
                    Rectangle { width: 44; height: 44; radius: 22; y: 8; x: parent.on ? parent.width - 52 : 8; color: parent.on ? "#1f6db3" : "#ffffff"; Behavior on x { NumberAnimation { duration: 120 } } }
                    MouseArea { objectName: "switch"; anchors.fill: parent; onClicked: app.send("on?on=" + (parent.on ? 0 : 1)) }
                }
            }
            T { objectName: "server"; x: 4; width: parent.width - 8; wrapMode: Text.Wrap; lineHeight: 1.2
                text: app.st && app.st.paired ? "Server:  " + app.st.host + ":" + app.st.port + "\nThis car:  " + app.st.name : "No server" }
            Row {
                spacing: 14
                Btn { objectName: "again"; label: app.st && app.st.paired ? "Another server" : "Connect"; onClicked: app.pair() }
                Btn { objectName: "forget"; visible: app.st !== null && app.st.paired; label: pg.sure ? "Tap again to disconnect" : "Disconnect"; onClicked: if (pg.sure) { pg.sure = false; app.send("forget"); app.page = "" } else pg.sure = true }
            }
            T { width: parent.width; kind: "small"; wrapMode: Text.Wrap; lineHeight: 1.15; text: "After the car has started, open this app and the VPN app once. While the car is offline, notes wait on the unit, positions among them, where other homebrew apps can read them. Disconnect before you sell the car." }
            T { width: parent.width; kind: "small"; wrapMode: Text.Wrap; lineHeight: 1.15; text: "Volvo Remote Access " + (app.st ? app.st.version : "") + ", unofficial. It cannot call for help: the car's SOS and On Call buttons have nothing to do with it." }
        }
    }
}
