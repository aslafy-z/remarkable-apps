pragma ComponentBehavior: Bound
import QtQuick 2.15

// On-screen AZERTY keyboard for typing a world's seed, the only text
// entry of the app.
Item {
    id: kb

    property string text: ""
    property int maxLength: 80
    property real u: 1

    readonly property var rows: [
        "azertyuiop".split(""),
        "qsdfghjklm".split(""),
        "wxcvbn,.'-".split(""),
        ["é", "è", "ê", "à", "ç", "ù", "ô", "î", "×"]
    ]

    function press(key) {
        if (key === "×")
            text = text.slice(0, text.length - 1);
        else if (text.length < maxLength)
            text = text + key;
    }

    Column {
        spacing: 6 * kb.u
        Repeater {
            model: kb.rows
            delegate: Row {
                required property var modelData
                spacing: 6 * kb.u
                Repeater {
                    model: parent.modelData
                    delegate: Rectangle {
                        required property string modelData
                        width: 100 * kb.u
                        height: 100 * kb.u
                        radius: 8 * kb.u
                        border.color: "black"
                        border.width: 2 * kb.u
                        Text {
                            anchors.centerIn: parent
                            text: parent.modelData
                            font.pixelSize: 40 * kb.u
                            font.family: "Noto Sans"
                        }
                        MouseArea {
                            anchors.fill: parent
                            onClicked: kb.press(parent.modelData)
                        }
                    }
                }
            }
        }
        Rectangle {
            width: 6 * 106 * kb.u
            height: 100 * kb.u
            radius: 8 * kb.u
            border.color: "black"
            border.width: 2 * kb.u
            Text {
                anchors.centerIn: parent
                text: "espace"
                font.pixelSize: 34 * kb.u
                font.family: "Noto Sans"
            }
            MouseArea {
                anchors.fill: parent
                onClicked: kb.press(" ")
            }
        }
    }
}
