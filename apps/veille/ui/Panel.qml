pragma ComponentBehavior: Bound
import QtQuick 2.15

// A menu next to the rail: a bordered box growing upwards from the bottom
// of the body, with the most used entries at the bottom, near the thumb.
// A tap outside closes it. Entries: {key, label, value, enabled,
// selected}.
Item {
    id: panel

    property real s: 1
    property string title: ""
    property string subtitle: ""
    property var entries: []

    signal picked(string key)
    signal dismissed

    // Taps outside the box close the panel without a choice.
    MouseArea {
        anchors.fill: parent
        onClicked: panel.dismissed()
    }

    Rectangle {
        id: box
        objectName: "panelBox"
        x: Math.round(604 * panel.s)
        width: Math.round(588 * panel.s)
        height: column.height + Math.round(6 * panel.s)
        y: Math.round(1820 * panel.s) - height
        color: "white"
        border.color: "black"
        border.width: Math.max(2, Math.round(3 * panel.s))

        // Swallows taps between rows.
        MouseArea {
            anchors.fill: parent
        }

        Column {
            id: column
            x: Math.round(3 * panel.s)
            y: Math.round(3 * panel.s)
            width: parent.width - Math.round(6 * panel.s)

            Item {
                visible: panel.title !== ""
                width: parent.width
                height: titleText.height + subtitleText.height + Math.round(28 * panel.s)

                Text {
                    id: titleText
                    x: Math.round(24 * panel.s)
                    y: Math.round(12 * panel.s)
                    width: parent.width - Math.round(48 * panel.s)
                    text: panel.title
                    textFormat: Text.PlainText
                    wrapMode: Text.Wrap
                    maximumLineCount: 2
                    elide: Text.ElideRight
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round(26 * panel.s)
                }

                Text {
                    id: subtitleText
                    x: titleText.x
                    anchors.top: titleText.bottom
                    width: titleText.width
                    text: panel.subtitle
                    textFormat: Text.PlainText
                    wrapMode: Text.Wrap
                    maximumLineCount: 3
                    elide: Text.ElideRight
                    color: "#555555"
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(20 * panel.s)
                }

                Rectangle {
                    anchors.bottom: parent.bottom
                    width: parent.width
                    height: Math.max(2, Math.round(3 * panel.s))
                    color: "black"
                }
            }

            Repeater {
                model: panel.entries

                Rectangle {
                    id: entry
                    required property var modelData
                    readonly property bool active: modelData.enabled !== false
                    objectName: "panel-" + modelData.key
                    width: column.width
                    height: Math.round(84 * panel.s)
                    color: modelData.selected ? "black" : "white"
                    opacity: active ? 1 : 0.35

                    Text {
                        x: Math.round(24 * panel.s)
                        anchors.verticalCenter: parent.verticalCenter
                        width: parent.width * 0.62
                        text: entry.modelData.label
                        textFormat: Text.PlainText
                        elide: Text.ElideRight
                        color: entry.modelData.selected ? "white" : "black"
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(28 * panel.s)
                    }

                    Text {
                        anchors.right: parent.right
                        anchors.rightMargin: Math.round(24 * panel.s)
                        anchors.verticalCenter: parent.verticalCenter
                        width: parent.width * 0.34
                        horizontalAlignment: Text.AlignRight
                        text: entry.modelData.value || ""
                        textFormat: Text.PlainText
                        elide: Text.ElideRight
                        color: entry.modelData.selected ? "white" : "#555555"
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(20 * panel.s)
                    }

                    Rectangle {
                        anchors.top: parent.top
                        width: parent.width
                        height: 1
                        color: "#cccccc"
                    }

                    TapArea {
                        anchors.fill: parent
                        s: panel.s
                        onTapped: if (entry.active) panel.picked(entry.modelData.key)
                    }
                }
            }
        }
    }
}
