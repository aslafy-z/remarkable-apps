pragma ComponentBehavior: Bound
import QtQuick 2.15
import Qt.labs.settings 1.0
import "Geo.js" as Geo
import "Timetable.js" as TT
import "Area.js" as Area
import "Info.js" as Info

// Voie: an offline train companion. The SNCF timetable is on the tablet;
// the train's position is estimated from the clock, the schedule and the
// track. No GPS, no network, no real-time delays.
Rectangle {
    id: root

    signal close
    function unloading() {
    }

    // Settings file; the tests point it elsewhere.
    property string settingsFile: "/home/root/.config/voie.ini"
    // Instant used instead of the clock when > 0 (tests).
    property real fixedNow: 0
    property url dataUrl: Qt.resolvedUrl("data/")

    readonly property real s: width / 1404
    property real now: fixedNow > 0 ? fixedNow : Math.floor(Date.now() / 60000) * 60000
    property bool dataReady: false
    property bool dataFailed: false
    // Map and area lookups, loaded after the first screen is up.
    property bool areaReady: false
    property var journeys: []
    property string activeId: ""
    // "trajet", "arrets", "dessous" or "trains"
    property string view: "trains"
    property string zoom: "trajet"
    property bool delayEntry: false
    property bool confirmDelete: false
    property var jn: null
    property var info: null
    // Counts journey loads: a load answered after a newer one is dropped.
    property int loads: 0
    property bool missing: false

    readonly property var active: {
        for (var i = 0; i < journeys.length; i++)
            if (journeys[i].id === activeId)
                return journeys[i];
        return null;
    }
    readonly property var trainViews: ["trajet", "arrets", "dessous"]
    // Read once the timetable is loaded: bindings do not follow a JS library.
    readonly property string feedDate: dataReady ? day(TT.index.feed.start) : ""
    readonly property string feedEnd: dataReady ? day(TT.index.feed.end) : ""

    function day(yyyymmdd) {
        return yyyymmdd.slice(6, 8) + "/" + yyyymmdd.slice(4, 6) + "/" + yyyymmdd.slice(0, 4);
    }
    readonly property bool atStop: info !== null && info.st.atStop >= 0 && !info.st.after

    anchors.fill: parent
    color: "white"

    Settings {
        id: store
        fileName: root.settingsFile
        category: "voie"
        property string journeys: "[]"
        property string activeId: ""
        property string zoom: "trajet"
    }

    function exactNow() {
        return fixedNow > 0 ? fixedNow : Date.now();
    }

    function save() {
        store.journeys = JSON.stringify(journeys);
        store.activeId = activeId;
    }

    function matches(j, rec) {
        return j && j.num === rec.num && j.stops[rec.fromPos] && j.stops[rec.toPos]
            && j.stops[rec.fromPos].name === rec.from && j.stops[rec.toPos].name === rec.to;
    }

    // Loads the train of the active journey, then shows `then` if given.
    function refresh(then) {
        var rec = active, load = ++loads;
        missing = false;
        if (!dataReady || !rec) {
            jn = null;
            info = null;
            if (then)
                show(then);
            return;
        }
        var finish = function (j) {
            if (load !== root.loads)
                return;
            root.jn = j;
            root.missing = j === null;
            root.recompute();
            if (then)
                root.show(then);
        };
        TT.journey({ row: rec.row, day: rec.day, fromPos: rec.fromPos, toPos: rec.toPos,
                     num: rec.num, type: rec.type, pattern: rec.pattern, start: rec.start }, function (j) {
            if (load !== root.loads)
                return;
            if (root.matches(j, rec)) {
                // Journeys saved before the record kept the pattern: keep it
                // now, so the next start needs no trains file.
                if (rec.pattern === undefined) {
                    var full = JSON.parse(JSON.stringify(rec));
                    full.pattern = j.pattern;
                    full.start = j.start;
                    root.putJourney(full);
                }
                finish(j);
                return;
            }
            // The timetable changed with an update of the app: look the
            // train up again by number, date and stations.
            TT.findByNumber(rec.num, rec.date, function (list) {
                var found = list.filter(x => x.day === rec.day);
                var next = function (i) {
                    if (i >= found.length) {
                        finish(null);
                        return;
                    }
                    TT.journey({ row: found[i].row, day: rec.day, fromPos: 0, toPos: 0, num: found[i].num, type: found[i].type,
                                 pattern: found[i].pattern, start: found[i].start }, function (j2) {
                        var from = j2 ? j2.stops.findIndex(s => s.name === rec.from) : -1;
                        var to = j2 ? j2.stops.findIndex(s => s.name === rec.to) : -1;
                        if (from >= 0 && to > from) {
                            var fixed = JSON.parse(JSON.stringify(rec));
                            fixed.row = found[i].row;
                            fixed.pattern = found[i].pattern;
                            fixed.start = found[i].start;
                            fixed.fromPos = from;
                            fixed.toPos = to;
                            j2.fromPos = from;
                            j2.toPos = to;
                            root.putJourney(fixed);
                            finish(j2);
                        } else {
                            next(i + 1);
                        }
                    });
                };
                next(0);
            });
        });
    }

    function recompute() {
        info = jn && active ? Info.compute(jn, active, now, view !== "trajet") : null;
    }

    function putJourney(rec) {
        var list = journeys.slice(), found = false;
        for (var i = 0; i < list.length; i++)
            if (list[i].id === rec.id) {
                list[i] = rec;
                found = true;
            }
        if (!found)
            list.push(rec);
        list.sort((a, b) => (a.date + a.num).localeCompare(b.date + b.num));
        journeys = list;
        activeId = rec.id;
        save();
    }

    function setCalib(calib) {
        var rec = JSON.parse(JSON.stringify(active));
        rec.calib = calib;
        putJourney(rec);
        recompute();
    }

    function deleteActive() {
        journeys = journeys.filter(j => j.id !== activeId);
        activeId = journeys.length ? journeys[0].id : "";
        save();
        refresh();
    }

    function show(v) {
        if (trainViews.indexOf(v) >= 0 && !info)
            v = "trains";
        view = v;
        confirmDelete = false;
        if (v === "arrets")
            stopsView.showCurrent();
        if (v === "dessous")
            belowView.showCurrent();
    }

    function step(delta) {
        var i = trainViews.indexOf(view);
        if (i < 0 || !info)
            return;
        show(trainViews[(i + delta + trainViews.length) % trainViews.length]);
    }

    // The journey running now, leaving within 2 h or arrived less than 1 h
    // ago; the one leaving nearest to now when several match.
    function current() {
        var best = "", gap = 1e18;
        for (var i = 0; i < journeys.length; i++) {
            var j = journeys[i];
            if (!j.depMs || now < j.depMs - 2 * 3600000 || now > j.arrMs + 3600000)
                continue;
            if (Math.abs(now - j.depMs) < gap) {
                gap = Math.abs(now - j.depMs);
                best = j.id;
            }
        }
        return best;
    }

    Component.onCompleted: {
        zoom = store.zoom === "region" ? "region" : "trajet";
        TT.load(dataUrl.toString(), function (ok) {
            {
                root.dataFailed = !ok;
                root.dataReady = TT.ready();
                if (!root.dataReady)
                    return;
                try {
                    // Journeys that ended more than a week ago are dropped.
                    root.journeys = JSON.parse(store.journeys).filter(j => !j.arrMs || j.arrMs > root.now - 7 * 86400000);
                } catch (e) {
                    root.journeys = [];
                }
                root.activeId = root.current() || store.activeId;
                root.refresh(root.current() !== "" ? "trajet" : "trains");
                // The map comes after the first screen: a timer lets the
                // screen be drawn before the decoding starts.
                areaTimer.start();
            }
        });
    }

    Timer {
        id: areaTimer
        interval: 300
        onTriggered: {
            var t0 = Date.now();
            Area.load(root.dataUrl.toString(), function (ok) {
                console.log("voie: map loaded in " + (Date.now() - t0) + " ms");
                root.areaReady = ok;
                root.recompute();
            });
        }
    }

    onNowChanged: recompute()
    onViewChanged: recompute()
    onZoomChanged: store.zoom = zoom

    Timer {
        // Checked every 15 s, acted on when the minute changes.
        interval: 15000
        repeat: true
        running: root.fixedNow <= 0
        onTriggered: {
            var m = Math.floor(Date.now() / 60000) * 60000;
            if (m !== root.now)
                root.now = m;
        }
    }

    Item {
        id: content
        anchors.left: parent.left
        anchors.right: rail.left
        height: parent.height

        Text {
            anchors.centerIn: parent
            visible: !root.dataReady
            text: root.dataFailed ? "Données illisibles : réinstaller l'application" : "Chargement des horaires…"
            font.family: "Noto Sans"
            font.pixelSize: Math.round(40 * root.s)
        }

        TrajetView {
            objectName: "trajetView"
            anchors.fill: parent
            visible: root.dataReady && root.view === "trajet"
            s: root.s
            info: root.info
            jn: root.jn
            rec: root.active
            zoom: root.zoom
            areaReady: root.areaReady
            feedDate: root.feedDate
        }

        StopsView {
            id: stopsView
            objectName: "stopsView"
            anchors.fill: parent
            visible: root.dataReady && root.view === "arrets"
            s: root.s
            info: root.info
            jn: root.jn
            rec: root.active
            onArrivedHere: pos => root.setCalib(Object.assign(TT.arrivedAt(root.jn, pos, root.exactNow()), { label: "en gare de " + root.jn.stops[pos].name + " à " + Info.hm(root.exactNow()) }))
        }

        BelowView {
            id: belowView
            objectName: "belowView"
            anchors.fill: parent
            visible: root.dataReady && root.view === "dessous"
            s: root.s
            info: root.info
            onHereNow: (km, label) => root.setCalib(Info.calibAtKm(root.jn, km, root.exactNow(), label))
        }

        TrainsView {
            objectName: "trainsView"
            anchors.fill: parent
            visible: root.dataReady && root.view === "trains"
            s: root.s
            id: trainsView
            journeys: root.journeys
            activeId: root.activeId
            missing: root.missing
            feedDate: root.feedDate
            feedEnd: root.feedEnd
            status: "horloge " + Info.hm(root.now)
            onActivated: id => {
                root.activeId = id;
                root.confirmDelete = false;
                root.save();
                root.refresh();
            }
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: root.s

        RailButton {
            objectName: "zoomButton"
            s: root.s
            visible: root.view === "trajet"
            caption: "Zoom"
            value: root.zoom === "trajet" ? "Trajet" : "Région"
            onClicked: root.zoom = root.zoom === "trajet" ? "region" : "trajet"
        }
        RailButton {
            objectName: "sideButton"
            s: root.s
            visible: root.view === "dessous"
            caption: "Assis"
            value: root.active && root.active.backwards ? "Dos" : "Sens"
            onClicked: {
                var rec = JSON.parse(JSON.stringify(root.active));
                rec.backwards = !rec.backwards;
                root.putJourney(rec);
                root.recompute();
            }
        }
        RailButton {
            s: root.s
            visible: root.view !== "trajet"
            text: "Page ↑"
            enabled: root.view === "arrets" ? stopsView.page_ > 0 : root.view === "dessous" ? belowView.page > 0 : trainsView.page > 0
            onClicked: root.view === "arrets" ? stopsView.previousPage() : root.view === "dessous" ? belowView.previousPage() : trainsView.page--
        }
        RailButton {
            s: root.s
            visible: root.view !== "trajet"
            text: "Page ↓"
            enabled: root.view === "arrets" ? stopsView.page_ < stopsView.pages - 1 : root.view === "dessous" ? belowView.page < belowView.pages - 1 : trainsView.page < trainsView.pages - 1
            onClicked: root.view === "arrets" ? stopsView.nextPage() : root.view === "dessous" ? belowView.nextPage() : trainsView.page++
        }
        RailButton {
            objectName: "byNumber"
            s: root.s
            visible: root.view === "trains"
            enabled: root.dataReady
            text: "Numéro"
            onClicked: picker.startByNumber()
        }
        RailButton {
            objectName: "byStations"
            s: root.s
            visible: root.view === "trains"
            enabled: root.dataReady
            text: "Par gares"
            onClicked: picker.startByStations()
        }
        RailButton {
            objectName: "editButton"
            s: root.s
            visible: root.view === "trains"
            enabled: root.active !== null && root.jn !== null
            text: "Arrêts, place"
            onClicked: picker.edit(root.active)
        }
        RailButton {
            objectName: "returnButton"
            s: root.s
            visible: root.view === "trains"
            enabled: root.jn !== null
            text: "Retour"
            onClicked: {
                var to = root.jn.stops[root.active.toPos], from = root.jn.stops[root.active.fromPos];
                picker.startByStations({ name: to.name, ids: [to.id] }, { name: from.name, ids: [from.id] });
            }
        }
        RailButton {
            objectName: "deleteButton"
            s: root.s
            visible: root.view === "trains"
            enabled: root.active !== null
            text: root.confirmDelete ? "Confirmer" : "Supprimer"
            selected: root.confirmDelete
            onClicked: {
                if (root.confirmDelete) {
                    root.confirmDelete = false;
                    root.deleteActive();
                } else {
                    root.confirmDelete = true;
                }
            }
        }

        Item {
            width: 1
            height: Math.round(24 * root.s)
        }

        RailButton {
            objectName: "departButton"
            s: root.s
            text: "Départ"
            enabled: root.atStop && root.view !== "trains"
            onClicked: {
                var pos = root.info.st.atStop, t = root.exactNow();
                root.setCalib(Object.assign(TT.leftAt(root.jn, pos, t), { label: "départ de " + root.jn.stops[pos].name + " à " + Info.hm(t) }));
            }
        }
        RailButton {
            objectName: "delayButton"
            s: root.s
            text: "Retard"
            enabled: root.info !== null
            onClicked: {
                delayPad.draft = root.active.calib && root.active.calib.delay > 0 ? String(root.active.calib.delay) : "";
                root.delayEntry = true;
            }
        }
        RailButton {
            objectName: "tabTrajet"
            s: root.s
            text: "Trajet"
            selected: root.view === "trajet"
            enabled: root.info !== null
            onClicked: root.show("trajet")
        }
        RailButton {
            objectName: "tabArrets"
            s: root.s
            text: "Arrêts"
            selected: root.view === "arrets"
            enabled: root.info !== null
            onClicked: root.show("arrets")
        }
        RailButton {
            objectName: "tabDessous"
            s: root.s
            text: "Dessous"
            selected: root.view === "dessous"
            enabled: root.info !== null
            onClicked: root.show("dessous")
        }
        RailButton {
            objectName: "tabTrains"
            s: root.s
            text: "Trains"
            selected: root.view === "trains"
            onClicked: root.show("trains")
        }
        RailButton {
            objectName: "closeButton"
            s: root.s
            text: "Fermer"
            onClicked: root.close()
        }
    }

    JourneyPicker {
        id: picker
        objectName: "picker"
        anchors.fill: parent
        visible: step !== ""
        s: root.s
        now: root.now
        onSaved: rec => {
            root.putJourney(rec);
            root.refresh("trajet");
        }
    }

    Keypad {
        id: delayPad
        objectName: "delayPad"
        anchors.fill: parent
        visible: root.delayEntry
        s: root.s
        isNumber: true
        maxDigits: 3
        title: "Retard annoncé, en minutes (le train garde ce retard ; « Départ » ou un arrêt touché deux fois sont plus précis)"
        canReset: root.active !== null && root.active.calib !== null
        resetLabel: "À l'heure"
        onAccepted: digits => {
            root.delayEntry = false;
            root.setCalib({ delay: parseInt(digits, 10), at: -1, label: "saisi à " + Info.hm(root.exactNow()) });
        }
        onReset: {
            root.delayEntry = false;
            root.setCalib(null);
        }
        onCancelled: root.delayEntry = false
    }

    SwipeArea {
        anchors.fill: parent
        minTravel: 150 * root.s
        minDrag: 40 * root.s
        edge: 120 * root.s
        closeTravel: 400 * root.s
        onSwipedLeft: if (!picker.visible && !root.delayEntry) root.step(1)
        onSwipedRight: if (!picker.visible && !root.delayEntry) root.step(-1)
        onDragged: distance => {
            if (picker.visible || root.delayEntry || Math.abs(distance) < 150 * root.s)
                return;
            if (root.view === "arrets")
                distance > 0 ? stopsView.nextPage() : stopsView.previousPage();
            else if (root.view === "dessous")
                distance > 0 ? belowView.nextPage() : belowView.previousPage();
        }
        onSwipedUpFromBottom: root.close()
    }
}
