pragma ComponentBehavior: Bound
import QtQuick 2.15
import "Geo.js" as Geo
import "Timetable.js" as TT
import "Info.js" as Info

// Adds or edits a journey. By number: keypad, then the trains with that
// number on the chosen day, then the stops. By stations: departure and
// arrival searches, then the trains between them that day, then the
// stops. Every step's controls sit in its own rail.
Rectangle {
    id: picker

    property real s: 1
    property real now: 0
    // "number", "from", "to", "results", "stops"
    property string step: ""
    property string date: ""
    property string number: ""
    property var fromStation: null
    property var toStation: null
    property var results: []
    property bool searching: false
    property var record: null       // journey being edited
    property var jn: null           // its train
    property string setting: "to"   // which end a tap on a stop sets
    property int page: 0
    property bool typingSeat: false
    // Counts searches: results of an older one are dropped.
    property int searches: 0

    readonly property real pad: Math.round(32 * s)
    readonly property real rowHeight: Math.round(92 * s)
    readonly property int rowsPerPage: Math.max(1, Math.floor((height - Math.round(260 * s)) / rowHeight))
    readonly property int count: step === "results" ? results.length : step === "stops" && jn ? jn.stops.length : 0
    readonly property int pages: Math.max(1, Math.ceil(count / rowsPerPage))

    signal saved(var record)
    signal cancelled

    function today() {
        return TT.parisDate(now);
    }

    function startByNumber() {
        date = today();
        number = "";
        record = null;
        step = "number";
        keypad.draft = "";
    }

    function startByStations(fromIds, toIds) {
        date = today();
        number = "";
        record = null;
        fromStation = fromIds || null;
        toStation = toIds || null;
        if (fromStation && toStation)
            search();
        else
            step = "from";
        keyboard.draft = "";
    }

    function edit(rec) {
        record = JSON.parse(JSON.stringify(rec));
        loadStops();
    }

    function search() {
        searching = true;
        results = [];
        page = 0;
        step = "results";
        var id = ++searches;
        var done = function (list) {
            if (id !== picker.searches)
                return;
            searching = false;
            results = list;
            // Today, open on the first train that has not left yet.
            if (date === today()) {
                for (var i = 0; i < list.length; i++)
                    if (list[i].dep >= picker.now - 10 * 60000) {
                        page = Math.floor(i / rowsPerPage);
                        break;
                    }
            }
        };
        if (number !== "")
            TT.findByNumber(number, date, done);
        else
            TT.findBetween(fromStation.ids, toStation.ids, date, done);
    }

    function choose(r) {
        record = {
            id: "j" + Date.now(), num: r.num, type: r.type, pattern: r.pattern, start: r.start, day: r.day, date: date, row: r.row,
            fromPos: r.fromPos, toPos: r.toPos, calib: null, seat: "", backwards: false
        };
        loadStops();
    }

    function loadStops() {
        jn = null;
        page = 0;
        step = "stops";
        var id = ++searches;
        TT.journey({ row: record.row, day: record.day, fromPos: record.fromPos, toPos: record.toPos,
                     num: record.num, type: record.type, pattern: record.pattern, start: record.start }, function (j) {
            if (id !== picker.searches)
                return;
            picker.jn = j;
            picker.page = Math.floor(record.fromPos / rowsPerPage);
        });
    }

    function tapStop(pos) {
        var r = JSON.parse(JSON.stringify(record));
        var flag = jn.stops[pos].flag;
        if (setting === "from" && pos < r.toPos && (flag & 1) === 0)
            r.fromPos = pos;
        else if (setting === "to" && pos > r.fromPos && (flag & 2) === 0)
            r.toPos = pos;
        record = r;
    }

    function shiftDate(n) {
        date = TT.addDays(date, n);
        search();
    }

    function stationResults(draft) {
        return TT.searchStations(draft, 7).map(function (st) {
            return { title: st.name, subtitle: st.city ? st.ids.length + " gares" : "", value: st };
        });
    }

    color: "white"

    MouseArea {
        anchors.fill: parent
    }

    Item {
        id: pane
        anchors.left: parent.left
        anchors.right: rail.left
        height: parent.height
        visible: picker.step === "results" || picker.step === "stops"

        Header {
            id: header
            width: parent.width
            s: picker.s
            title: picker.step === "stops" && picker.record ? picker.record.type + " " + picker.record.num
                : picker.number !== "" ? "Train " + picker.number : (picker.fromStation ? picker.fromStation.name : "") + " → " + (picker.toStation ? picker.toStation.name : "")
            status: Geo.dayLabel(Date.UTC(parseInt(picker.date.slice(0, 4)), parseInt(picker.date.slice(5, 7)) - 1, parseInt(picker.date.slice(8, 10)))) + " " + picker.date.slice(0, 4)
        }

        Text {
            id: help
            anchors.top: header.bottom
            anchors.topMargin: Math.round(12 * picker.s)
            x: picker.pad
            width: parent.width - 2 * picker.pad
            wrapMode: Text.WordWrap
            font.family: "Noto Sans"
            font.pixelSize: Math.round(26 * picker.s)
            text: {
                if (picker.step === "stops")
                    return picker.jn ? "Montée : " + picker.jn.stops[picker.record.fromPos].name + " · Descente : " + picker.jn.stops[picker.record.toPos].name
                        + (picker.record.seat ? " · " + picker.record.seat : "") + "\nChoisir « Montée » ou « Descente » à droite, puis toucher l'arrêt." : "Chargement…";
                if (picker.searching)
                    return "Recherche…";
                if (!TT.covers(picker.date))
                    return "Hors horaires : les horaires embarqués vont du " + TT.index.feed.start.slice(6, 8) + "/" + TT.index.feed.start.slice(4, 6) + " au " + TT.index.feed.end.slice(6, 8) + "/" + TT.index.feed.end.slice(4, 6) + "/" + TT.index.feed.end.slice(0, 4) + ".";
                if (picker.results.length === 0)
                    return picker.number !== "" ? "Train inconnu à cette date (Jour − / Jour + à droite)." : "Aucun train direct ce jour-là.";
                return picker.results.length + " train" + (picker.results.length > 1 ? "s" : "") + (picker.results.some(function (r) { return r.neighbour; }) ? " (numéro voisin : le train change parfois de numéro en route)" : "") + " · page " + (picker.page + 1) + " / " + picker.pages;
            }
        }

        Column {
            anchors.top: help.bottom
            anchors.topMargin: Math.round(12 * picker.s)
            x: picker.pad
            width: parent.width - 2 * picker.pad

            Repeater {
                model: Math.max(0, Math.min(picker.rowsPerPage, picker.count - picker.page * picker.rowsPerPage))

                Rectangle {
                    id: row
                    required property int index
                    readonly property int at: picker.page * picker.rowsPerPage + index
                    readonly property var r: picker.step === "results" ? picker.results[at] : null
                    readonly property var stop: picker.step === "stops" && picker.jn ? picker.jn.stops[at] : null
                    readonly property bool inside: stop !== null && at >= picker.record.fromPos && at <= picker.record.toPos
                    readonly property bool edge: stop !== null && (at === picker.record.fromPos || at === picker.record.toPos)
                    objectName: (picker.step === "results" ? "train-" : "pick-") + at
                    width: parent.width
                    height: picker.rowHeight
                    color: area.armed || row.edge ? "black" : "white"

                    Rectangle {
                        anchors.bottom: parent.bottom
                        width: parent.width
                        height: 1
                        color: "#808080"
                    }
                    Column {
                        x: Math.round(14 * picker.s)
                        width: parent.width - 2 * x
                        anchors.verticalCenter: parent.verticalCenter
                        Text {
                            width: parent.width
                            color: area.armed || row.edge ? "white" : "black"
                            elide: Text.ElideRight
                            textFormat: Text.PlainText
                            font.family: "Noto Sans"
                            font.bold: row.r !== null || row.inside
                            font.pixelSize: Math.round(32 * picker.s)
                            text: row.r ? Info.hm(row.r.dep) + " → " + Info.hm(row.r.arr) + "   " + row.r.type + " " + row.r.num
                                : row.stop ? Info.hm(row.at === 0 ? row.stop.dep : row.stop.arr) + "   " + row.stop.name
                                    + (row.at === picker.record.fromPos ? " · montée" : row.at === picker.record.toPos ? " · descente" : "") : ""
                        }
                        Text {
                            width: parent.width
                            color: area.armed || row.edge ? "white" : "black"
                            elide: Text.ElideRight
                            textFormat: Text.PlainText
                            font.family: "Noto Sans"
                            font.pixelSize: Math.round(24 * picker.s)
                            text: row.r ? row.r.from + " → " + row.r.to + " · " + Geo.duration((row.r.arr - row.r.dep) / 60000) + (row.r.day !== picker.date ? " · parti la veille" : "")
                                : row.stop ? (row.stop.flag === 3 ? "sans arrêt voyageurs" : row.stop.flag === 1 ? "descente seulement" : row.stop.flag === 2 ? "montée seulement" : "") : ""
                        }
                    }
                    TapArea {
                        id: area
                        anchors.fill: parent
                        slop: Math.round(40 * picker.s)
                        onTapped: {
                            if (row.r)
                                picker.choose(row.r);
                            else if (row.stop)
                                picker.tapStop(row.at);
                        }
                    }
                }
            }
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: picker.s
        visible: pane.visible

        RailButton {
            s: picker.s
            text: "Page ↑"
            enabled: picker.page > 0
            onClicked: picker.page--
        }
        RailButton {
            s: picker.s
            text: "Page ↓"
            enabled: picker.page < picker.pages - 1
            onClicked: picker.page++
        }
        RailButton {
            objectName: "dayMinus"
            s: picker.s
            visible: picker.step === "results"
            text: "Jour −"
            onClicked: picker.shiftDate(-1)
        }
        RailButton {
            objectName: "dayPlus"
            s: picker.s
            visible: picker.step === "results"
            text: "Jour +"
            onClicked: picker.shiftDate(1)
        }
        RailButton {
            objectName: "setFrom"
            s: picker.s
            visible: picker.step === "stops"
            text: "Montée"
            selected: picker.setting === "from"
            onClicked: picker.setting = "from"
        }
        RailButton {
            objectName: "setTo"
            s: picker.s
            visible: picker.step === "stops"
            text: "Descente"
            selected: picker.setting === "to"
            onClicked: picker.setting = "to"
        }
        RailButton {
            objectName: "seatButton"
            s: picker.s
            visible: picker.step === "stops"
            text: "Place"
            onClicked: {
                keyboard.draft = picker.record.seat || "";
                picker.typingSeat = true;
            }
        }
        RailButton {
            objectName: "pickerSave"
            s: picker.s
            visible: picker.step === "stops"
            enabled: picker.jn !== null
            text: "Enregistrer"
            selected: true
            onClicked: {
                var r = JSON.parse(JSON.stringify(picker.record));
                r.from = picker.jn.stops[r.fromPos].name;
                r.to = picker.jn.stops[r.toPos].name;
                r.depMs = picker.jn.stops[r.fromPos].dep;
                r.arrMs = picker.jn.stops[r.toPos].arr;
                picker.step = "";
                picker.number = "";
                picker.saved(r);
            }
        }
        RailButton {
            objectName: "pickerCancel"
            s: picker.s
            text: "Annuler"
            onClicked: {
                picker.searches++;
                picker.step = "";
                picker.number = "";
                picker.cancelled();
            }
        }
    }

    Keypad {
        id: keypad
        objectName: "numberPad"
        anchors.fill: parent
        visible: picker.step === "number"
        s: picker.s
        isNumber: true
        title: "Numéro du train (sur le billet), pour aujourd'hui ; le jour se change ensuite"
        onAccepted: digits => {
            picker.number = digits;
            picker.search();
        }
        onCancelled: {
            picker.step = "";
            picker.cancelled();
        }
    }

    Keyboard {
        id: keyboard
        objectName: "stationKeyboard"
        anchors.fill: parent
        visible: picker.step === "from" || picker.step === "to" || picker.typingSeat
        s: picker.s
        mode: picker.typingSeat ? "text" : "search"
        title: picker.typingSeat ? "Voiture et place (par exemple « voiture 14, place 82 »)" : picker.step === "from" ? "Gare de départ" : "Gare d'arrivée"
        placeholder: picker.typingSeat ? "" : "ville ou gare"
        results: picker.typingSeat ? [] : picker.stationResults(draft)
        onPicked: index => {
            var st = results[index].value;
            draft = "";
            if (picker.step === "from") {
                picker.fromStation = st;
                picker.step = "to";
            } else {
                picker.toStation = st;
                picker.number = "";
                picker.search();
            }
        }
        onAccepted: text => {
            var r = JSON.parse(JSON.stringify(picker.record));
            r.seat = text;
            picker.record = r;
            picker.typingSeat = false;
        }
        onCancelled: {
            if (picker.typingSeat) {
                picker.typingSeat = false;
                return;
            }
            picker.step = "";
            picker.cancelled();
        }
    }
}
