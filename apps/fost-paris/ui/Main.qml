import QtQuick 2.15
import Qt.labs.settings 1.0
import "events.js" as Data
import "qrcode.js" as QR

// FOST Paris picker: browse sessions, tick them, show the selection as a QR code for a phone.
Rectangle {
    id: root
    anchors.fill: parent
    color: "white"

    signal close
    function unloading() { save() }

    property string settingsFile: "/home/root/.config/fost-paris.ini"
    property string pageUrl: "https://example.com/fost-paris"
    readonly property real u: width / 1404

    property string day: "2026-12-02"
    property string conf: ""
    property string room: ""
    property bool only: false
    property string view: "list"
    property string openId: ""
    property var picks: ({})
    property int pickRev: 0
    property var shown: []
    property var hours: []
    readonly property int pickCount: pickRev >= 0 ? Object.keys(picks).length : 0
    readonly property var dayNames: ({ "2026-12-02": "Mer. 2 déc.", "2026-12-03": "Jeu. 3 déc." })

    Settings {
        id: store
        fileName: root.settingsFile
        category: "fost"
        property string picks: ""
        property string seeded: ""
        property string day: "2026-12-02"
    }

    Component.onCompleted: {
        var saved = store.picks.split(","), known = {}, loaded = {};
        for (var i = 0; i < Data.events.length; i++) known[Data.events[i].id] = true;
        for (var j = 0; j < saved.length; j++) if (known[saved[j]]) loaded[saved[j]] = true;
        // Events already in the calendar start ticked, once: unticking one afterwards sticks.
        var seeded = {}, old = store.seeded.split(",");
        for (var k = 0; k < old.length; k++) if (old[k]) seeded[old[k]] = true;
        for (var n = 0; n < Data.events.length; n++) {
            var e = Data.events[n];
            if (e.booked && !seeded[e.id]) { loaded[e.id] = true; seeded[e.id] = true; }
        }
        store.seeded = Object.keys(seeded).join(",");
        picks = loaded;
        store.picks = Object.keys(loaded).join(",");
        if (dayNames[store.day]) day = store.day;
        refresh();
    }

    function save() {
        store.picks = Object.keys(picks).join(",");
        store.day = day;
    }

    // "Aubépine 6/7" counts as room "Aubépine 6" and as room "Aubépine 7".
    function inRoom(e, wanted) {
        if (!wanted) return true;
        if (!e.room) return false;
        var m = wanted.match(/^(.*) (\d+)$/);
        if (!m) return e.room === wanted;
        var parts = e.room.split(", ");
        for (var i = 0; i < parts.length; i++) {
            var x = parts[i].match(/^(.*?) ([\d\/]+)$/);
            if (x && x[1] === m[1] && x[2].split("/").indexOf(m[2]) >= 0) return true;
        }
        return false;
    }

    function countFor(wanted) {
        var n = 0;
        for (var i = 0; i < Data.events.length; i++) {
            var e = Data.events[i];
            if (!e.side && e.day === day && inRoom(e, wanted)) n++;
        }
        return n;
    }

    function refresh() {
        var out = [], seen = {}, hh = [];
        for (var i = 0; i < Data.events.length; i++) {
            var e = Data.events[i];
            if (only) {
                if (!picks[e.id]) continue;
            } else {
                if (e.day !== day) continue;
                if (conf && e.confs.indexOf(conf) < 0) continue;
                if (!inRoom(e, room)) continue;
            }
            out.push(e);
            var key = e.day + e.start.substring(0, 2);
            if (!seen[key]) { seen[key] = true; hh.push({ label: e.start.substring(0, 2), index: out.length - 1 }); }
        }
        shown = out;
        hours = hh;
        list.positionViewAtBeginning();
    }

    function toggle(id) {
        var next = picks;
        if (next[id]) delete next[id]; else next[id] = true;
        picks = next;
        pickRev++;
        save();
    }

    function confList() {
        var counts = {}, names = [];
        for (var i = 0; i < Data.events.length; i++) {
            var e = Data.events[i];
            if (e.day !== day) continue;
            for (var j = 0; j < e.confs.length; j++) {
                if (!counts[e.confs[j]]) { counts[e.confs[j]] = 0; names.push(e.confs[j]); }
                counts[e.confs[j]]++;
            }
        }
        names.sort(function(a, b) { return counts[b] - counts[a]; });
        return names.map(function(n) { return { name: n, count: counts[n] }; });
    }

    function selectionUrl() {
        var ids = [];
        for (var i = 0; i < Data.events.length; i++) if (picks[Data.events[i].id]) ids.push(Data.events[i].id);
        return pageUrl + "#sel-" + ids.join("-");
    }

    // Dark modules merged into horizontal runs so the code needs few rectangles.
    function qrRuns(text) {
        var q = QR.qrcode(0, "M");
        q.addData(text);
        q.make();
        var n = q.getModuleCount(), runs = [];
        for (var r = 0; r < n; r++) {
            var c = 0;
            while (c < n) {
                if (!q.isDark(r, c)) { c++; continue; }
                var start = c;
                while (c < n && q.isDark(r, c)) c++;
                runs.push({ r: r, c: start, len: c - start });
            }
        }
        return { n: n, runs: runs };
    }

    function page(direction) {
        var target = list.contentY + direction * (list.height - 120 * u);
        var max = list.originY + Math.max(0, list.contentHeight - list.height);
        list.contentY = Math.max(list.originY, Math.min(max, target));
    }

    // ---- Top bar
    Column {
        id: topBar
        width: parent.width
        spacing: 0

        Item {
            width: parent.width
            height: 112 * u
            Row {
                anchors.verticalCenter: parent.verticalCenter
                x: 20 * u
                spacing: 14 * u
                Btn { unit: u; label: "Mer. 2"; active: !root.only && root.day === "2026-12-02"
                    onTapped: { root.only = false; root.day = "2026-12-02"; root.conf = ""; root.room = ""; root.view = "list"; root.refresh(); root.save() } }
                Btn { unit: u; label: "Jeu. 3"; active: !root.only && root.day === "2026-12-03"
                    onTapped: { root.only = false; root.day = "2026-12-03"; root.conf = ""; root.room = ""; root.view = "list"; root.refresh(); root.save() } }
                Btn { unit: u; label: "Ma sélection · " + root.pickCount; active: root.only
                    onTapped: { root.only = !root.only; root.view = "list"; root.refresh() } }
                Btn { unit: u; label: "Plan"; active: root.view === "plan"
                    onTapped: root.view = root.view === "plan" ? "list" : "plan" }
                Btn { unit: u; label: "QR"; active: root.view === "qr"
                    onTapped: root.view = root.view === "qr" ? "list" : "qr" }
            }
            Btn { unit: u; label: "Fermer"; anchors.right: parent.right; anchors.rightMargin: 20 * u
                anchors.verticalCenter: parent.verticalCenter; onTapped: { root.save(); root.close() } }
        }

        // Hour shortcuts and the conference filter, list view only.
        Item {
            width: parent.width
            height: 96 * u
            visible: root.view === "list"
            Row {
                anchors.verticalCenter: parent.verticalCenter
                x: 20 * u
                spacing: 6 * u
                Repeater {
                    model: root.only ? [] : root.hours
                    Btn { unit: u; label: modelData.label + "h"; width: 74 * u; height: 72 * u
                        onTapped: list.positionViewAtIndex(modelData.index, ListView.Beginning) }
                }
                Text {
                    visible: root.only
                    anchors.verticalCenter: parent.verticalCenter
                    text: root.pickCount === 0 ? "Rien de coché pour l'instant." : "Tes choix sur les deux jours. « QR » les envoie vers ton téléphone."
                    font.pixelSize: 28 * u
                }
            }
            Btn { unit: u; height: 72 * u; visible: !root.only
                anchors.right: parent.right; anchors.rightMargin: 20 * u; anchors.verticalCenter: parent.verticalCenter
                label: root.conf ? "Conf. filtrée" : "Conférences"; active: root.conf !== ""
                onTapped: root.view = "confs" }
        }

        Rectangle {
            width: parent.width
            height: 76 * u
            visible: root.view === "list" && !root.only && (root.room !== "" || root.conf !== "")
            color: "#e4e4e4"
            Text {
                anchors.verticalCenter: parent.verticalCenter
                x: 24 * u
                width: parent.width - 48 * u
                elide: Text.ElideRight
                font.pixelSize: 28 * u
                text: "Filtre : " + [root.conf, root.room ? "salle " + root.room : ""].filter(function(x) { return x; }).join(" · ") + "  (toucher pour enlever)"
            }
            MouseArea { anchors.fill: parent; onClicked: { root.conf = ""; root.room = ""; root.refresh() } }
        }
        Rectangle { width: parent.width; height: 4 * u; color: "black" }
    }

    // ---- Session list
    ListView {
        id: list
        visible: root.view === "list"
        anchors.top: topBar.bottom
        anchors.bottom: pageBar.top
        width: parent.width
        clip: true
        boundsBehavior: Flickable.StopAtBounds
        model: root.shown.length
        cacheBuffer: 1200

        delegate: Item {
            id: row
            width: list.width
            readonly property var blank: ({ id: "", day: "2026-12-02", start: "00:00", end: "", title: "", short: "", room: "", who: "", desc: "", booked: false })
            readonly property var ev: root.shown[index] || blank
            readonly property var prev: root.shown[index - 1] || blank
            readonly property bool head: index === 0 || prev.day !== ev.day || prev.start.substring(0, 2) !== ev.start.substring(0, 2)
            readonly property bool on: root.pickRev >= 0 && root.picks[ev.id] === true
            readonly property bool open: root.openId === ev.id
            height: (head ? band.height : 0) + col.height + 30 * u

            Rectangle {
                id: band
                visible: row.head
                width: parent.width
                height: 62 * u
                color: "black"
                Text {
                    x: 24 * u
                    anchors.verticalCenter: parent.verticalCenter
                    color: "white"
                    font.pixelSize: 32 * u
                    font.bold: true
                    text: root.dayNames[row.ev.day].toUpperCase() + "   " + row.ev.start.substring(0, 2) + " h"
                }
            }

            Item {
                y: row.head ? band.height : 0
                width: parent.width
                height: parent.height - y

                Rectangle {
                    x: 28 * u
                    y: 20 * u
                    width: 66 * u
                    height: 66 * u
                    radius: 8 * u
                    border.width: 4 * u
                    border.color: "black"
                    color: "white"
                    Rectangle {
                        visible: row.on || row.ev.booked
                        anchors.fill: parent
                        anchors.margins: 12 * u
                        radius: 4 * u
                        color: row.ev.booked && !row.on ? "#999999" : "black"
                    }
                }
                MouseArea {
                    width: 124 * u
                    height: parent.height
                    onClicked: root.toggle(row.ev.id)
                }

                Column {
                    id: col
                    x: 124 * u
                    y: 14 * u
                    width: parent.width - 150 * u
                    spacing: 3 * u
                    Text {
                        width: parent.width
                        elide: Text.ElideRight
                        font.pixelSize: 27 * u
                        font.bold: true
                        text: row.ev.start + (row.ev.end ? "–" + row.ev.end : "") + "   " + row.ev.short.toUpperCase()
                            + (row.ev.room ? "   " + row.ev.room : "") + (row.ev.booked ? "   déjà dans l'agenda" : "")
                    }
                    Text {
                        width: parent.width
                        wrapMode: Text.WordWrap
                        maximumLineCount: row.open ? 6 : 2
                        elide: Text.ElideRight
                        font.pixelSize: 35 * u
                        font.bold: true
                        text: row.ev.title
                    }
                    Text {
                        width: parent.width
                        visible: text !== ""
                        wrapMode: Text.WordWrap
                        maximumLineCount: row.open ? 6 : 1
                        elide: Text.ElideRight
                        font.pixelSize: 26 * u
                        color: "#222222"
                        text: row.ev.who
                    }
                    Text {
                        width: parent.width
                        visible: text !== ""
                        wrapMode: Text.WordWrap
                        maximumLineCount: row.open ? 40 : 2
                        elide: Text.ElideRight
                        font.pixelSize: 23 * u
                        lineHeight: 1.1
                        color: "#333333"
                        text: row.ev.desc
                    }
                }
                MouseArea {
                    x: 124 * u
                    width: parent.width - x
                    height: parent.height
                    onClicked: root.openId = row.open ? "" : row.ev.id
                }
            }
            Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 2 * u; color: "#888888" }
        }
    }

    Text {
        visible: root.view === "list" && root.shown.length === 0
        anchors.centerIn: list
        font.pixelSize: 36 * u
        text: root.only ? "Coche des sessions pour les retrouver ici." : "Aucune session avec ce filtre."
    }

    // ---- Room plan
    Item {
        visible: root.view === "plan"
        anchors.top: topBar.bottom
        anchors.bottom: parent.bottom
        width: parent.width
        Text {
            id: planNote
            y: 14 * u
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            wrapMode: Text.WordWrap
            font.pixelSize: 26 * u
            text: "Touche une salle pour voir ses sessions de " + (root.day === "2026-12-02" ? "mercredi" : "jeudi")
                + ". Le petit chiffre est le nombre de sessions. « Amphitheater » : Epicéa ou Séquoia, à vérifier sur place."
        }
        Plan {
            anchors.top: planNote.bottom
            anchors.topMargin: 12 * u
            anchors.bottom: parent.bottom
            anchors.bottomMargin: 12 * u
            width: parent.width - 40 * u
            anchors.horizontalCenter: parent.horizontalCenter
            selected: root.room
            rev: root.day === "2026-12-02" ? 0 : 1
            countFor: root.countFor
            onRoomPicked: function(name) { root.only = false; root.conf = ""; root.room = name; root.view = "list"; root.refresh() }
        }
    }

    // ---- Conference picker
    Flickable {
        visible: root.view === "confs"
        anchors.top: topBar.bottom
        anchors.bottom: parent.bottom
        width: parent.width
        contentHeight: confFlow.height + 60 * u
        clip: true
        Flow {
            id: confFlow
            x: 24 * u
            y: 24 * u
            width: parent.width - 48 * u
            spacing: 14 * u
            Btn { unit: u; label: "Toutes les conférences"; active: root.conf === ""
                onTapped: { root.conf = ""; root.view = "list"; root.refresh() } }
            Repeater {
                model: root.view === "confs" ? root.confList() : []
                Btn { unit: u; label: modelData.name + " · " + modelData.count; active: root.conf === modelData.name
                    onTapped: { root.conf = modelData.name; root.room = ""; root.view = "list"; root.refresh() } }
            }
        }
    }

    // ---- QR code of the selection
    Item {
        id: qrView
        visible: root.view === "qr"
        anchors.top: topBar.bottom
        anchors.bottom: parent.bottom
        width: parent.width
        readonly property var code: visible && root.pickCount > 0 ? root.qrRuns(root.selectionUrl()) : ({ n: 0, runs: [] })
        readonly property real cell: code.n ? Math.floor(1040 * u / (code.n + 8)) : 0

        Text {
            id: qrTitle
            y: 40 * u
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            wrapMode: Text.WordWrap
            font.pixelSize: 38 * u
            font.bold: true
            text: root.pickCount === 0 ? "Coche d'abord des sessions." : root.pickCount + (root.pickCount > 1 ? " sessions choisies" : " session choisie")
        }
        Text {
            id: qrHelp
            anchors.top: qrTitle.bottom
            anchors.topMargin: 10 * u
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            visible: root.pickCount > 0
            font.pixelSize: 28 * u
            text: "Scanne avec ton téléphone : la page s'ouvre sur ta sélection, avec les boutons Google Agenda."
            wrapMode: Text.WordWrap
        }
        Item {
            id: qrBox
            visible: root.pickCount > 0
            anchors.top: qrHelp.bottom
            anchors.topMargin: 30 * u
            anchors.horizontalCenter: parent.horizontalCenter
            width: (qrView.code.n + 8) * qrView.cell
            height: width
            Repeater {
                model: qrView.code.runs
                Rectangle {
                    x: (modelData.c + 4) * qrView.cell
                    y: (modelData.r + 4) * qrView.cell
                    width: modelData.len * qrView.cell
                    height: qrView.cell
                    color: "black"
                    antialiasing: false
                }
            }
        }
        Text {
            anchors.top: qrBox.bottom
            anchors.topMargin: 10 * u
            anchors.bottom: parent.bottom
            x: 60 * u
            width: parent.width - 120 * u
            visible: root.pickCount > 0
            clip: true
            wrapMode: Text.WordWrap
            elide: Text.ElideRight
            font.pixelSize: 24 * u
            lineHeight: 1.15
            text: {
                var lines = [];
                for (var i = 0; i < Data.events.length; i++) {
                    var e = Data.events[i];
                    if (root.pickRev >= 0 && root.picks[e.id])
                        lines.push(root.dayNames[e.day].substring(0, 6) + " " + e.start + "  " + e.title + (e.room ? "  [" + e.room + "]" : ""));
                }
                return lines.join("\n");
            }
        }
    }

    // ---- Paging bar
    Rectangle {
        id: pageBar
        visible: root.view === "list"
        anchors.bottom: parent.bottom
        width: parent.width
        height: visible ? 116 * u : 0
        color: "white"
        Rectangle { width: parent.width; height: 4 * u; color: "black" }
        Btn { unit: u; label: "Page précédente"; x: 20 * u; anchors.verticalCenter: parent.verticalCenter; onTapped: root.page(-1) }
        Text {
            anchors.centerIn: parent
            font.pixelSize: 28 * u
            text: root.shown.length + (root.shown.length > 1 ? " sessions" : " session")
        }
        Btn { unit: u; label: "Page suivante"; anchors.right: parent.right; anchors.rightMargin: 20 * u
            anchors.verticalCenter: parent.verticalCenter; onTapped: root.page(1) }
    }
}
