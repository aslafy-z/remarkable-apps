pragma ComponentBehavior: Bound
import QtQuick 2.15

// A row's details in a panel over the lower part of the view, so the list
// stays in sight, while its actions take the rail: the long-press menu and
// the device picker.
Rectangle {
    id: panel

    property real s: 1
    property string title: ""
    // [[label, value], ...]
    property var facts: []
    property string text: ""

    color: "white"

    // Swallows taps aimed at the rows underneath.
    MouseArea {
        anchors.fill: parent
    }

    Rectangle {
        width: parent.width
        height: Math.max(3, Math.round(5 * panel.s))
        color: "black"
    }

    Column {
        id: content
        x: Math.round(40 * panel.s)
        y: Math.round(32 * panel.s)
        width: parent.width - 2 * x
        spacing: Math.round(14 * panel.s)

        Text {
            objectName: "panelTitle"
            width: parent.width
            wrapMode: Text.Wrap
            maximumLineCount: 3
            elide: Text.ElideRight
            textFormat: Text.PlainText
            text: panel.title
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(38 * panel.s)
        }

        Repeater {
            model: panel.facts

            Row {
                id: fact

                required property var modelData
                width: content.width
                spacing: Math.round(16 * panel.s)

                Text {
                    width: Math.round(170 * panel.s)
                    text: fact.modelData[0]
                    color: "#505050"
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(24 * panel.s)
                }
                Text {
                    width: fact.width - Math.round(186 * panel.s)
                    wrapMode: Text.Wrap
                    maximumLineCount: 2
                    elide: Text.ElideRight
                    textFormat: Text.PlainText
                    text: fact.modelData[1]
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(26 * panel.s)
                }
            }
        }

        Text {
            objectName: "panelText"
            visible: text !== ""
            width: parent.width
            wrapMode: Text.Wrap
            textFormat: Text.PlainText
            text: panel.text
            font.family: "Noto Sans"
            font.pixelSize: Math.round(25 * panel.s)
        }
    }
}
