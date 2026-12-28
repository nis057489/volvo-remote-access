// the top of a page that lies over the others: back, its name, and room for a button at the right
import QtQuick 2.0

Item {
    id: head
    property string title: ""
    property string sub: ""
    signal back()
    width: parent ? parent.width : 0; height: app.tile ? 70 : 88
    Btn { objectName: "back"; x: 8; anchors.verticalCenter: parent.verticalCenter; height: app.tile ? 64 : 72; kind: "icon"; icon: "arrow_back"; onClicked: head.back() }
    T { x: 90; kind: "title"; width: parent.width - 260; anchors.verticalCenter: parent.verticalCenter; anchors.verticalCenterOffset: head.sub === "" ? 0 : -13; text: head.title }
    T { visible: head.sub !== ""; x: 90; kind: "small"; width: parent.width - 260; anchors.verticalCenter: parent.verticalCenter; anchors.verticalCenterOffset: 19; text: head.sub }
}
