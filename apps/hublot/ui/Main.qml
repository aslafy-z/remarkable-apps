pragma ComponentBehavior: Bound
import QtQuick 2.15
import Qt.labs.settings 1.0
import "Geo.js" as Geo
import "World.js" as World
import "Flight.js" as Flight
import "Info.js" as Info

// Hublot: an offline flight companion. Everything is estimated from the
// tablet clock and the flight typed in: no GPS, no network.
Rectangle {
    id: root

    signal close
    function unloading() {
    }

    // Settings file; the tests point it elsewhere.
    property string settingsFile: "/home/root/.config/hublot.ini"
    // Instant used instead of the clock when > 0 (tests).
    property real fixedNow: 0
    // Where the data files are; the tests use the sources.
    property url dataUrl: Qt.resolvedUrl("data/")

    readonly property real s: width / 1404
    property real now: fixedNow > 0 ? fixedNow : Math.floor(Date.now() / 60000) * 60000
    property bool dataReady: false
    property bool dataFailed: false
    property var flights: []
    property string activeId: ""
    // "map", "below", "clocks" or "flights"
    property string view: "flights"
    property string zoom: "route"
    property bool editing: false
    property bool takeoffEntry: false
    property bool confirmDelete: false
    property var resolved: null
    property var info: null

    readonly property var activeFlight: {
        for (var i = 0; i < flights.length; i++)
            if (flights[i].id === activeId)
                return flights[i];
        return null;
    }
    readonly property var flightViews: ["map", "below", "clocks"]

    anchors.fill: parent
    color: "white"

    Settings {
        id: store
        fileName: root.settingsFile
        category: "hublot"
        property string flights: "[]"
        property string activeId: ""
        property string zoom: "route"
    }

    function refresh() {
        resolved = dataReady && activeFlight ? Flight.resolve(activeFlight) : null;
        recompute();
    }

    function recompute() {
        info = resolved ? Info.compute(resolved, now, view !== "map") : null;
    }

    // The exact instant, for recalibrations: `now` is floored to the minute
    // and may lag by up to 75 s, 20 km at cruise speed.
    function exactNow() {
        return fixedNow > 0 ? fixedNow : Date.now();
    }

    function save() {
        store.flights = JSON.stringify(flights);
        store.activeId = activeId;
    }

    function putFlight(f) {
        var list = flights.slice();
        var found = false;
        for (var i = 0; i < list.length; i++)
            if (list[i].id === f.id) {
                list[i] = f;
                found = true;
            }
        if (!found)
            list.push(f);
        list.sort((a, b) => (a.date + a.time).localeCompare(b.date + b.time));
        flights = list;
        activeId = f.id;
        save();
        refresh();
    }

    function deleteActive() {
        flights = flights.filter(f => f.id !== activeId);
        activeId = flights.length ? flights[0].id : "";
        save();
        refresh();
    }

    function show(v) {
        if (flightViews.indexOf(v) >= 0 && !resolved)
            v = "flights";
        view = v;
        confirmDelete = false;
        if (v === "below")
            below.showCurrent();
    }

    function step(delta) {
        var i = flightViews.indexOf(view);
        if (i < 0 || !resolved)
            return;
        show(flightViews[(i + delta + flightViews.length) % flightViews.length]);
    }

    // Takeoff typed in departure local time: the instant closest to now.
    function takeoffFrom(digits) {
        var rule = resolved.depRule;
        var wall = new Date(Geo.wallOf(rule, now));
        var best = null;
        for (var k = -1; k <= 1; k++) {
            var t = Geo.localToUtc(rule, wall.getUTCFullYear(), wall.getUTCMonth() + 1, wall.getUTCDate() + k, parseInt(digits.slice(0, 2), 10), parseInt(digits.slice(2), 10));
            if (best === null || Math.abs(t - now) < Math.abs(best - now))
                best = t;
        }
        return best;
    }

    function nowDigits() {
        if (!resolved)
            return "";
        return Geo.hhmm(Geo.wallOf(resolved.depRule, now)).replace(":", "");
    }

    Component.onCompleted: {
        zoom = store.zoom === "region" ? "region" : "route";
        World.loadAll(dataUrl.toString(), function (ok) {
            root.dataFailed = !ok;
            root.dataReady = World.ready();
            if (!root.dataReady)
                return;
            // Read only now: the flight list resolves airport codes, which
            // needs the data.
            try {
                root.flights = JSON.parse(store.flights);
            } catch (e) {
                root.flights = [];
            }
            root.activeId = store.activeId;
            var current = Flight.current(root.flights, root.now);
            if (current !== "")
                root.activeId = current;
            root.refresh();
            root.show(current !== "" && root.resolved ? "map" : "flights");
        });
    }

    onNowChanged: recompute()
    onViewChanged: recompute()
    onZoomChanged: store.zoom = zoom

    Timer {
        // Checked every 15 s, acted on when the minute changes: the screen
        // updates once a minute, close to the minute boundary.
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
            text: root.dataFailed ? "Données illisibles : réinstaller l'application" : "Chargement des cartes…"
            font.family: "Noto Sans"
            font.pixelSize: Math.round(40 * root.s)
        }

        MapView {
            id: mapView
            objectName: "mapView"
            anchors.fill: parent
            visible: root.dataReady && root.view === "map"
            s: root.s
            info: root.info
            r: root.resolved
            zoom: root.zoom
            now: root.now
            hasRegionData: root.dataReady
        }

        BelowView {
            id: below
            objectName: "belowView"
            anchors.fill: parent
            visible: root.dataReady && root.view === "below"
            s: root.s
            info: root.info
            onRecalibrate: (distance, label) => {
                root.putFlight(Flight.withPositionAt(root.activeFlight, root.resolved, distance, label, root.exactNow()));
            }
        }

        ClocksView {
            objectName: "clocksView"
            anchors.fill: parent
            visible: root.dataReady && root.view === "clocks"
            s: root.s
            info: root.info
        }

        FlightsView {
            objectName: "flightsView"
            anchors.fill: parent
            visible: root.dataReady && root.view === "flights"
            s: root.s
            flights: root.flights
            activeId: root.activeId
            status: root.info ? root.info.status : "estimé · " + Geo.hhmm(root.now) + " UTC"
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

        // View-specific buttons first (top), then the ones that never move.
        RailButton {
            objectName: "zoomButton"
            s: root.s
            visible: root.view === "map"
            caption: "Zoom"
            value: root.zoom === "route" ? "Route" : "Région"
            onClicked: root.zoom = root.zoom === "route" ? "region" : "route"
        }
        RailButton {
            s: root.s
            visible: root.view === "below"
            text: "Page ↑"
            enabled: below.page > 0
            onClicked: below.previousPage()
        }
        RailButton {
            s: root.s
            visible: root.view === "below"
            text: "Page ↓"
            enabled: below.page < below.pages - 1
            onClicked: below.nextPage()
        }
        RailButton {
            objectName: "newButton"
            s: root.s
            visible: root.view === "flights"
            enabled: root.dataReady
            text: "Nouveau"
            onClicked: {
                editor.start(Flight.blank(), true);
                root.editing = true;
            }
        }
        RailButton {
            objectName: "editButton"
            s: root.s
            visible: root.view === "flights"
            enabled: root.activeFlight !== null
            text: "Modifier"
            onClicked: {
                editor.start(root.activeFlight, false);
                root.editing = true;
            }
        }
        RailButton {
            objectName: "returnButton"
            s: root.s
            visible: root.view === "flights"
            enabled: root.activeFlight !== null
            text: "Vol retour"
            onClicked: {
                editor.start(Flight.returnOf(root.activeFlight, root.resolved), false);
                editor.editing = "time";
                root.editing = true;
            }
        }
        RailButton {
            objectName: "deleteButton"
            s: root.s
            visible: root.view === "flights"
            enabled: root.activeFlight !== null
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
            objectName: "takeoffButton"
            s: root.s
            text: "Décollé"
            enabled: root.resolved !== null
            onClicked: {
                takeoffPad.draft = root.nowDigits();
                root.takeoffEntry = true;
            }
        }
        RailButton {
            objectName: "tabMap"
            s: root.s
            text: "Carte"
            selected: root.view === "map"
            enabled: root.resolved !== null
            onClicked: root.show("map")
        }
        RailButton {
            objectName: "tabBelow"
            s: root.s
            text: "Dessous"
            selected: root.view === "below"
            enabled: root.resolved !== null
            onClicked: root.show("below")
        }
        RailButton {
            objectName: "tabClocks"
            s: root.s
            text: "Heures"
            selected: root.view === "clocks"
            enabled: root.resolved !== null
            onClicked: root.show("clocks")
        }
        RailButton {
            objectName: "tabFlights"
            s: root.s
            text: "Vols"
            selected: root.view === "flights"
            onClicked: root.show("flights")
        }
        RailButton {
            objectName: "closeButton"
            s: root.s
            text: "Fermer"
            onClicked: root.close()
        }
    }

    FlightEditor {
        id: editor
        objectName: "editor"
        anchors.fill: parent
        visible: root.editing
        s: root.s
        now: root.now
        onSaved: f => {
            root.editing = false;
            root.putFlight(f);
            root.show(root.resolved ? "map" : "flights");
        }
        onCancelled: root.editing = false
    }

    Keypad {
        id: takeoffPad
        objectName: "takeoffPad"
        anchors.fill: parent
        visible: root.takeoffEntry
        s: root.s
        title: root.resolved ? "Heure réelle du décollage, heure de " + root.resolved.dep.city : ""
        nowDigits: root.nowDigits()
        canReset: root.activeFlight !== null && root.activeFlight.calib !== ""
        hint: draft => {
            if (draft.length !== 4 || !root.resolved)
                return "";
            const t = root.takeoffFrom(draft);
            var shift = Math.round((t - root.resolved.takeoff) / 60000);
            return "écart avec l'horaire du modèle : " + (shift >= 0 ? "+" : "−") + Geo.duration(Math.abs(shift)) + " · arrivée ≈ " + Geo.hhmm(Geo.wallOf(root.resolved.arrRule, root.resolved.inBlock + shift * 60000)) + " " + (root.resolved.arr.iata || root.resolved.arr.icao);
        }
        onAccepted: digits => {
            root.takeoffEntry = false;
            root.putFlight(Flight.withTakeoff(root.activeFlight, root.resolved, root.takeoffFrom(digits)));
        }
        onReset: {
            root.takeoffEntry = false;
            root.putFlight(Flight.withoutCalibration(root.activeFlight));
        }
        onCancelled: root.takeoffEntry = false
    }

    SwipeArea {
        anchors.fill: parent
        minTravel: 150 * root.s
        minDrag: 40 * root.s
        edge: 120 * root.s
        closeTravel: 400 * root.s
        onSwipedLeft: if (!root.editing && !root.takeoffEntry) root.step(1)
        onSwipedRight: if (!root.editing && !root.takeoffEntry) root.step(-1)
        onDragged: distance => {
            if (root.editing || root.takeoffEntry || root.view !== "below" || Math.abs(distance) < 150 * root.s)
                return;
            if (distance > 0)
                below.nextPage();
            else
                below.previousPage();
        }
        onSwipedUpFromBottom: root.close()
    }
}
