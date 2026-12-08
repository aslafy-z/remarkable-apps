import QtQuick 2.15

// Plain text in the app's type, sized at the rM2 scale.
Text {
    property real s: 1
    property int size: 26
    property bool mono: false

    font.family: mono ? "Noto Mono" : "Noto Sans"
    font.pixelSize: Math.round(size * s)
    textFormat: Text.PlainText
    wrapMode: Text.WordWrap
    color: "black"
}
