import QtQuick 2.15

// On-screen AZERTY keyboard with its own input line, for one short query.
Rectangle {
    id: keys
    property real unit: 1
    property string prompt: "Search"
    property string text: ""
    signal accepted(string text)
    signal cancelled

    readonly property var rows: ["1234567890", "azertyuiop", "qsdfghjklm", "wxcvbn'-"]
    readonly property real pad: 24 * unit
    readonly property real gap: 10 * unit
    readonly property real keyWidth: (width - 2 * pad - 9 * gap) / 10
    readonly property real keyHeight: 104 * unit

    height: 130 * unit + 5 * (keyHeight + gap) + pad
    color: "white"

    // Swallows taps that fall between the keys.
    MouseArea { anchors.fill: parent }
    Rectangle { width: parent.width; height: 4 * keys.unit; color: "black" }

    Text {
        textFormat: Text.PlainText
        x: keys.pad
        y: 34 * keys.unit
        width: parent.width - 2 * keys.pad
        elide: Text.ElideLeft
        text: keys.prompt + ":  " + keys.text + "_"
        color: "black"
        font.family: "Noto Sans"
        font.pixelSize: 40 * keys.unit
    }

    Column {
        x: keys.pad
        y: 130 * keys.unit
        spacing: keys.gap
        Repeater {
            model: keys.rows
            Row {
                spacing: keys.gap
                readonly property string letters: modelData
                readonly property bool last: index === keys.rows.length - 1
                Repeater {
                    model: parent.letters.length
                    Btn {
                        unit: keys.unit
                        size: 38
                        width: keys.keyWidth
                        height: keys.keyHeight
                        label: parent.letters.charAt(index)
                        onTapped: keys.text += label
                    }
                }
                Btn {
                    visible: parent.last
                    unit: keys.unit
                    width: 2 * keys.keyWidth + keys.gap
                    height: keys.keyHeight
                    label: "Delete"
                    onTapped: keys.text = keys.text.slice(0, -1)
                }
            }
        }
        Row {
            spacing: keys.gap
            Btn {
                unit: keys.unit
                width: 2.5 * keys.keyWidth + 2 * keys.gap
                height: keys.keyHeight
                label: "Cancel"
                onTapped: keys.cancelled()
            }
            Btn {
                unit: keys.unit
                width: 5 * keys.keyWidth + 4 * keys.gap
                height: keys.keyHeight
                label: "Space"
                onTapped: keys.text += " "
            }
            Btn {
                unit: keys.unit
                active: true
                width: 2.5 * keys.keyWidth + keys.gap
                height: keys.keyHeight
                label: "Search"
                onTapped: keys.accepted(keys.text.trim())
            }
        }
    }
}
