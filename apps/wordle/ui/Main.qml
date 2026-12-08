pragma ComponentBehavior: Bound

import QtQuick 2.15
import Qt.labs.settings 1.0
import "Logic.js" as Logic

// Five-letter word guessing game for the reMarkable 2, as an AppLoad
// frontend. Six tries; after each one the tiles show which letters are at
// the right place (black), elsewhere in the word (circled) or absent
// (grey). One word a day per language, or free games with random words.
Rectangle {
    id: root

    signal close
    function unloading() {
        persist();
    }

    // Where the games and statistics are kept. The test harness points it
    // elsewhere.
    property string settingsFile: "/home/root/.config/mots.ini"
    // Random source for free games in tests; null uses Math.random.
    property var rand: null
    // Date source for tests; null uses the clock.
    property var now: null

    readonly property real s: width / 1404

    property string langKey: "fr"
    readonly property var lang: Logic.lang(langKey)
    property bool daily: true
    property int today: Logic.dayNumber(now ? now() : new Date())

    // Saved state of every language, see persist().
    property var saved: ({})

    property string answer: ""
    property var guesses: []
    property string typed: ""
    property string message: ""
    property bool showStats: false

    readonly property bool finished: Logic.over(guesses, answer)
    readonly property bool won: Logic.won(guesses, answer)
    readonly property var keyMarks: Logic.keyMarks(guesses, answer)
    readonly property var stats: (saved[langKey] && saved[langKey].stats) || Logic.emptyStats()

    anchors.fill: parent
    color: "white"
    focus: true

    Settings {
        id: store
        fileName: root.settingsFile
        category: "mots"
        property string lang: "fr"
        property bool daily: true
        property string data: "{}"
    }

    Component.onCompleted: {
        try {
            saved = JSON.parse(store.data) || {};
        } catch (e) {
            saved = {};
        }
        langKey = Logic.LANGS[store.lang] ? store.lang : "fr";
        daily = store.daily;
        load();
    }

    function slot() {
        var d = saved[langKey] || {};
        return {
            day: d.day === undefined ? -1 : d.day,
            dailyGuesses: d.dailyGuesses || [],
            freeAnswer: d.freeAnswer || "",
            freeGuesses: d.freeGuesses || [],
            stats: d.stats || Logic.emptyStats()
        };
    }

    // Shows the game of the current language and mode.
    function load() {
        var d = slot();
        typed = "";
        showStats = false;
        if (daily) {
            answer = Logic.dailyWord(lang, today);
            guesses = d.day === today ? d.dailyGuesses : [];
        } else {
            if (!d.freeAnswer) {
                d.freeAnswer = Logic.randomWord(lang, rand || undefined);
                d.freeGuesses = [];
                save(d);
            }
            answer = d.freeAnswer;
            guesses = d.freeGuesses;
        }
        message = finished ? endMessage() : "";
    }

    function save(d) {
        var copy = JSON.parse(JSON.stringify(saved));
        copy[langKey] = d;
        saved = copy;
        persist();
    }

    function persist() {
        store.lang = langKey;
        store.daily = daily;
        store.data = JSON.stringify(saved);
    }

    function storeGuesses() {
        var d = slot();
        if (daily) {
            d.day = today;
            d.dailyGuesses = guesses;
        } else {
            d.freeGuesses = guesses;
        }
        return d;
    }

    function endMessage() {
        if (won)
            return ["Génial !", "Superbe !", "Bravo !", "Bien joué !", "Pas mal !", "Ouf !"][guesses.length - 1] + "  " + guesses.length + "/6";
        return "Le mot était " + answer;
    }

    function type(c) {
        if (finished || showStats || typed.length >= Logic.LENGTH)
            return;
        typed += c;
        message = "";
    }

    function erase() {
        if (finished || showStats)
            return;
        typed = typed.slice(0, -1);
        message = "";
    }

    function submit() {
        if (finished || showStats)
            return;
        if (typed.length < Logic.LENGTH) {
            message = "Il faut 5 lettres";
            return;
        }
        if (!Logic.isWord(lang, typed)) {
            message = typed + " n'est pas dans la liste";
            return;
        }
        guesses = guesses.concat([typed]);
        typed = "";
        var d = storeGuesses();
        if (finished) {
            d.stats = Logic.record(d.stats, guesses, answer, daily ? today : null);
            message = endMessage();
        } else {
            message = "";
        }
        save(d);
    }

    // A new random word; in daily mode, switches to free play.
    function newGame() {
        var d = slot();
        d.freeAnswer = Logic.randomWord(lang, rand || undefined);
        d.freeGuesses = [];
        save(d);
        daily = false;
        load();
        persist();
    }

    function setLang(key) {
        langKey = key;
        load();
        persist();
    }

    function setDaily(on) {
        daily = on;
        load();
        persist();
    }

    // Picks up the new daily word after midnight.
    Timer {
        interval: 60000
        repeat: true
        running: root.visible
        onTriggered: {
            var day = Logic.dayNumber(root.now ? root.now() : new Date());
            if (day !== root.today) {
                root.today = day;
                if (root.daily)
                    root.load();
            }
        }
    }

    // A hardware keyboard (Type Folio) also works.
    Keys.onPressed: event => {
        if (event.key === Qt.Key_Backspace) {
            erase();
        } else if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter) {
            submit();
        } else if (event.text.length === 1 && /[a-zA-Z]/.test(event.text)) {
            type(event.text.toUpperCase());
        } else {
            return;
        }
        event.accepted = true;
    }

    // Status line: language and mode, streak.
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
            text: root.daily ? "Mot du jour n° " + (root.today + 1) : "Partie libre"
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(40 * root.s)
        }

        Text {
            anchors.right: parent.right
            anchors.rightMargin: Math.round(36 * root.s)
            anchors.verticalCenter: parent.verticalCenter
            horizontalAlignment: Text.AlignRight
            text: root.lang.name + "  ·  série " + Logic.currentStreak(root.stats, root.today)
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

    Item {
        id: area
        anchors.left: parent.left
        anchors.right: rail.left
        anchors.top: status.bottom
        anchors.bottom: parent.bottom
        anchors.margins: Math.round(30 * root.s)

        // Guesses, the line being typed and the empty lines.
        Item {
            id: grid
            objectName: "grid"
            visible: !root.showStats
            readonly property real gap: Math.round(14 * root.s)
            readonly property real tile: Math.floor(Math.min((area.width - 4 * gap) / 5, (legend.y - Math.round(20 * root.s) - 5 * gap) / 6))
            width: 5 * tile + 4 * gap
            height: 6 * tile + 5 * gap
            anchors.horizontalCenter: parent.horizontalCenter

            Repeater {
                model: Logic.TRIES * Logic.LENGTH
                Tile {
                    required property int index
                    readonly property int r: Math.floor(index / Logic.LENGTH)
                    readonly property int c: index % Logic.LENGTH
                    readonly property bool done: r < root.guesses.length
                    readonly property bool current: r === root.guesses.length && !root.finished
                    x: c * (grid.tile + grid.gap)
                    y: r * (grid.tile + grid.gap)
                    width: grid.tile
                    height: grid.tile
                    letter: done ? root.guesses[r].charAt(c) : (current ? root.typed.charAt(c) : "")
                    mark: done ? Logic.score(root.guesses[r], root.answer)[c] : 0
                    typing: current && c < root.typed.length
                }
            }
        }

        // Key to the marks, then the message line.
        Row {
            id: legend
            visible: !root.showStats
            anchors.horizontalCenter: parent.horizontalCenter
            anchors.bottom: messageText.top
            anchors.bottomMargin: Math.round(6 * root.s)
            spacing: Math.round(28 * root.s)
            Repeater {
                model: [[3, "bien placée"], [2, "mal placée"], [1, "absente"]]
                Row {
                    required property var modelData
                    spacing: Math.round(10 * root.s)
                    Tile {
                        width: Math.round(44 * root.s)
                        height: width
                        letter: "A"
                        mark: parent.modelData[0]
                    }
                    Text {
                        anchors.verticalCenter: parent.verticalCenter
                        text: parent.modelData[1]
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(26 * root.s)
                    }
                }
            }
        }

        Text {
            id: messageText
            objectName: "message"
            anchors.bottom: keyboard.top
            anchors.bottomMargin: Math.round(14 * root.s)
            width: parent.width
            height: Math.round(80 * root.s)
            horizontalAlignment: Text.AlignHCenter
            verticalAlignment: Text.AlignVCenter
            text: root.message
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(42 * root.s)
        }

        Keyboard {
            id: keyboard
            objectName: "keyboard"
            s: root.s
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            anchors.bottomMargin: Math.round(20 * root.s)
            height: Math.round(420 * root.s)
            rows: root.lang.rows
            marks: root.keyMarks
            opacity: root.finished || root.showStats ? 0.5 : 1
            onLetter: c => root.type(c)
            onErase: root.erase()
            onEnter: root.submit()
        }

        Stats {
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.top: parent.top
            anchors.bottom: messageText.top
            visible: root.showStats
            s: root.s
            stats: root.stats
            streak: Logic.currentStreak(root.stats, root.today)
            title: "Statistiques · " + root.lang.name
        }
    }

    Rail {
        id: rail
        s: root.s
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.bottom: parent.bottom

        RailButton {
            s: root.s
            caption: "Langue"
            value: root.langKey === "fr" ? "Français" : "English"
            onClicked: root.setLang(root.langKey === "fr" ? "en" : "fr")
        }
        RailButton {
            s: root.s
            caption: "Mode"
            value: root.daily ? "Du jour" : "Libre"
            onClicked: root.setDaily(!root.daily)
        }
        RailButton {
            s: root.s
            text: root.showStats ? "Jouer" : "Stats"
            selected: root.showStats
            onClicked: root.showStats = !root.showStats
        }
        RailButton {
            s: root.s
            text: "Autre mot"
            // Inverted once a game is over, as the way on.
            selected: root.finished
            onClicked: root.newGame()
        }
        RailButton {
            s: root.s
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
