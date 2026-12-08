import QtQuick 2.15

// One sudoku cell. code is the saved cell value: digit in bits 0-3, notes
// in bits 4-12 (see logic/game.mjs). Black and white only: the selected
// cell is inverted, cells holding the highlighted digit get a thick inner
// frame, a cell flagged by Vérifier a black corner square.
Rectangle {
    id: cell

    property int code: 0
    property bool given: false
    property bool chosen: false
    property bool lit: false
    property bool marked: false

    readonly property int digit: code & 15
    readonly property int notes: code >> 4
    readonly property real f: width

    color: chosen ? "black" : "white"

    Rectangle {
        anchors.fill: parent
        anchors.margins: Math.round(cell.f * 0.05)
        visible: cell.lit && !cell.chosen
        color: "transparent"
        border.color: "black"
        border.width: Math.max(3, Math.round(cell.f * 0.05))
        radius: Math.round(cell.f * 0.08)
    }

    Text {
        anchors.centerIn: parent
        visible: cell.digit > 0
        text: cell.digit
        color: cell.chosen ? "white" : "black"
        font.family: cell.given ? "Noto Sans" : "Noto Serif"
        font.bold: cell.given
        font.pixelSize: Math.round(cell.f * 0.6)
    }

    Text {
        anchors.centerIn: parent
        visible: cell.digit === 0 && cell.notes !== 0
        color: cell.chosen ? "white" : "black"
        lineHeight: 0.95
        font.family: "Noto Mono"
        font.pixelSize: Math.round(cell.f * 0.25)
        text: {
            var rows = [];
            for (var r = 0; r < 3; r++) {
                var line = [];
                for (var c = 0; c < 3; c++) {
                    var d = r * 3 + c + 1;
                    line.push(cell.notes & (1 << (d - 1)) ? String(d) : " ");
                }
                rows.push(line.join(" "));
            }
            return rows.join("\n");
        }
    }

    Rectangle {
        visible: cell.marked
        x: Math.round(cell.f * 0.06)
        y: Math.round(cell.f * 0.06)
        width: Math.round(cell.f * 0.16)
        height: width
        color: cell.chosen ? "white" : "black"
    }
}
