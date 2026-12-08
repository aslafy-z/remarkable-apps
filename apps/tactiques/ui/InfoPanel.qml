pragma ComponentBehavior: Bound
import QtQuick 2.15
import "Logic.js" as Logic

// Panel above the board: rating and its last change, the puzzle, its
// themes once it is over, the moves played (tappable once it is over, to
// review a position), and the session or Série counters.
Item {
    id: panel

    property var app
    property real s: 1

    readonly property var attempt: app.attempt
    readonly property bool over: app.over
    readonly property real pad: Math.round(24 * s)

    Column {
        x: panel.pad
        y: Math.round(16 * panel.s)
        width: panel.width - 2 * panel.pad
        spacing: Math.round(10 * panel.s)

        // Mode and the puzzle number.
        Row {
            spacing: Math.round(20 * panel.s)
            Text {
                text: panel.app.modeLabel()
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(36 * panel.s)
            }
            Text {
                anchors.baseline: parent.children[0].baseline
                visible: panel.attempt !== null
                text: panel.attempt ? "problème " + panel.attempt.puzzle.id
                                      + (panel.app.replay ? " · rejoué, non classé" : "") : ""
                font.family: "Noto Sans"
                font.pixelSize: Math.round(26 * panel.s)
                color: "#444444"
            }
        }

        // Ratings: the player's with its last change, the puzzle's once over.
        Row {
            spacing: Math.round(28 * panel.s)
            Text {
                objectName: "ratingLine"
                text: "Vous : " + panel.app.ratingText()
                      + (panel.app.deltaShown ? "  (" + (panel.app.lastDelta >= 0 ? "+" : "") + panel.app.lastDelta + ")" : "")
                font.family: "Noto Sans"
                font.pixelSize: Math.round(30 * panel.s)
            }
            Text {
                text: "Problème : " + (panel.attempt && panel.app.rev >= 0 && (panel.over || panel.attempt.failed)
                                       ? panel.attempt.puzzle.rating : "?")
                font.family: "Noto Sans"
                font.pixelSize: Math.round(30 * panel.s)
            }
        }

        // Themes, revealed once the puzzle is over, each with the player's score.
        Text {
            objectName: "themesLine"
            width: parent.width
            wrapMode: Text.WordWrap
            maximumLineCount: 2
            elide: Text.ElideRight
            text: {
                if (!panel.attempt || panel.app.rev < 0) return "";
                if (!panel.over && !panel.attempt.failed) return "Thèmes : révélés à la fin";
                var c = panel.attempt.puzzle.codes, out = [];
                for (var i = 0; i < c.length; i++) {
                    var label = Logic.themeLabel(c[i]);
                    if (!label) continue;
                    var st = Logic.statText(panel.app.stats[c[i]]);
                    out.push(label + (st ? " (" + st + ")" : ""));
                }
                return "Thèmes : " + out.join(", ");
            }
            font.family: "Noto Sans"
            font.pixelSize: Math.round(26 * panel.s)
        }

        // Moves of the line so far; once over, a tap shows that position.
        Flow {
            id: moves
            objectName: "moveList"
            width: parent.width
            spacing: Math.round(8 * panel.s)
            Repeater {
                model: {
                    if (!panel.attempt || panel.app.rev < 0) return [];
                    var a = panel.attempt, out = [];
                    for (var k = 0; k < a.ply; k++) out.push({ ply: k + 1, san: a.sans[k], bad: false });
                    if (a.wrong) out.push({ ply: -1, san: a.wrong.san + " ?", bad: true });
                    if (a.altMate) out.push({ ply: -1, san: a.altMate.san, bad: false });
                    return out;
                }
                Rectangle {
                    id: chipBox
                    required property var modelData
                    required property int index
                    readonly property bool reviewed: modelData.ply > 0 && panel.app.reviewPly === modelData.ply
                    width: chip.implicitWidth + Math.round(28 * panel.s)
                    height: Math.round(56 * panel.s)
                    radius: Math.round(12 * panel.s)
                    color: chipBox.reviewed ? "black" : "white"
                    border.color: "black"
                    border.width: chipBox.modelData.bad ? Math.max(2, Math.round(4 * panel.s)) : Math.max(1, Math.round(2 * panel.s))
                    Text {
                        id: chip
                        anchors.centerIn: parent
                        text: panel.moveNumber(chipBox.modelData.ply) + chipBox.modelData.san
                        color: chipBox.reviewed ? "white" : "black"
                        font.family: "Noto Sans"
                        font.bold: chipBox.modelData.ply > 0 && chipBox.modelData.ply % 2 === 0
                        font.pixelSize: Math.round(28 * panel.s)
                    }
                    TapArea {
                        anchors.fill: parent
                        enabled: panel.over && chipBox.modelData.ply > 0
                        onTapped: panel.app.reviewPly = (panel.app.reviewPly === chipBox.modelData.ply
                                                         || (chipBox.modelData.ply === panel.attempt.ply && !panel.attempt.altMate)) ? -1 : chipBox.modelData.ply
                    }
                }
            }
        }

        Text {
            visible: panel.over && panel.app.reviewPly < 0 && panel.attempt !== null
                     && panel.attempt.ply > 1
            text: "Touchez un coup pour revoir la position."
            font.family: "Noto Sans"
            font.italic: true
            font.pixelSize: Math.round(24 * panel.s)
            color: "#444444"
        }
    }

    // Counters at the bottom of the panel.
    Text {
        objectName: "counters"
        x: panel.pad
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Math.round(12 * panel.s)
        width: panel.width - 2 * panel.pad
        elide: Text.ElideRight
        text: {
            if (panel.app.streakActive || panel.app.streakOver)
                return "Série : " + panel.app.streakSolved + " résolu" + (panel.app.streakSolved > 1 ? "s" : "")
                    + " · record " + panel.app.bestStreakValue
                    + (panel.app.streakMaxRating ? " · plus difficile " + panel.app.streakMaxRating : "");
            return "Cette séance : " + panel.app.sessionSolved + " résolu" + (panel.app.sessionSolved > 1 ? "s" : "")
                + " · " + panel.app.sessionFailed + " raté" + (panel.app.sessionFailed > 1 ? "s" : "");
        }
        font.family: "Noto Sans"
        font.pixelSize: Math.round(28 * panel.s)
    }

    // "12. " before a white move, "12… " before a black move that opens the line.
    function moveNumber(ply) {
        if (ply <= 0 || !attempt) return "";
        var pos = attempt.positions[ply - 1];
        if (pos.turn === "w") return pos.full + ". ";
        return ply === 1 ? pos.full + "… " : "";
    }
}
