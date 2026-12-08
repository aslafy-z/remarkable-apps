import QtQuick 2.15

// Answer area above the bottom bar: waiting, the description, or an error.
Rectangle {
    id: panel

    property real s: 1
    // "", "busy", "text", "info" or "error".
    property string kind: ""
    property string text: ""
    property int seconds: 0
    readonly property int textFormat: label.textFormat

    signal dismissed

    visible: kind !== ""
    height: label.implicitHeight + 48 * s
    color: "white"
    border.color: "black"
    border.width: (kind === "error" ? 5 : 3) * s
    radius: 12 * s

    Text {
        id: label
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        anchors.margins: 24 * panel.s
        wrapMode: Text.Wrap
        // Claude answers in Markdown.
        textFormat: panel.kind === "text" ? Text.MarkdownText : Text.PlainText
        font.pixelSize: 36 * panel.s
        text: panel.kind === "busy" ? "Claude regarde ton dessin… " + panel.seconds + " s" : panel.text
    }

    TapHandler {
        acceptedDevices: PointerDevice.AllDevices
        enabled: panel.kind !== "busy"
        onTapped: panel.dismissed()
    }
}
