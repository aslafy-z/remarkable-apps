import QtQuick 2.15

// Button of the control column. With a caption it shows a current choice
// under it, as the context, namespace and kind buttons do.
Rectangle {
    id: button

    // Layout scale, see main.qml.
    property real s: 1
    property string text: ""
    property string caption: ""
    property string value: ""
    // Font size of a plain label at scale 1; larger for a single sign.
    property int textSize: 26
    // Font size of the value under a caption, at scale 1.
    property int valueSize: 24
    // Drawn inverted, to mark the active entry of a group.
    property bool selected: false

    readonly property bool inverted: selected || area.armed
    // A label too long for one line at textSize drops to 22 over two
    // lines, or, as a single word, to the size that fits (18 at least).
    readonly property int room: width - Math.round(16 * s)
    readonly property bool tight: plainMetrics.advanceWidth > room
    readonly property bool oneWord: text.indexOf(" ") < 0
    readonly property int fitSize: {
        if (!tight)
            return textSize;
        if (!oneWord)
            return Math.min(22, textSize);
        return Math.max(18, Math.floor(textSize * room / plainMetrics.advanceWidth));
    }

    signal clicked

    width: Math.round(168 * s)
    height: Math.round(92 * s)
    radius: Math.round(24 * s)
    color: inverted ? "black" : "white"
    border.color: "black"
    border.width: Math.max(1, Math.round(2 * s))
    opacity: enabled ? 1 : 0.3

    TextMetrics {
        id: plainMetrics
        text: button.text
        font.family: "Noto Sans"
        font.pixelSize: Math.round(button.textSize * button.s)
    }

    Text {
        anchors.centerIn: parent
        width: parent.width - Math.round(16 * button.s)
        horizontalAlignment: Text.AlignHCenter
        visible: button.caption === ""
        text: button.text
        color: button.inverted ? "white" : "black"
        wrapMode: button.tight && !button.oneWord ? Text.WordWrap : Text.NoWrap
        maximumLineCount: 2
        elide: Text.ElideRight
        lineHeight: 0.9
        font.family: "Noto Sans"
        font.pixelSize: Math.round(button.fitSize * button.s)
    }

    Column {
        anchors.centerIn: parent
        width: parent.width - Math.round(24 * button.s)
        visible: button.caption !== ""

        Text {
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            text: button.caption
            color: button.inverted ? "white" : "black"
            font.family: "Noto Sans"
            font.pixelSize: Math.round(18 * button.s)
        }

        Text {
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            visible: text !== ""
            text: button.value
            color: button.inverted ? "white" : "black"
            elide: Text.ElideMiddle
            textFormat: Text.PlainText
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(button.valueSize * button.s)
        }
    }

    TapArea {
        id: area
        anchors.fill: parent
        slop: Math.round(40 * button.s)
        onTapped: button.clicked()
    }
}
