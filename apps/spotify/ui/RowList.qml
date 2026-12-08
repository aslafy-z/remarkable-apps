pragma ComponentBehavior: Bound
import QtQuick 2.15

// One page of a list of one-line rows: title in bold, a second text in
// gray after it, a short value on the right. A row of kind "head" is a
// section title. The list cuts its pages itself from its height.
Item {
    id: list

    // Layout scale, see main.qml.
    property real s: 1
    // Backend rows: {k, t, s, a, ...}.
    property var rows: []
    property int page: 0
    // Shown when there is no row.
    property string empty: ""

    readonly property int rowHeight: Math.round(64 * s)
    readonly property int rowsFit: Math.max(1, Math.floor(height / rowHeight))
    readonly property int pageCount: Math.max(1, Math.ceil(rows.length / rowsFit))
    readonly property var shown: rows.slice(page * rowsFit, (page + 1) * rowsFit)

    signal tapped(var row)
    signal held(var row)

    clip: true

    Column {
        width: parent.width

        Repeater {
            model: list.shown

            Rectangle {
                id: line

                required property var modelData
                required property int index
                readonly property bool head: modelData.k === "head"
                readonly property bool inverted: area.armed && !head

                objectName: "row-" + index
                width: list.width
                height: list.rowHeight
                color: inverted ? "black" : "white"

                Text {
                    id: title
                    x: Math.round(32 * list.s)
                    anchors.verticalCenter: parent.verticalCenter
                    width: Math.min(implicitWidth, line.head ? parent.width : (parent.width - x - aside.width - Math.round(48 * list.s)) * (sub.text === "" ? 1 : 0.55))
                    elide: Text.ElideRight
                    textFormat: Text.PlainText
                    text: line.modelData.t || ""
                    color: line.inverted ? "white" : "black"
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round((line.head ? 30 : 27) * list.s)
                }

                Text {
                    id: sub
                    visible: !line.head
                    anchors.left: title.right
                    anchors.leftMargin: Math.round(18 * list.s)
                    anchors.right: aside.left
                    anchors.rightMargin: Math.round(16 * list.s)
                    anchors.verticalCenter: parent.verticalCenter
                    elide: Text.ElideRight
                    textFormat: Text.PlainText
                    text: (line.modelData.lk ? "lecture seule · " : "") + (line.modelData.s || "")
                    color: line.inverted ? "white" : "#505050"
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(24 * list.s)
                }

                Text {
                    id: aside
                    visible: !line.head
                    anchors.right: parent.right
                    anchors.rightMargin: Math.round(28 * list.s)
                    anchors.verticalCenter: parent.verticalCenter
                    width: Math.min(implicitWidth, Math.round(220 * list.s))
                    horizontalAlignment: Text.AlignRight
                    elide: Text.ElideRight
                    textFormat: Text.PlainText
                    text: line.modelData.a || ""
                    color: line.inverted ? "white" : "black"
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(22 * list.s)
                }

                Rectangle {
                    anchors.bottom: parent.bottom
                    x: Math.round(24 * list.s)
                    width: parent.width - 2 * x
                    height: line.head ? Math.max(2, Math.round(3 * list.s)) : 1
                    color: line.head ? "black" : "#c0c0c0"
                }

                TapArea {
                    id: area
                    anchors.fill: parent
                    enabled: !line.head
                    slop: Math.round(40 * list.s)
                    onTapped: list.tapped(line.modelData)
                    onHeld: list.held(line.modelData)
                }
            }
        }
    }

    Text {
        objectName: "emptyText"
        anchors.centerIn: parent
        width: parent.width - Math.round(120 * list.s)
        horizontalAlignment: Text.AlignHCenter
        wrapMode: Text.Wrap
        textFormat: Text.PlainText
        visible: list.rows.length === 0 && text !== ""
        text: list.empty
        font.family: "Noto Sans"
        font.pixelSize: Math.round(32 * list.s)
    }
}
