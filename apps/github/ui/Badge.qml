import QtQuick 2.15

// Small rounded tag for a state or a label. Filled marks what needs the
// eye (merged, failing, changes requested); outlined is neutral.
Rectangle {
    id: badge

    // Layout scale, see main.qml.
    property real s: 1
    property string label: ""
    property bool filled: false
    property bool muted: false
    property int textSize: 20

    width: tag.implicitWidth + Math.round(20 * s)
    height: Math.round((textSize + 12) * s)
    radius: height / 2
    color: filled ? (muted ? "#666666" : "black") : "white"
    border.color: muted ? "#666666" : "black"
    border.width: Math.max(1, Math.round(2 * s))
    visible: label !== ""

    Text {
        id: tag
        anchors.centerIn: parent
        text: badge.label
        textFormat: Text.PlainText
        color: badge.filled ? "white" : (badge.muted ? "#666666" : "black")
        font.family: "Noto Sans"
        font.bold: true
        font.pixelSize: Math.round(badge.textSize * badge.s)
    }
}
