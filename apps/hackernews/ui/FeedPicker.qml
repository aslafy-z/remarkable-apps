pragma ComponentBehavior: Bound
import QtQuick 2.15

// Full-screen choice of the feed, one large row per feed, so that the
// selector itself can live in the rail.
Item {
    id: picker

    // Layout scale, see main.qml.
    property real s: 1
    // Entries: { key, label, note }.
    property var feeds: []
    property string current: ""

    signal picked(string key)
    signal backRequested
    signal closeRequested

    Rectangle {
        anchors.fill: parent
        color: "white"
    }

    // Swallows touches that miss a row, and leaves on a swipe right.
    TapArea {
        anchors.fill: parent
        s: picker.s
        onSwiped: direction => {
            if (direction === "right")
                picker.backRequested();
        }
    }

    Text {
        id: heading
        x: Math.round(40 * picker.s)
        y: Math.round(30 * picker.s)
        text: "Choisir le fil"
        font.family: "Noto Sans"
        font.bold: true
        font.pixelSize: Math.round(40 * picker.s)
    }

    Column {
        anchors.top: heading.bottom
        anchors.topMargin: Math.round(40 * picker.s)
        x: Math.round(40 * picker.s)
        width: rail.x - 2 * x
        spacing: Math.round(16 * picker.s)

        Repeater {
            model: picker.feeds

            Rectangle {
                id: row

                required property var modelData

                readonly property bool chosen: modelData.key === picker.current

                objectName: "pick-" + modelData.key
                width: parent.width
                height: Math.round(130 * picker.s)
                radius: Math.round(10 * picker.s)
                color: chosen || rowArea.pressed ? "black" : "white"
                border.color: "black"
                border.width: Math.max(1, Math.round(2 * picker.s))

                Column {
                    anchors.verticalCenter: parent.verticalCenter
                    x: Math.round(30 * picker.s)

                    Text {
                        text: row.modelData.label
                        color: row.chosen || rowArea.pressed ? "white" : "black"
                        font.family: "Noto Sans"
                        font.bold: true
                        font.pixelSize: Math.round(38 * picker.s)
                    }

                    Text {
                        text: row.modelData.note
                        color: row.chosen || rowArea.pressed ? "white" : "black"
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(24 * picker.s)
                    }
                }

                TapArea {
                    id: rowArea
                    anchors.fill: parent
                    s: picker.s
                    onTapped: picker.picked(row.modelData.key)
                    onSwiped: direction => {
                        if (direction === "right")
                            picker.backRequested();
                    }
                }
            }
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: picker.s

        RailButton {
            objectName: "pickerBack"
            s: picker.s
            text: "Retour"
            onClicked: picker.backRequested()
        }

        RailButton {
            objectName: "pickerClose"
            s: picker.s
            text: "Fermer"
            onClicked: picker.closeRequested()
        }
    }
}
