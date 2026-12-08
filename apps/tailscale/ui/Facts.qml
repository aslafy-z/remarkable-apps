pragma ComponentBehavior: Bound
import QtQuick 2.15

// Label/value table: a fixed label column and wrapped values, for the
// device page and the home summary.
Column {
    id: facts

    // Layout scale, see main.qml.
    property real s: 1
    // [{ label, value }]
    property var rows: []

    spacing: Math.round(18 * s)

    Repeater {
        model: facts.rows

        Row {
            required property var modelData
            width: facts.width
            spacing: Math.round(24 * facts.s)

            Text {
                width: Math.round(260 * facts.s)
                text: parent.modelData.label
                textFormat: Text.PlainText
                color: "#333333"
                font.family: "Noto Sans"
                font.pixelSize: Math.round(26 * facts.s)
            }

            Text {
                width: parent.width - Math.round(284 * facts.s)
                text: parent.modelData.value
                textFormat: Text.PlainText
                wrapMode: Text.WrapAnywhere
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(28 * facts.s)
            }
        }
    }
}
