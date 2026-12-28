// digits, and for an address the dot and the colon
import QtQuick 2.0

Column {
    id: pad
    property bool code: false
    property string key: ""                       // the one that was typed
    signal typed()
    signal back()
    signal next()
    spacing: 10
    Repeater {
        model: [["1", "2", "3"], ["4", "5", "6"], ["7", "8", "9"], pad.code ? ["", "0", ""] : [".", "0", ":"], ["DEL", "NEXT"]]
        Row {
            id: line
            property var row_: modelData
            spacing: 10
            Repeater {
                model: line.row_
                Rectangle {
                    objectName: "key:" + modelData
                    opacity: modelData === "" ? 0 : 1
                    width: modelData === "NEXT" ? (pad.width - 20) / 3 * 2 + 10 : (pad.width - 20) / 3; height: 78; radius: 14
                    color: hit.pressed ? "#80ffffff" : modelData === "NEXT" ? "#1f6db3" : "#30ffffff"
                    Ic { visible: modelData === "DEL"; anchors.centerIn: parent; size: 36; name: "backspace" }
                    T { visible: modelData !== "DEL"; anchors.centerIn: parent; font.pixelSize: modelData.length > 1 ? 26 : 34; text: modelData === "NEXT" ? (pad.code ? "Connect" : "Next") : modelData }
                    MouseArea { id: hit; anchors.fill: parent; enabled: modelData !== ""; onClicked: if (modelData === "DEL") pad.back(); else if (modelData === "NEXT") pad.next(); else { pad.key = modelData; pad.typed() } }
                }
            }
        }
    }
}
