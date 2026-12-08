import QtQuick 2.15

// Status word in capitals. A black block for the states that need attention.
// The caller may narrow it; the word is then elided.
Item {
    id: tag
    property string label: ""
    property bool loud: false
    property real unit: 1
    readonly property real inset: loud ? 8 * unit : 0

    visible: label !== ""
    height: 30 * unit
    width: implicitWidth
    implicitWidth: text.implicitWidth + 2 * inset

    Rectangle {
        visible: tag.loud
        width: Math.min(tag.width, tag.implicitWidth)
        height: parent.height
        color: "black"
    }
    Text {
        textFormat: Text.PlainText
        id: text
        x: tag.inset
        width: tag.width - 2 * tag.inset
        anchors.verticalCenter: parent.verticalCenter
        elide: Text.ElideRight
        text: tag.label.toUpperCase()
        color: tag.loud ? "white" : "black"
        font.family: "Noto Sans"
        font.pixelSize: 14 * tag.unit
        font.bold: true
        font.letterSpacing: 0.8 * tag.unit
    }
}
