pragma ComponentBehavior: Bound

import QtQuick 2.15
import Qt.labs.settings 1.0
import "Logic.js" as Logic

// Minesweeper for the reMarkable 2, as an AppLoad frontend.
// A tap opens a cell (or, on a number, opens its neighbours when enough
// flags surround it); a long press plants a flag. The Drapeau button swaps
// the two. Controls sit in one column along the right edge, stacked from
// the bottom, for one-handed use.
Rectangle {
    id: root

    signal close
    function unloading() {
        persist();
    }

    // Where the level, the game in progress and the records are kept. The
    // test harness points it elsewhere.
    property string settingsFile: "/home/root/.config/minesweeper.ini"
    // Seeded random source for tests; null uses Math.random.
    property var rand: null

    // Layout scale: 1 on the full 1404 px wide screen.
    readonly property real s: width / 1404

    property var level: Logic.level("easy")
    property var game: Logic.create(level.cols, level.rows, level.mines)
    property var cells: Logic.view(game)
    // Snapshot of the game counters, replaced on every move so that the
    // bindings below see a change (game itself is mutated in place).
    property var info: snapshot()
    property int elapsed: 0
    property bool flagMode: false
    property bool picking: false
    property var best: ({})
    property bool newRecord: false

    readonly property bool running: info.placed && !info.over

    anchors.fill: parent
    color: "white"

    Settings {
        id: store
        fileName: root.settingsFile
        category: "minesweeper"
        property string level: "easy"
        property string game: ""
        property int elapsed: 0
        property string best: "{}"
        property bool flagMode: false
    }

    Component.onCompleted: {
        try {
            best = JSON.parse(store.best) || {};
        } catch (e) {
            best = {};
        }
        flagMode = store.flagMode;
        level = Logic.level(store.level);
        var saved = Logic.load(store.game);
        if (saved && saved.cols === level.cols && saved.rows === level.rows && saved.mines === level.mines) {
            game = saved;
            elapsed = store.elapsed;
            refresh();
        } else {
            restart();
        }
    }

    function snapshot() {
        return { placed: game.placed, over: game.over, won: game.won, left: game.mines - game.flags };
    }

    function refresh() {
        cells = Logic.view(game);
        info = snapshot();
    }

    function persist() {
        store.level = level.key;
        store.game = running ? Logic.save(game) : "";
        store.elapsed = running ? elapsed : 0;
        store.flagMode = flagMode;
    }

    function restart(key) {
        if (key !== undefined)
            level = Logic.level(key);
        game = Logic.create(level.cols, level.rows, level.mines);
        elapsed = 0;
        newRecord = false;
        picking = false;
        refresh();
        persist();
    }

    function finished() {
        if (!game.won)
            return;
        var previous = best[level.key];
        var copy = JSON.parse(JSON.stringify(best));
        if (previous === undefined || elapsed < previous) {
            copy[level.key] = elapsed;
            best = copy;
            store.best = JSON.stringify(best);
            newRecord = true;
        }
    }

    // A tap (held = false) or a long press on cell i.
    function act(i, held) {
        if (game.over)
            return;
        var changed;
        if (game.state[i] === Logic.OPEN)
            changed = held ? false : Logic.chord(game, i);
        else if (held !== flagMode)
            changed = Logic.toggleFlag(game, i);
        else
            changed = Logic.open(game, i, root.rand || undefined);
        if (!changed)
            return;
        if (game.over)
            finished();
        refresh();
        persist();
    }

    Timer {
        interval: 1000
        repeat: true
        running: root.running && root.visible
        onTriggered: root.elapsed++
    }

    // Status line: mines left, time or result, record.
    Item {
        id: status
        anchors.left: parent.left
        anchors.right: rail.left
        anchors.top: parent.top
        height: Math.round(130 * root.s)

        Text {
            anchors.left: parent.left
            anchors.leftMargin: Math.round(36 * root.s)
            anchors.verticalCenter: parent.verticalCenter
            text: "Mines " + root.info.left
            font.family: "Noto Sans"
            font.pixelSize: Math.round(40 * root.s)
        }

        Text {
            id: clock
            anchors.centerIn: parent
            text: root.info.over
                ? (root.info.won ? "Gagné en " + Logic.formatTime(root.elapsed) : "Perdu")
                : Logic.formatTime(root.elapsed)
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(46 * root.s)
        }

        Text {
            anchors.right: parent.right
            anchors.rightMargin: Math.round(36 * root.s)
            anchors.verticalCenter: parent.verticalCenter
            horizontalAlignment: Text.AlignRight
            text: root.newRecord ? "Nouveau record !"
                : (root.best[root.level.key] !== undefined ? "Record " + Logic.formatTime(root.best[root.level.key]) : root.level.name)
            font.family: "Noto Sans"
            font.pixelSize: Math.round(32 * root.s)
        }

        Rectangle {
            anchors.bottom: parent.bottom
            width: parent.width
            height: Math.max(1, Math.round(2 * root.s))
            color: "black"
        }
    }

    // Board area, the board is centred inside it.
    Item {
        id: area
        anchors.left: parent.left
        anchors.right: rail.left
        anchors.top: status.bottom
        anchors.bottom: parent.bottom
        anchors.margins: Math.round(24 * root.s)

        readonly property int cell: Math.floor(Math.min(width / root.level.cols, height / root.level.rows))

        Item {
            id: board
            objectName: "board"
            width: area.cell * root.level.cols
            height: area.cell * root.level.rows
            anchors.centerIn: parent

            Repeater {
                model: root.level.cols * root.level.rows
                Cell {
                    required property int index
                    x: (index % root.level.cols) * area.cell
                    y: Math.floor(index / root.level.cols) * area.cell
                    width: area.cell
                    height: area.cell
                    code: root.cells[index] === undefined ? -1 : root.cells[index]
                }
            }

            Rectangle {
                anchors.fill: parent
                color: "transparent"
                border.color: "black"
                border.width: Math.max(2, Math.round(3 * root.s))
            }

            TapArea {
                anchors.fill: parent
                slop: Math.round(30 * root.s)
                pressAndHoldInterval: 450
                function cellAt() {
                    var x = Math.floor(downX / area.cell), y = Math.floor(downY / area.cell);
                    if (x < 0 || y < 0 || x >= root.level.cols || y >= root.level.rows)
                        return -1;
                    return y * root.level.cols + x;
                }
                onTapped: {
                    var i = cellAt();
                    if (i >= 0)
                        root.act(i, false);
                }
                onHeld: {
                    var i = cellAt();
                    if (i >= 0)
                        root.act(i, true);
                }
            }
        }
    }

    Rail {
        id: rail
        s: root.s
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.bottom: parent.bottom

        // Level choice replaces the usual buttons, Retour keeps Fermer's place.
        Repeater {
            model: root.picking ? Logic.LEVELS : []
            RailButton {
                required property var modelData
                s: root.s
                caption: modelData.cols + " x " + modelData.rows
                value: modelData.name
                selected: modelData.key === root.level.key
                onClicked: root.restart(modelData.key)
            }
        }
        RailButton {
            s: root.s
            visible: root.picking
            text: "Retour"
            onClicked: root.picking = false
        }

        RailButton {
            s: root.s
            visible: !root.picking
            caption: "Niveau"
            value: root.level.name
            onClicked: root.picking = true
        }
        RailButton {
            s: root.s
            visible: !root.picking
            caption: "Appui"
            value: root.flagMode ? "Drapeau" : "Creuser"
            selected: root.flagMode
            onClicked: {
                root.flagMode = !root.flagMode;
                root.persist();
            }
        }
        RailButton {
            s: root.s
            visible: !root.picking
            text: "Nouvelle"
            selected: root.info.over
            onClicked: root.restart()
        }
        RailButton {
            s: root.s
            visible: !root.picking
            text: "Fermer"
            onClicked: {
                root.persist();
                root.close();
            }
        }
    }

    EdgeClose {
        anchors.fill: parent
        unit: root.s
        onSwipedUp: {
            root.persist();
            root.close();
        }
    }
}
