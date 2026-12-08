pragma ComponentBehavior: Bound

import QtQuick 2.15

// On-screen keyboard: three rows of letters, Effacer and Entrée at the end
// of the last row (bottom right, next to the control column).
Item {
    id: keyboard

    // Rows of letters, from Logic.LANGS.
    property var rows: []
    // Best mark per letter, from Logic.keyMarks().
    property var marks: ({})
    property real s: 1

    signal letter(string c)
    signal erase
    signal enter

    readonly property real gap: Math.round(10 * s)
    // Ten letter keys fill a row; the last row also holds Effacer (1.6) and
    // Entrée (2.0), so up to 7 letters fit when the unit is width / 10.6.
    readonly property real unit: (width + gap) / 10.6
    readonly property real keyHeight: (height - 2 * gap) / 3

    Repeater {
        model: keyboard.rows

        Item {
            id: row
            required property int index
            required property string modelData
            readonly property bool last: index === keyboard.rows.length - 1
            readonly property real used: (modelData.length + (last ? 3.6 : 0)) * keyboard.unit - keyboard.gap

            y: index * (keyboard.keyHeight + keyboard.gap)
            x: last ? keyboard.width - used : (keyboard.width - used) / 2
            width: used
            height: keyboard.keyHeight

            Repeater {
                model: row.modelData.length
                Tile {
                    id: key
                    required property int index
                    readonly property string c: row.modelData.charAt(index)
                    objectName: "key" + c
                    x: index * keyboard.unit
                    width: keyboard.unit - keyboard.gap
                    height: row.height
                    key: true
                    letter: c
                    mark: keyboard.marks[c] || 0
                    fontSize: Math.min(width, height) * 0.5
                    pressed: tap.armed
                    TapArea {
                        id: tap
                        anchors.fill: parent
                        slop: Math.round(30 * keyboard.s)
                        onTapped: keyboard.letter(key.c)
                    }
                }
            }

            Tile {
                id: erase
                objectName: row.last ? "keyErase" : ""
                visible: row.last
                x: row.modelData.length * keyboard.unit
                width: 1.6 * keyboard.unit - keyboard.gap
                height: row.height
                key: true
                letter: "Effacer"
                fontSize: Math.round(26 * keyboard.s)
                pressed: eraseTap.armed
                TapArea {
                    id: eraseTap
                    anchors.fill: parent
                    slop: Math.round(30 * keyboard.s)
                    onTapped: keyboard.erase()
                    // Holding clears the whole line.
                    onHeld: {
                        for (var i = 0; i < 5; i++)
                            keyboard.erase();
                    }
                }
            }

            Tile {
                objectName: row.last ? "keyEnter" : ""
                visible: row.last
                x: erase.x + erase.width + keyboard.gap
                width: 2 * keyboard.unit - keyboard.gap
                height: row.height
                key: true
                letter: "Entrée"
                fontSize: Math.round(28 * keyboard.s)
                pressed: enterTap.armed
                TapArea {
                    id: enterTap
                    anchors.fill: parent
                    slop: Math.round(30 * keyboard.s)
                    onTapped: keyboard.enter()
                }
            }
        }
    }
}
