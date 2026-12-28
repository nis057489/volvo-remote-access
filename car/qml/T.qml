// a piece of text in one of the sizes of the app
import QtQuick 2.0

Text {
    property string kind: "body"                  // title, head, body, small
    color: kind === "small" ? "#d8ffffff" : "#ffffff"
    font.pixelSize: kind === "title" ? 32 : kind === "head" ? 25 : kind === "small" ? 20 : 24
    font.bold: kind === "title" || kind === "head"
    elide: Text.ElideRight
    textFormat: Text.PlainText                    // what the phone sends is never markup
}
