// the app: asks the service, keeps what the screens show, and says which screen that is
import QtQuick 2.0

Item {
    id: app
    property string base: "http://127.0.0.1:47151/api/"
    property bool tile: false                     // the half screen
    property bool onScreen: true
    signal fullScreenAsked()

    property var st: null                         // the service's state, null until it answers
    property int looks: 0                         // how often it has been read
    property int silent: 0                        // how often the service did not answer
    property int saidN: -1
    property string page: ""                      // "" the status; pair, settings
    property string toast: ""

    property string version_: "0.1.0-beta"        // as in app.conf; the service may still be the one of before an update
    property bool old_: st !== null && st.version !== version_

    function ago(t) {
        var s = Math.max(0, st.now - t)
        return s < 60 ? "just now" : s < 3600 ? Math.floor(s / 60) + " min ago" : s < 86400 ? Math.floor(s / 3600) + " h ago" : Math.floor(s / 86400) + " days ago"
    }
    function request(method, path, done) {
        var xhr = new XMLHttpRequest()
        xhr.onreadystatechange = function () {
            if (xhr.readyState !== 4) return
            var o = null
            try { o = JSON.parse(xhr.responseText) } catch (e) { o = null }
            if (done) done(o)
        }
        xhr.open(method, base + path)
        xhr.send()
    }
    function send(path, done, quiet) {
        request("POST", path, function (r) { if (r && !r.ok && !quiet) app.say(r.error); poll(); if (done) done(r) })
    }
    function poll() {
        request("GET", "state", function (s) {
            if (!s) { silent++; return }
            silent = 0
            if (saidN >= 0 && s.said_n !== saidN) say(s.said)
            saidN = s.said_n
            st = s
            looks++
        })
    }
    function pair() { page = "pair"; if (tile) fullScreenAsked() }
    function say(text) { toast = text; toastTime.restart() }

    Timer { interval: 1000; repeat: true; triggeredOnStart: true; running: app.onScreen; onTriggered: app.poll() }
    Timer { id: toastTime; interval: 6000; onTriggered: app.toast = "" }

    Loader { anchors.fill: parent; visible: app.page === ""; source: !app.st ? "" : app.st.paired ? "Status.qml" : "Welcome.qml" }
    Loader { anchors.fill: parent; source: app.page === "pair" ? "Pair.qml" : app.page === "settings" ? "Settings.qml" : "" }

    T {
        visible: !app.st; anchors.centerIn: parent; width: parent.width - 80; horizontalAlignment: Text.AlignHCenter; wrapMode: Text.Wrap
        text: app.silent < 15 ? "Starting..." : "The app's service does not answer. Close the app and open it again."
    }
    Rectangle {
        visible: app.toast !== ""; anchors.horizontalCenter: parent.horizontalCenter; anchors.bottom: parent.bottom; anchors.bottomMargin: 20
        width: Math.min(parent.width - 40, said.implicitWidth + 56); height: said.height + 32; radius: 16; color: "#f0304050"
        T { id: said; anchors.centerIn: parent; width: Math.min(implicitWidth, app.width - 96); wrapMode: Text.Wrap; maximumLineCount: 3; horizontalAlignment: Text.AlignHCenter; text: app.toast }
        MouseArea { anchors.fill: parent; onClicked: app.toast = "" }
    }
}
