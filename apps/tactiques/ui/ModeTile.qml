import QtQuick 2.15

// A tile of the mode picker: a title, a detail line and an optional
// filled pill; inverted when it is the current choice.
Rectangle {
    id: tile

    property real s: 1
    property string title: ""
    property string detail: ""
    property string flag: ""
    property bool selected: false
    // One-line title and detail, for the dense theme grid.
    property bool compact: false

    readonly property bool inverted: selected || area.armed
    signal tapped

    height: Math.round(150 * s)
    radius: Math.round(16 * s)
    color: inverted ? "black" : "white"
    border.color: "black"
    border.width: Math.max(1, Math.round(2 * s))

    Column {
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        anchors.margins: Math.round(16 * tile.s)
        spacing: Math.round(6 * tile.s)

        Text {
            width: parent.width
            text: tile.title
            elide: Text.ElideRight
            color: tile.inverted ? "white" : "black"
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round((tile.compact ? 26 : 36) * tile.s)
        }
        Row {
            width: parent.width
            spacing: Math.round(10 * tile.s)
            Rectangle {
                visible: tile.flag !== ""
                width: pill.implicitWidth + Math.round(20 * tile.s)
                height: pill.implicitHeight + Math.round(6 * tile.s)
                radius: height / 2
                color: tile.inverted ? "white" : "black"
                Text {
                    id: pill
                    anchors.centerIn: parent
                    text: tile.flag
                    color: tile.inverted ? "black" : "white"
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round(20 * tile.s)
                }
            }
            Text {
                width: parent.width - (tile.flag !== "" ? pill.implicitWidth + Math.round(30 * tile.s) : 0)
                text: tile.detail
                wrapMode: tile.compact ? Text.NoWrap : Text.WordWrap
                elide: Text.ElideRight
                maximumLineCount: 2
                color: tile.inverted ? "white" : "black"
                font.family: "Noto Sans"
                font.pixelSize: Math.round((tile.compact ? 22 : 24) * tile.s)
            }
        }
    }

    TapArea {
        id: area
        anchors.fill: parent
        slop: Math.round(40 * tile.s)
        onTapped: tile.tapped()
    }
}
