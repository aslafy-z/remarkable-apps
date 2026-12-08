pragma ComponentBehavior: Bound

import QtQuick 2.15
import "logic/game.mjs" as Game

// A game in progress: header, board, and the rail with the tools of the
// genre above the shared ones (Annuler, Refaire, Vérifier, Indice,
// Accueil, Fermer). Nouvelle and Recommencer sit at the top of the rail,
// away from the frequent buttons.
Item {
    id: view

    property var app
    readonly property real s: app.s
    readonly property var game: app.game
    readonly property string genre: game ? game.genre : ""
    readonly property bool solved: app.rev >= 0 && game !== null && game.solved

    // Sudoku: selected cell, armed key (-1 none, 0 eraser, 1-9 digit),
    // notes mode.
    property int selected: -1
    property int armed: -1
    property bool notesMode: false
    // Logimage: mark of the pen (1 fill, 2 cross).
    property int paintMark: 1
    property bool confirming: false

    onGameChanged: {
        selected = -1;
        armed = -1;
        confirming = false;
    }

    // Digit to highlight on the sudoku board.
    readonly property int highlight: {
        void app.rev;
        if (armed > 0)
            return armed;
        if (selected >= 0 && game && genre === "sudoku")
            return Game.digitOf(game.cells[selected]);
        return 0;
    }

    function sudokuKey(d) {
        app.lastInput = Date.now();
        if (armed < 0 && selected >= 0 && !app.info.given[selected]) {
            app.play(Game.sudokuKey(game, app.info, selected, d, notesMode));
            return;
        }
        armed = armed === d ? -1 : d;
        selected = -1;
        app.message = armed > 0 ? "Touchez les cases pour le " + armed : "";
    }

    function sudokuErase() {
        app.lastInput = Date.now();
        if (armed < 0 && selected >= 0) {
            app.play(Game.sudokuErase(game, app.info, selected));
            return;
        }
        armed = armed === 0 ? -1 : 0;
        selected = -1;
        app.message = armed === 0 ? "Touchez les cases à effacer" : "";
    }

    function sudokuCell(i) {
        app.lastInput = Date.now();
        if (armed > 0)
            app.play(Game.sudokuKey(game, app.info, i, armed, notesMode));
        else if (armed === 0)
            app.play(Game.sudokuErase(game, app.info, i));
        else
            selected = selected === i ? -1 : i;
    }

    function timerText() {
        if (!app.showTimer || !game)
            return "";
        return Game.minutes(app.elapsed);
    }

    Header {
        id: header
        anchors.left: parent.left
        anchors.right: rail.left
        anchors.top: parent.top
        app: view.app
        title: view.app.title()
        message: view.app.message
        timer: view.timerText()
    }

    Item {
        id: area
        objectName: "area"
        anchors.left: parent.left
        anchors.right: rail.left
        anchors.top: header.bottom
        anchors.bottom: parent.bottom
        anchors.leftMargin: Math.round(30 * view.s)
        anchors.rightMargin: Math.round(30 * view.s)
        anchors.topMargin: Math.round(24 * view.s)
        anchors.bottomMargin: Math.round(90 * view.s)

        Loader {
            id: board
            anchors.fill: parent
            sourceComponent: view.genre === "sudoku" ? sudoku : view.genre === "nonogram" ? nonogram : view.genre === "hashi" ? hashi : view.genre === "loop" ? loop : null
        }

        Component {
            id: sudoku
            SudokuBoard {
                app: view.app
                gameView: view
            }
        }
        Component {
            id: nonogram
            NonogramBoard {
                app: view.app
                gameView: view
            }
        }
        Component {
            id: loop
            LoopBoard {
                app: view.app
                gameView: view
            }
        }
        Component {
            id: hashi
            HashiBoard {
                app: view.app
                gameView: view
            }
        }
    }

    Box {
        objectName: "confirmBox"
        anchors.right: rail.left
        anchors.bottom: parent.bottom
        anchors.margins: Math.round(30 * view.s)
        visible: view.confirming
        s: view.s
        text: "Abandonner cette partie ?"
        detail: "Une nouvelle grille du même niveau la remplace."
        yes: "Nouvelle"
        no: "Garder"
        onAccepted: {
            view.confirming = false;
            view.app.newGame(view.game.genre, view.game.level);
        }
        onRejected: view.confirming = false
    }

    Box {
        objectName: "winBox"
        anchors.right: rail.left
        anchors.top: header.bottom
        anchors.margins: Math.round(30 * view.s)
        visible: view.solved && !view.confirming
        s: view.s
        text: view.app.rev >= 0 && view.game ? "Résolu en " + Game.minutes(view.game.elapsed) : ""
        detail: {
            if (!view.game)
                return "";
            void view.app.rev;
            var g = Game.genre(view.game.genre);
            var st = view.app.stats[view.game.genre + "/" + g.levels[view.game.level].key];
            var parts = [];
            if (view.game.hints)
                parts.push(view.game.hints + (view.game.hints > 1 ? " indices" : " indice"));
            if (st && st.best)
                parts.push("record " + Game.minutes(st.best));
            if (st)
                parts.push(st.solved + (st.solved > 1 ? " résolues" : " résolue") + " à ce niveau");
            return parts.join(" · ");
        }
        yes: view.game && view.game.daily ? "Accueil" : "Suivante"
        onAccepted: {
            if (view.game.daily)
                view.app.home();
            else
                view.app.newGame(view.game.genre, view.game.level);
        }
    }

    Rail {
        id: rail
        s: view.s
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.bottom: parent.bottom

        topButtons: [
            RailButton {
                s: view.s
                objectName: "new"
                text: "Nouvelle"
                // The daily puzzle has no other grid to switch to.
                enabled: !view.solved && view.game !== null && !view.game.daily
                onClicked: view.confirming = true
            },
            RailButton {
                s: view.s
                objectName: "restart"
                text: "Recommencer"
                enabled: !view.solved
                onClicked: view.app.restartGame()
            }
        ]

        // Sudoku keypad, 3 x 3.
        Grid {
            visible: view.genre === "sudoku"
            columns: 3
            spacing: Math.round(7 * view.s)
            Repeater {
                model: 9
                Key {
                    required property int index
                    s: view.s
                    objectName: "key" + (index + 1)
                    digit: index + 1
                    small: view.notesMode
                    selected: view.armed === index + 1
                    remaining: {
                        void view.app.rev;
                        return view.game && view.genre === "sudoku" ? Math.max(0, Game.sudokuRemaining(view.game)[index + 1]) : 0;
                    }
                    onClicked: view.sudokuKey(index + 1)
                }
            }
        }
        RailPair {
            s: view.s
            visible: view.genre === "sudoku"
            RailButton {
                s: view.s
                half: true
                objectName: "erase"
                text: "Effacer"
                textSize: 21
                selected: view.armed === 0
                onClicked: view.sudokuErase()
            }
            RailButton {
                s: view.s
                half: true
                objectName: "notes"
                text: "Notes"
                textSize: 21
                selected: view.notesMode
                onClicked: view.notesMode = !view.notesMode
            }
        }
        RailButton {
            s: view.s
            visible: view.genre === "sudoku"
            objectName: "autoNotes"
            text: "Notes auto"
            enabled: !view.solved
            onClicked: view.app.play(Game.sudokuAutoNotes(view.game))
        }

        // Logimage marks.
        RailPair {
            s: view.s
            visible: view.genre === "nonogram"
            RailButton {
                s: view.s
                half: true
                objectName: "fill"
                text: "Remplir"
                textSize: 20
                selected: view.paintMark === 1
                onClicked: view.paintMark = 1
            }
            RailButton {
                s: view.s
                half: true
                objectName: "cross"
                text: "Croix"
                textSize: 20
                selected: view.paintMark === 2
                onClicked: view.paintMark = 2
            }
        }

        RailPair {
            s: view.s
            RailButton {
                s: view.s
                half: true
                objectName: "undo"
                text: "Annuler"
                textSize: 20
                enabled: !view.solved && view.app.rev >= 0 && view.game !== null && view.game.undo.length > 0
                onClicked: view.app.undo()
            }
            RailButton {
                s: view.s
                half: true
                objectName: "redo"
                text: "Refaire"
                textSize: 20
                enabled: !view.solved && view.app.rev >= 0 && view.game !== null && view.game.redo.length > 0
                onClicked: view.app.redo()
            }
        }
        RailPair {
            s: view.s
            RailButton {
                s: view.s
                half: true
                objectName: "verify"
                text: "Vérifier"
                textSize: 20
                enabled: !view.solved
                onClicked: view.app.verify()
            }
            RailButton {
                s: view.s
                half: true
                objectName: "hint"
                text: "Indice"
                textSize: 20
                enabled: !view.solved
                onClicked: view.app.hint(view.selected)
            }
        }
        RailButton {
            s: view.s
            objectName: "home"
            text: "Accueil"
            onClicked: view.app.home()
        }
        RailButton {
            s: view.s
            objectName: "close"
            text: "Fermer"
            onClicked: {
                view.app.saveNow();
                view.app.close();
            }
        }
    }
}
