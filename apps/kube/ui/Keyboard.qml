pragma ComponentBehavior: Bound
import QtQuick 2.15

// Types a short piece of text, here the name filter of a list, with keys
// large enough for a finger. Only what resource names are made of.
Rectangle {
    id: keyboard

    // Layout scale, see main.qml.
    property real s: 1
    property string title: ""
    property string draft: ""

    readonly property int margin: Math.round(40 * s)
    readonly property var keyRows: ["1234567890", "azertyuiop", "qsdfghjklm", "wxcvbn-."]

    signal edited(string draft)
    signal accepted
    signal cancelled

    color: "white"

    // Swallows taps aimed at the view underneath.
    MouseArea {
        anchors.fill: parent
    }

    Item {
        id: pane
        anchors.left: parent.left
        anchors.right: rail.left
        height: parent.height

        Column {
            x: keyboard.margin
            width: parent.width - 2 * keyboard.margin
            anchors.bottom: keys.top
            anchors.bottomMargin: Math.round(60 * keyboard.s)
            spacing: Math.round(24 * keyboard.s)

            Text {
                text: keyboard.title
                font.family: "Noto Sans"
                font.pixelSize: Math.round(30 * keyboard.s)
            }

            Rectangle {
                width: parent.width
                height: Math.round(110 * keyboard.s)
                radius: Math.round(24 * keyboard.s)
                border.color: "black"
                border.width: Math.max(2, Math.round(3 * keyboard.s))

                Text {
                    objectName: "filterText"
                    x: Math.round(32 * keyboard.s)
                    width: parent.width - 2 * x
                    anchors.verticalCenter: parent.verticalCenter
                    text: keyboard.draft
                    elide: Text.ElideLeft
                    textFormat: Text.PlainText
                    font.family: "Noto Mono"
                    font.pixelSize: Math.round(44 * keyboard.s)
                }
            }
        }

        Column {
            id: keys
            x: keyboard.margin
            anchors.bottom: parent.bottom
            anchors.bottomMargin: Math.round(40 * keyboard.s)
            spacing: Math.round(12 * keyboard.s)

            Repeater {
                model: keyboard.keyRows

                Row {
                    id: keyRow
                    required property string modelData
                    spacing: Math.round(10 * keyboard.s)

                    Repeater {
                        model: keyRow.modelData.length

                        KButton {
                            required property int index
                            readonly property string sign: keyRow.modelData.charAt(index)

                            objectName: "key-" + sign
                            s: keyboard.s
                            width: Math.floor((pane.width - 2 * keyboard.margin - 9 * keyRow.spacing) / 10)
                            height: Math.round(110 * keyboard.s)
                            radius: Math.round(20 * keyboard.s)
                            textSize: 36
                            text: sign
                            onClicked: keyboard.edited(keyboard.draft + sign)
                        }
                    }
                }
            }
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: keyboard.s

        RailButton {
            objectName: "keyBackspace"
            s: keyboard.s
            textSize: 36
            text: "←"
            enabled: keyboard.draft !== ""
            onClicked: keyboard.edited(keyboard.draft.slice(0, -1))
        }

        RailButton {
            objectName: "keyClear"
            s: keyboard.s
            text: "Clear"
            enabled: keyboard.draft !== ""
            onClicked: keyboard.edited("")
        }

        RailButton {
            objectName: "keyDone"
            s: keyboard.s
            text: "Done"
            selected: true
            onClicked: keyboard.accepted()
        }

        RailButton {
            objectName: "keyCancel"
            s: keyboard.s
            text: "Cancel"
            onClicked: keyboard.cancelled()
        }
    }
}
