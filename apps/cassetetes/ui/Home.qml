pragma ComponentBehavior: Bound

import QtQuick 2.15
import "logic/game.mjs" as Game

// Home page: one band per genre, one tile per level plus the daily
// puzzle. A tap resumes the game in progress of that tile or starts one.
// The bands sit at the bottom, next to the thumb.
Item {
    id: home

    property var app
    readonly property real s: app.s

    function levelTile(genre, level) {
        void app.homeRev;
        var g = app.games[genre + "/" + Game.genre(genre).levels[level].key];
        var st = app.stats[genre + "/" + Game.genre(genre).levels[level].key];
        if (g && !g.solved)
            return { line1: "en cours", line2: Game.minutes(g.elapsed) + " · " + (g.progress || 0) + " %", current: true };
        if (st)
            return { line1: st.solved + (st.solved > 1 ? " résolues" : " résolue"), line2: st.best ? "record " + Game.minutes(st.best) : "", current: false };
        return { line1: "nouvelle", line2: "", current: false };
    }

    function dailyTile(genre) {
        void app.homeRev;
        var g = app.games[genre + "/daily"];
        if (g && g.daily === app.today) {
            if (g.solved)
                return { line1: "réussi", line2: "en " + Game.minutes(g.elapsed), current: false, waiting: false };
            return { line1: "en cours", line2: Game.minutes(g.elapsed) + " · " + (g.progress || 0) + " %", current: true, waiting: false };
        }
        if (!app.dailyReady(genre))
            return { line1: app.waitingDaily === genre ? "s'ouvre dès" : "préparation", line2: app.waitingDaily === genre ? "qu'il est prêt" : "en cours", current: false, waiting: true };
        return { line1: "à faire", line2: Game.genre(genre).levels[Game.genre(genre).daily].name, current: false, waiting: false };
    }

    function summary(genre) {
        var solved = 0;
        var levels = Game.genre(genre).levels;
        for (var k = 0; k < levels.length; k++) {
            var st = app.stats[genre + "/" + levels[k].key];
            if (st)
                solved += st.solved;
        }
        var streak = app.streak(genre);
        return (solved ? solved + (solved > 1 ? " résolues" : " résolue") : "aucune résolue") + (streak ? " · série de " + streak + (streak > 1 ? " jours" : " jour") : "");
    }

    // The last game opened, when it is still in progress.
    readonly property var last: {
        void app.homeRev;
        var g = app.games[app.lastSlot];
        if (!g || g.solved || (g.daily && g.daily !== app.today))
            return null;
        var genre = Game.genre(g.genre);
        return {
            title: genre.name + " · " + (g.daily ? "défi du jour" : genre.levels[g.level].name),
            detail: Game.minutes(g.elapsed) + " · " + (g.progress || 0) + " % rempli"
        };
    }

    function dailySummary() {
        void app.homeRev;
        var done = 0;
        for (var k = 0; k < Game.GENRES.length; k++) {
            var g = app.games[Game.GENRES[k].key + "/daily"];
            if (g && g.daily === app.today && g.solved)
                done++;
        }
        return "Défis du jour : " + done + " / " + Game.GENRES.length;
    }

    Header {
        id: header
        anchors.left: parent.left
        anchors.right: rail.left
        anchors.top: parent.top
        app: home.app
        title: "Casse-têtes"
        message: home.dailySummary()
    }

    Rectangle {
        objectName: "resume"
        visible: home.last !== null
        anchors.left: parent.left
        anchors.right: rail.left
        anchors.top: header.bottom
        anchors.margins: Math.round(28 * home.s)
        height: Math.round(200 * home.s)
        radius: Math.round(18 * home.s)
        color: resumeTap.pressed ? "black" : "white"
        border.color: "black"
        border.width: Math.round(6 * home.s)

        Column {
            anchors.left: parent.left
            anchors.leftMargin: Math.round(36 * home.s)
            anchors.verticalCenter: parent.verticalCenter
            spacing: Math.round(10 * home.s)
            Text {
                text: "Reprendre"
                color: resumeTap.pressed ? "white" : "black"
                font.family: "Noto Serif"
                font.bold: true
                font.pixelSize: Math.round(50 * home.s)
            }
            Text {
                text: home.last ? home.last.title + "  ·  " + home.last.detail : ""
                color: resumeTap.pressed ? "white" : "black"
                font.family: "Noto Sans"
                font.pixelSize: Math.round(30 * home.s)
            }
        }

        TapHandler {
            id: resumeTap
            acceptedDevices: PointerDevice.AllDevices
            onTapped: home.app.open(home.app.lastSlot)
        }
    }

    Column {
        anchors.left: parent.left
        anchors.right: rail.left
        anchors.bottom: parent.bottom
        anchors.leftMargin: Math.round(28 * home.s)
        anchors.rightMargin: Math.round(28 * home.s)
        anchors.bottomMargin: Math.round(36 * home.s)
        spacing: Math.round(44 * home.s)

        Repeater {
            model: Game.GENRES.length

            Column {
                id: band
                required property int index
                readonly property var genre: Game.GENRES[index]
                spacing: Math.round(14 * home.s)

                Row {
                    spacing: Math.round(24 * home.s)
                    Text {
                        text: band.genre.name
                        font.family: "Noto Serif"
                        font.bold: true
                        font.pixelSize: Math.round(46 * home.s)
                    }
                    Text {
                        anchors.baseline: parent.children[0].baseline
                        text: home.summary(band.genre.key)
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(24 * home.s)
                    }
                }

                Row {
                    spacing: Math.round(18 * home.s)

                    Repeater {
                        model: band.genre.levels.length
                        Tile {
                            required property int index
                            readonly property var state_: home.levelTile(band.genre.key, index)
                            objectName: "tile-" + band.genre.key + "-" + index
                            s: home.s
                            title: band.genre.levels[index].name
                            line1: state_.line1
                            line2: state_.line2 || (band.genre.key === "nonogram" && index === 2 ? "au stylet" : "")
                            current: state_.current
                            onClicked: home.app.playLevel(band.genre.key, index)
                        }
                    }

                    Tile {
                        readonly property var state_: home.dailyTile(band.genre.key)
                        objectName: "tile-" + band.genre.key + "-daily"
                        s: home.s
                        title: "Défi du jour"
                        line1: state_.line1
                        line2: state_.line2
                        current: state_.current
                        waiting: state_.waiting
                        onClicked: home.app.openDaily(band.genre.key)
                    }
                }
            }
        }
    }

    Rail {
        id: rail
        s: home.s
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.bottom: parent.bottom

        RailButton {
            s: home.s
            caption: "Chrono"
            value: home.app.showTimer ? "affiché" : "masqué"
            onClicked: home.app.toggleTimer()
        }
        RailButton {
            s: home.s
            text: "Statistiques"
            onClicked: home.app.view = "stats"
        }
        RailButton {
            s: home.s
            objectName: "close"
            text: "Fermer"
            onClicked: {
                home.app.saveNow();
                home.app.close();
            }
        }
    }
}
