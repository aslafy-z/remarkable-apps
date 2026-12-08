import QtQuick 2.15

// AZERTY keys large enough for a finger, with what object names and search
// filters are made of: letters, digits, - . : / = and >.
Column {
    id: keyboard

    property real s: 1
    readonly property var rows: ["1234567890", "azertyuiop", "qsdfghjklm", "wxcvbn-.:/"]
    readonly property real gap: Math.round(10 * s)
    readonly property real keyWidth: (width - 9 * gap) / 10

    signal typed(string sign)
    signal erased

    spacing: gap

    Repeater {
        model: keyboard.rows

        Row {
            id: keyRow
            required property string modelData
            spacing: keyboard.gap

            Repeater {
                model: keyRow.modelData.length

                Key {
                    required property int index
                    readonly property string sign: keyRow.modelData.charAt(index)
                    objectName: "key-" + sign
                    s: keyboard.s
                    width: keyboard.keyWidth
                    label: sign
                    onClicked: keyboard.typed(sign)
                }
            }
        }
    }

    Row {
        spacing: keyboard.gap

        Key {
            objectName: "key-="
            s: keyboard.s
            width: keyboard.keyWidth
            label: "="
            onClicked: keyboard.typed("=")
        }
        Key {
            objectName: "key->"
            s: keyboard.s
            width: keyboard.keyWidth
            label: ">"
            onClicked: keyboard.typed(">")
        }
        Key {
            objectName: "keySpace"
            s: keyboard.s
            width: 6 * keyboard.keyWidth + 5 * keyboard.gap
            label: "espace"
            mono: false
            onClicked: keyboard.typed(" ")
        }
        Key {
            objectName: "keyErase"
            s: keyboard.s
            width: 2 * keyboard.keyWidth + keyboard.gap
            label: "← suppr"
            mono: false
            onClicked: keyboard.erased()
        }
    }
}
