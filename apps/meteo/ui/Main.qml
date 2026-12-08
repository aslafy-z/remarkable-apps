pragma ComponentBehavior: Bound
import QtQuick 2.15
import Qt.labs.settings 1.0
import "meteo.js" as M

// Météo: Open-Meteo forecasts for saved places, drawn for e-ink. Requests go
// straight from QML with XMLHttpRequest; the last answer of each place is
// kept in the settings file, so the app shows something without network.
Rectangle {
    id: root

    // AppLoad: emit close() to leave; unloading() runs before teardown.
    signal close
    function unloading() {
        abortAll();
    }

    anchors.fill: parent
    color: "white"

    readonly property real s: width > 0 ? Math.max(0.3, width / 1404) : 1

    // Tests point these elsewhere.
    property string settingsFile: "/home/root/.config/meteo.ini"
    // function (url, callback(status, text)) replacing the network, or null.
    property var http: null
    // Fixed clock in ms for screenshots, 0 for the real one.
    property real fixedNow: 0
    // A forecast older than this is fetched again when shown, in ms.
    property real maxAge: 30 * 60 * 1000

    property real clock: Date.now()
    readonly property real nowMs: fixedNow > 0 ? fixedNow : clock

    // "now", "hours", "days", "day", "places", "search".
    property string view: "now"
    property string lastMain: "now"
    property int dayIndex: 0
    readonly property var mainViews: ["now", "hours", "days"]

    property var places: []
    property int current: 0
    readonly property var place: places.length > 0 ? places[Math.min(current, places.length - 1)] : M.defaultPlace
    property var forecast: null
    property real fetchedAt: 0
    property bool loading: false
    property string error: ""
    // Bumped on every cache write, so that bindings reading it re-run.
    property int cacheVersion: 0

    property string draft: ""
    property var results: []
    property string searchState: ""

    property var pending: ({})

    Settings {
        id: store
        fileName: root.settingsFile
        category: "meteo"
        property string places: ""
        property int current: 0
        property string cache: "{}"
    }

    Timer {
        // Refreshes the "x min ago" line and fetches again once stale.
        interval: 60 * 1000
        repeat: true
        running: true
        onTriggered: {
            root.clock = Date.now();
            if (!root.loading && root.nowMs - root.fetchedAt > root.maxAge)
                root.refresh(false);
        }
    }

    Timer {
        id: searchDelay
        interval: 700
        onTriggered: root.runSearch()
    }

    Component.onCompleted: {
        let saved = [];
        try {
            saved = JSON.parse(store.places || "[]");
        } catch (e) {
            saved = [];
        }
        places = saved.length > 0 ? saved : [M.defaultPlace];
        current = Math.max(0, Math.min(store.current, places.length - 1));
        showPlace();
    }

    function savePlaces() {
        store.places = JSON.stringify(places);
        store.current = current;
    }

    function readCache() {
        try {
            return JSON.parse(store.cache || "{}");
        } catch (e) {
            return {};
        }
    }

    // Cached current conditions of a place, for the list of places.
    function summary(p) {
        void cacheVersion;
        const entry = readCache()[M.placeKey(p)];
        if (!entry)
            return null;
        const c = entry.data.current;
        return { temp: c.temperature_2m, code: c.weather_code, day: c.is_day !== 0 };
    }

    // Shows the cached forecast of the current place, then fetches a newer
    // one if it is stale.
    function showPlace() {
        error = "";
        forecast = null;
        fetchedAt = 0;
        const entry = readCache()[M.placeKey(place)];
        if (entry) {
            try {
                forecast = M.parseForecast(entry.data);
                fetchedAt = entry.at;
            } catch (e) {
                forecast = null;
            }
        }
        refresh(false);
    }

    function refresh(force) {
        if (!force && forecast && nowMs - fetchedAt < maxAge)
            return;
        const p = place;
        loading = true;
        error = "";
        get("forecast", M.forecastUrl(p), (status, text) => {
            if (M.placeKey(p) !== M.placeKey(place))
                return;
            loading = false;
            if (status !== 200) {
                error = status === 0 ? "pas de réseau" : "erreur " + status;
                console.log("meteo: forecast failed", status, text.slice(0, 200));
                return;
            }
            let data;
            try {
                data = JSON.parse(text);
                forecast = M.parseForecast(data);
            } catch (e) {
                error = "réponse illisible";
                console.log("meteo: bad forecast", e);
                return;
            }
            fetchedAt = Date.now();
            const cache = readCache();
            cache[M.placeKey(p)] = { at: fetchedAt, data: data };
            // Only saved places keep a cache entry.
            const keep = {};
            for (const q of places) {
                const k = M.placeKey(q);
                if (cache[k])
                    keep[k] = cache[k];
            }
            store.cache = JSON.stringify(keep);
            cacheVersion++;
            console.log("meteo: forecast for", p.name, "at", M.hhmm(forecast.current.t, forecast.offset));
        });
    }

    // One request per kind at a time; a new one aborts the previous.
    function get(kind, url, done) {
        if (pending[kind])
            pending[kind].abort();
        if (http) {
            http(url, done);
            return;
        }
        const xhr = new XMLHttpRequest();
        let finished = false;
        const watchdog = Qt.createQmlObject("import QtQuick 2.15; Timer { interval: 20000 }", root);
        const finish = (status, text) => {
            if (finished)
                return;
            finished = true;
            watchdog.stop();
            watchdog.destroy();
            if (pending[kind] && pending[kind].xhr === xhr)
                delete pending[kind];
            done(status, text);
        };
        watchdog.triggered.connect(() => {
            xhr.abort();
            finish(0, "timeout");
        });
        pending[kind] = { xhr: xhr, abort: () => {
            finished = true;
            watchdog.stop();
            xhr.abort();
        } };
        xhr.onreadystatechange = () => {
            if (xhr.readyState === XMLHttpRequest.DONE)
                finish(xhr.status, xhr.responseText || "");
        };
        xhr.open("GET", url);
        xhr.send();
        watchdog.start();
    }

    function abortAll() {
        for (const k in pending)
            pending[k].abort();
        pending = {};
    }

    function choosePlace(i) {
        current = i;
        savePlaces();
        go(lastMain);
        showPlace();
    }

    function removePlace(i) {
        if (places.length <= 1)
            return;
        const list = places.slice();
        list.splice(i, 1);
        const shown = M.placeKey(place);
        places = list;
        let idx = list.findIndex(q => M.placeKey(q) === shown);
        current = idx >= 0 ? idx : 0;
        savePlaces();
        if (idx < 0)
            showPlace();
    }

    function movePlaceUp(i) {
        if (i <= 0)
            return;
        const list = places.slice();
        const shown = M.placeKey(place);
        const p = list[i];
        list[i] = list[i - 1];
        list[i - 1] = p;
        places = list;
        current = list.findIndex(q => M.placeKey(q) === shown);
        savePlaces();
    }

    function addPlace(p) {
        const key = M.placeKey(p);
        let idx = places.findIndex(q => M.placeKey(q) === key);
        if (idx < 0) {
            places = places.concat([{ name: p.name, detail: p.detail, lat: p.lat, lon: p.lon }]);
            idx = places.length - 1;
        }
        draft = "";
        results = [];
        searchState = "";
        choosePlace(idx);
    }

    function edit(text) {
        draft = text;
        results = [];
        searchState = text.trim().length >= 2 ? "busy" : "";
        searchDelay.restart();
    }

    function runSearch() {
        const q = draft.trim();
        if (q.length < 2)
            return;
        get("search", M.geocodeUrl(q), (status, text) => {
            if (q !== draft.trim())
                return;
            if (status !== 200) {
                searchState = "error";
                return;
            }
            try {
                results = M.parsePlaces(text);
                searchState = "done";
            } catch (e) {
                searchState = "error";
            }
        });
    }

    function go(v) {
        if (mainViews.indexOf(v) >= 0)
            lastMain = v;
        view = v;
    }

    function back() {
        if (view === "day")
            go("days");
        else if (view === "places")
            go(lastMain);
        else if (view === "search")
            go("places");
    }

    // Swipe left or up: forward; right or down: back.
    function turn(dir) {
        if (view === "day") {
            if (dir < 0)
                back();
            else if (forecast)
                dayIndex = Math.min(forecast.days.length - 1, dayIndex + 1);
            return;
        }
        if (view === "places") {
            if (dir < 0)
                back();
            return;
        }
        const i = mainViews.indexOf(view);
        if (i >= 0)
            go(mainViews[Math.max(0, Math.min(mainViews.length - 1, i + dir))]);
    }

    function openDay(i) {
        dayIndex = i;
        go("day");
    }

    // Content area: everything left of the rail.
    Item {
        id: content
        anchors.left: parent.left
        anchors.right: rail.left
        anchors.top: parent.top
        anchors.bottom: parent.bottom
        anchors.margins: Math.round(32 * root.s)

        Column {
            id: header
            width: parent.width
            spacing: Math.round(2 * root.s)

            Text {
                objectName: "placeName"
                width: parent.width
                text: root.place.name
                elide: Text.ElideRight
                textFormat: Text.PlainText
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(46 * root.s)
            }
            Text {
                objectName: "status"
                width: parent.width
                elide: Text.ElideRight
                font.family: "Noto Sans"
                font.pixelSize: Math.round(24 * root.s)
                text: M.statusLine(root.place.detail,
                    root.fetchedAt > 0 ? Qt.formatTime(new Date(root.fetchedAt), "HH:mm") : "",
                    root.fetchedAt > 0 ? M.ago(root.fetchedAt, root.nowMs) : "",
                    root.loading, root.error)
            }
            Rectangle {
                width: parent.width
                height: Math.max(2, Math.round(3 * root.s))
                color: "black"
            }
        }

        Item {
            id: body
            anchors.top: header.bottom
            anchors.topMargin: Math.round(18 * root.s)
            anchors.bottom: parent.bottom
            width: parent.width

            Text {
                visible: root.forecast === null && (root.view !== "places")
                anchors.centerIn: parent
                width: parent.width
                horizontalAlignment: Text.AlignHCenter
                wrapMode: Text.WordWrap
                text: root.loading ? "Chargement des prévisions..." : "Pas de prévision en cache.\nConnectez la tablette au Wi-Fi puis touchez Actualiser."
                font.family: "Noto Sans"
                font.pixelSize: Math.round(32 * root.s)
            }

            NowView {
                objectName: "nowView"
                anchors.fill: parent
                visible: root.view === "now"
                s: root.s
                forecast: root.forecast
                nowMs: root.nowMs
                onDayChosen: index => root.openDay(index)
            }
            HoursChart {
                objectName: "hoursView"
                anchors.fill: parent
                visible: root.view === "hours"
                s: root.s
                step: 3
                offset: root.forecast ? root.forecast.offset : 0
                hours: root.forecast ? root.forecast.hours.slice(
                    M.hourIndex(root.forecast.hours, Math.floor(root.nowMs / 1000)),
                    M.hourIndex(root.forecast.hours, Math.floor(root.nowMs / 1000)) + 48) : []
            }
            DaysView {
                objectName: "daysView"
                anchors.fill: parent
                visible: root.view === "days"
                s: root.s
                forecast: root.forecast
                nowMs: root.nowMs
                onDayChosen: index => root.openDay(index)
            }
            DayView {
                objectName: "dayView"
                anchors.fill: parent
                visible: root.view === "day"
                s: root.s
                forecast: root.forecast
                index: root.dayIndex
                nowMs: root.nowMs
            }
            PlacesView {
                objectName: "placesView"
                anchors.fill: parent
                visible: root.view === "places"
                s: root.s
                places: root.places
                current: root.current
                summary: p => root.summary(p)
                onChosen: index => root.choosePlace(index)
                onRemoved: index => root.removePlace(index)
                onMoved: index => root.movePlaceUp(index)
                onAddRequested: {
                    root.edit("");
                    root.go("search");
                }
            }
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: root.s

        RailButton {
            objectName: "railBack"
            s: root.s
            text: "Retour"
            enabled: root.view === "day" || root.view === "places"
            onClicked: root.back()
        }
        RailButton {
            objectName: "railPlace"
            s: root.s
            caption: "Lieu"
            value: root.place.name
            selected: root.view === "places"
            onClicked: root.go(root.view === "places" ? root.lastMain : "places")
        }
        RailButton {
            objectName: "railNow"
            s: root.s
            text: "Maintenant"
            selected: root.view === "now"
            onClicked: root.go("now")
        }
        RailButton {
            objectName: "railHours"
            s: root.s
            text: "48 h"
            selected: root.view === "hours"
            onClicked: root.go("hours")
        }
        RailButton {
            objectName: "railDays"
            s: root.s
            text: "10 jours"
            selected: root.view === "days" || root.view === "day"
            onClicked: root.go("days")
        }
        RailButton {
            objectName: "railRefresh"
            s: root.s
            text: root.loading ? "..." : "Actualiser"
            onClicked: root.refresh(true)
        }
        RailButton {
            objectName: "railClose"
            s: root.s
            text: "Fermer"
            onClicked: root.close()
        }
    }

    SearchView {
        objectName: "searchView"
        anchors.fill: parent
        visible: root.view === "search"
        s: root.s
        draft: root.draft
        results: root.results
        state_: root.searchState
        onEdited: text => root.edit(text)
        onPicked: p => root.addPlace(p)
        onCancelled: root.back()
    }

    SwipeArea {
        anchors.fill: parent
        z: 100
        minTravel: Math.round(150 * root.s)
        edge: Math.round(120 * root.s)
        closeTravel: Math.round(450 * root.s)
        onSwipedLeft: root.turn(1)
        onSwipedRight: root.turn(-1)
        onDragged: distance => {
            if (root.view !== "search")
                root.turn(distance > 0 ? 1 : -1);
        }
        onSwipedUpFromBottom: root.close()
    }
}
