// the address of the server, and the code that the phone shows
import QtQuick 2.0

Item {
    id: pg
    property int at: 0
    property var values: ["", ""]
    property var names: ["Server", "Code"]
    property bool waiting: false                  // sent, and nothing is known yet
    property string wrong: ""

    function set(i, v) { var a = values.slice(0); a[i] = v; values = a; wrong = "" }
    function next() {
        if (waiting) return
        if (at === 0) { at = 1; return }
        wrong = ""; waiting = true
        app.send("pair?address=" + encodeURIComponent(values[0]) + "&code=" + encodeURIComponent(values[1]),
                 function (r) { if (!r || !r.ok) { waiting = false; wrong = r ? r.error : "The app's service does not answer."; at = wrong.indexOf("code") > 0 ? 1 : 0 } }, true)
    }
    property int looks: app.looks
    onLooksChanged: {
        if (!waiting || !app.st || app.st.pair === "busy") return
        if (app.st.pair_error !== "") { waiting = false; wrong = app.st.pair_error; at = wrong.indexOf("code") > 0 ? 1 : 0; if (at) values = [values[0], ""] }
        else if (app.st.pair === "done") { waiting = false; app.say("Connected"); app.page = "" }
    }
    Component.onCompleted: if (app.st && app.st.host !== "") set(0, app.st.host + (app.st.port === 8090 ? "" : ":" + app.st.port))

    Head { id: head; title: "Connect to my server"; onBack: app.page = "" }
    Column {
        visible: app.tile; anchors.centerIn: parent; anchors.verticalCenterOffset: 30; width: parent.width - 96; spacing: 20
        T { width: parent.width; horizontalAlignment: Text.AlignHCenter; wrapMode: Text.Wrap; text: "The keyboard needs the full screen." }
        Btn { anchors.horizontalCenter: parent.horizontalCenter; kind: "fill"; label: "Open it"; onClicked: app.fullScreenAsked() }
    }
    Column {
        id: fields
        visible: !app.tile; x: 16; y: head.height; width: parent.width - 32; spacing: 12
        Repeater {
            model: 2
            Rectangle {
                property bool here: pg.at === index
                objectName: "field:" + index
                width: fields.width; height: 72; radius: 14; color: here ? "#60000000" : "#30000000"; border.width: 2; border.color: here ? "#ffffff" : "#50ffffff"
                T { x: 18; anchors.verticalCenter: parent.verticalCenter; font.pixelSize: 21; color: "#c0ffffff"; text: pg.names[index] }
                T { objectName: "typed:" + index; x: 130; width: parent.width - 146; anchors.verticalCenter: parent.verticalCenter; elide: Text.ElideLeft; font.pixelSize: 28; text: pg.values[index] + (parent.here && !pg.waiting ? "|" : "") }
                MouseArea { anchors.fill: parent; onClicked: pg.at = index }
            }
        }
        T {
            objectName: "told"
            x: 8; width: parent.width - 16; wrapMode: Text.Wrap; maximumLineCount: 5; lineHeight: 1.1; font.pixelSize: 21; color: pg.wrong !== "" ? "#ffd98a" : "#d8ffffff"
            text: pg.wrong !== "" ? pg.wrong : pg.waiting ? "Connecting..." : pg.at === 0 ? "In numbers, as the VPN reaches it, such as 192.168.1.1. The VPN app has to be connected."
                : "On your phone: open the server's page, then Settings, Add a car. It shows eight digits."
        }
    }
    Pad {
        visible: !app.tile; anchors.bottom: parent.bottom; anchors.bottomMargin: 10; x: 10; width: parent.width - 20; opacity: pg.waiting ? 0.4 : 1
        code: pg.at === 1
        onTyped: if (!pg.waiting && pg.values[pg.at].length < (pg.at ? 8 : 24)) pg.set(pg.at, pg.values[pg.at] + key)
        onBack: if (!pg.waiting) pg.set(pg.at, pg.values[pg.at].slice(0, -1))
        onNext: pg.next()
    }
}
