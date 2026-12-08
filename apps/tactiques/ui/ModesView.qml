pragma ComponentBehavior: Bound
import QtQuick 2.15
import "Logic.js" as Logic

// Mode picker: Entraînement and Série on top, then one tile per theme with
// the player's score on it. A weak theme (under 60 % over 10 puzzles or
// more) carries a filled "à revoir" pill. Swipe right goes back.
Item {
    id: view

    property var app
    property real s: 1

    readonly property real pad: Math.round(24 * s)
    readonly property var themes: Logic.pickableThemes()
    readonly property int columns: 3
    readonly property real tileW: Math.floor((width - 2 * pad - (columns - 1) * gap) / columns)
    readonly property real gap: Math.round(12 * s)

    function totals() {
        var h = app.history, ok = 0;
        for (var i = 0; i < h.length; i++) if (h[i].ok) ok++;
        return { n: h.length, ok: ok };
    }

    Column {
        x: view.pad
        y: view.pad
        width: view.width - 2 * view.pad
        spacing: Math.round(14 * view.s)

        Text {
            text: {
                var t = view.totals();
                return "Classement " + view.app.ratingText() + " · " + t.n + " problème" + (t.n > 1 ? "s" : "")
                    + (t.n ? " · " + Math.round(100 * t.ok / t.n) + " % résolus" : "");
            }
            font.family: "Noto Sans"
            font.pixelSize: Math.round(30 * view.s)
        }

        Row {
            spacing: view.gap
            ModeTile {
                objectName: "modeTrain"
                s: view.s
                width: Math.floor((view.width - 2 * view.pad - view.gap) / 2)
                title: "Entraînement"
                detail: "Problèmes au niveau de votre classement"
                selected: view.app.modeKey === "train"
                onTapped: view.app.setMode("train", "")
            }
            ModeTile {
                objectName: "modeStreak"
                s: view.s
                width: Math.floor((view.width - 2 * view.pad - view.gap) / 2)
                title: "Série"
                detail: "5 min, de plus en plus dur, une erreur et c'est fini. Record : " + view.app.bestStreakValue
                selected: view.app.modeKey === "streak"
                onTapped: view.app.setMode("streak", "")
            }
        }

        Text {
            text: "Thème"
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(32 * view.s)
        }

        Grid {
            columns: view.columns
            spacing: view.gap
            Repeater {
                model: view.themes
                ModeTile {
                    id: themeTile
                    required property var modelData
                    objectName: "theme_" + themeTile.modelData.key
                    s: view.s
                    width: view.tileW
                    height: Math.round(112 * view.s)
                    compact: true
                    title: themeTile.modelData.label
                    detail: Logic.statText(view.app.stats[themeTile.modelData.code]) || "pas encore joué"
                    flag: Logic.weak(view.app.stats[themeTile.modelData.code]) ? "à revoir" : ""
                    selected: view.app.modeKey === "theme" && view.app.themeKey === themeTile.modelData.code
                    onTapped: view.app.setMode("theme", themeTile.modelData.code)
                }
            }
        }
    }

    SwipeArea {
        anchors.fill: parent
        unit: view.s
        onSwipedRight: view.app.view = "board"
    }
}
