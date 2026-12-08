pragma ComponentBehavior: Bound
import QtQuick 2.15
import "Geo.js" as Geo
import "World.js" as World
import "Flight.js" as Flight

// Edits one flight. A new flight is entered as a guided chain: departure,
// arrival, departure time, block time, each step opening the next one, so
// that CDG → NRT 10:25 + 12 h 05 takes about 18 taps.
Rectangle {
    id: editor

    property real s: 1
    property var flight: Flight.blank()
    property real now: 0
    // Field being typed: "", "dep", "arr", "via0".."via2", "time", "value", "num"
    property string editing: ""
    property bool guided: false

    readonly property real pad: Math.round(32 * s)
    readonly property var depAirport: World.airport(flight.dep)
    readonly property var arrAirport: World.airport(flight.arr)
    readonly property var resolved: Flight.resolve(flight)

    signal saved(var flight)
    signal cancelled

    function start(f, isNew) {
        flight = Flight.clone(f);
        guided = isNew;
        editing = isNew ? "dep" : "";
    }

    function apply(change) {
        var f = Flight.clone(flight);
        change(f);
        // A recalibration belongs to the old schedule.
        f.shift = 0;
        f.calib = "";
        f.calD = 0;
        flight = f;
    }

    function advance(from) {
        if (!guided) {
            editing = "";
            return;
        }
        var chain = ["dep", "arr", "time", "value"];
        var i = chain.indexOf(from);
        editing = i >= 0 && i < chain.length - 1 ? chain[i + 1] : "";
        if (editing === "")
            guided = false;
    }

    // Today at the departure airport, or on the tablet before one is chosen.
    function todayAtDeparture() {
        return depAirport && depAirport.tz >= 0 ? Flight.localDate(World.rule(depAirport.tz), now) : Flight.today(now);
    }

    function airportLabel(a) {
        return a ? (a.iata || a.icao) + " · " + a.city + (a.name !== a.city ? " · " + a.name : "") : "à choisir";
    }

    function cityOf(a) {
        return a ? a.city : "l'aéroport";
    }

    // Cruise speeds outside what airliners do hint at a typing mistake. Short
    // hops cruise slower and spend more of their time climbing.
    function speedWarning(r) {
        var kmh = r.profile.speed * 60;
        var low = r.route.length < 800 ? 250 : r.route.length < 2500 ? 400 : 550;
        return kmh > 1050 ? " : durée trop courte ?" : kmh < low ? " : durée trop longue ?" : "";
    }

    // Shown under the keypad while a time is typed: what it implies.
    function hintFor(field, draft) {
        if (draft.length !== 4)
            return "";
        var f = Flight.clone(flight);
        if (field === "time")
            f.time = draft;
        else if (f.mode === "arrival")
            f.arrTime = draft;
        else
            f.block = parseInt(draft.slice(0, 2), 10) * 60 + parseInt(draft.slice(2), 10);
        var s = Flight.summary(f);
        return s === "incomplet" ? "" : s;
    }

    color: "white"

    MouseArea {
        anchors.fill: parent
    }

    component FieldRow: Rectangle {
        id: row
        property string caption: ""
        property string value: ""
        signal tapped
        width: parent ? parent.width : 0
        height: Math.round(108 * editor.s)
        color: area.armed ? "black" : "white"

        Rectangle {
            anchors.bottom: parent.bottom
            width: parent.width
            height: 1
            color: "#808080"
        }
        Column {
            x: Math.round(12 * editor.s)
            width: parent.width - 2 * x
            anchors.verticalCenter: parent.verticalCenter
            Text {
                width: parent.width
                text: row.caption
                color: area.armed ? "white" : "black"
                elide: Text.ElideRight
                font.family: "Noto Sans"
                font.pixelSize: Math.round(24 * editor.s)
            }
            Text {
                width: parent.width
                text: row.value
                color: area.armed ? "white" : "black"
                elide: Text.ElideRight
                textFormat: Text.PlainText
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(36 * editor.s)
            }
        }
        TapArea {
            id: area
            anchors.fill: parent
            slop: Math.round(40 * editor.s)
            onTapped: row.tapped()
        }
    }

    Item {
        id: pane
        anchors.left: parent.left
        anchors.right: rail.left
        height: parent.height

        Header {
            id: header
            width: parent.width
            s: editor.s
            title: editor.flight.dep && editor.flight.arr ? "Vol " + Flight.title(editor.flight) : "Nouveau vol"
            status: "heures locales des aéroports"
        }

        Column {
            anchors.top: header.bottom
            anchors.topMargin: Math.round(8 * editor.s)
            x: editor.pad
            width: parent.width - 2 * editor.pad

            FieldRow {
                objectName: "rowDep"
                caption: "Départ"
                value: editor.airportLabel(editor.depAirport)
                onTapped: editor.editing = "dep"
            }
            FieldRow {
                objectName: "rowArr"
                caption: "Arrivée"
                value: editor.airportLabel(editor.arrAirport)
                onTapped: editor.editing = "arr"
            }
            Repeater {
                model: (editor.flight.via || []).length

                FieldRow {
                    required property int index
                    caption: "Point de passage " + (index + 1) + " (pour suivre la route réelle)"
                    value: editor.airportLabel(World.airport(editor.flight.via[index]))
                    onTapped: editor.editing = "via" + index
                }
            }
            FieldRow {
                objectName: "rowAddVia"
                visible: (editor.flight.via || []).length < 3
                caption: "Point de passage (optionnel) : la route suit l'orthodromie sinon"
                value: "Ajouter un point de passage"
                onTapped: editor.editing = "via" + (editor.flight.via || []).length
            }
            FieldRow {
                objectName: "rowDate"
                caption: "Date de départ (Jour − / Jour + à droite ; toucher : aujourd'hui)"
                value: {
                    var p = Flight.parseDate(editor.flight.date);
                    return Geo.dayLabel(Date.UTC(p.y, p.m - 1, p.d)) + " " + p.y;
                }
                onTapped: editor.apply(f => f.date = editor.todayAtDeparture())
            }
            FieldRow {
                objectName: "rowTime"
                caption: "Heure de départ (bloc), heure de " + editor.cityOf(editor.depAirport)
                value: Flight.timeLabel(editor.flight.time)
                onTapped: editor.editing = "time"
            }
            FieldRow {
                objectName: "rowMode"
                caption: "Je connais (toucher pour changer)"
                value: editor.flight.mode === "arrival" ? "l'heure d'arrivée" : "la durée du vol (bloc)"
                onTapped: editor.apply(f => f.mode = f.mode === "arrival" ? "block" : "arrival")
            }
            FieldRow {
                objectName: "rowValue"
                caption: editor.flight.mode === "arrival" ? "Heure d'arrivée (bloc), heure de " + editor.cityOf(editor.arrAirport) : "Durée bloc (porte à porte)"
                value: editor.flight.mode === "arrival" ? Flight.timeLabel(editor.flight.arrTime) : (editor.flight.block > 0 ? Geo.duration(editor.flight.block) : "-- h --")
                onTapped: editor.editing = "value"
            }
            FieldRow {
                objectName: "rowNum"
                caption: "Numéro de vol (optionnel)"
                value: editor.flight.num || "—"
                onTapped: editor.editing = "num"
            }

            Item { width: 1; height: Math.round(16 * editor.s) }

            Text {
                objectName: "editorSummary"
                width: parent.width
                wrapMode: Text.WordWrap
                text: editor.resolved ? Flight.summary(editor.flight) + "\n" + Geo.km(editor.resolved.route.length) + " · croisière ≈ " + Geo.grouped(Math.round(editor.resolved.profile.speed * 6) * 10) + " km/h" + editor.speedWarning(editor.resolved) : "Vol incomplet : départ, arrivée, heure et durée (20 h au plus)."
                font.family: "Noto Sans"
                font.pixelSize: Math.round(28 * editor.s)
            }
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: editor.s

        RailButton {
            objectName: "dayMinus"
            s: editor.s
            text: "Jour −"
            onClicked: editor.apply(f => f.date = Flight.addDays(f.date, -1))
        }
        RailButton {
            objectName: "dayPlus"
            s: editor.s
            text: "Jour +"
            onClicked: editor.apply(f => f.date = Flight.addDays(f.date, 1))
        }
        RailButton {
            objectName: "editorSave"
            s: editor.s
            text: "Enregistrer"
            selected: true
            enabled: editor.resolved !== null
            onClicked: editor.saved(editor.flight)
        }
        RailButton {
            objectName: "editorCancel"
            s: editor.s
            text: "Annuler"
            onClicked: editor.cancelled()
        }
    }

    onEditingChanged: {
        keyboard.draft = editing === "num" ? flight.num : "";
        keypad.draft = "";
    }

    Keyboard {
        id: keyboard
        objectName: "editorKeyboard"
        anchors.fill: parent
        s: editor.s
        visible: ["dep", "arr", "via0", "via1", "via2", "num"].indexOf(editor.editing) >= 0
        mode: editor.editing === "num" ? "text" : "airport"
        canRemove: editor.editing.indexOf("via") === 0 && parseInt(editor.editing.slice(3)) < (editor.flight.via || []).length
        title: editor.editing === "dep" ? "Aéroport de départ" : editor.editing === "arr" ? "Aéroport d'arrivée" : editor.editing === "num" ? "Numéro de vol" : "Point de passage (aéroport ou ville proche de la route)"
        onPicked: icao => {
            var field = editor.editing;
            var fresh = editor.guided;
            editor.apply(f => {
                if (field === "dep") {
                    f.dep = icao;
                    // A new flight leaves today at its airport, not on the
                    // tablet's date (Tokyo is already tomorrow at 20:00 in Paris).
                    const a = World.airport(icao);
                    if (fresh && a && a.tz >= 0)
                        f.date = Flight.localDate(World.rule(a.tz), editor.now);
                }
                else if (field === "arr")
                    f.arr = icao;
                else {
                    let i = parseInt(field.slice(3));
                    f.via = (f.via || []).slice();
                    f.via[i] = icao;
                }
            });
            editor.advance(field);
        }
        onAccepted: text => {
            editor.apply(f => f.num = text.toUpperCase());
            editor.advance("num");
        }
        onRemoved: {
            var i = parseInt(editor.editing.slice(3));
            editor.apply(f => {
                f.via = (f.via || []).slice();
                f.via.splice(i, 1);
            });
            editor.editing = "";
        }
        onCancelled: {
            editor.guided = false;
            editor.editing = "";
        }
    }

    Keypad {
        id: keypad
        objectName: "editorKeypad"
        anchors.fill: parent
        s: editor.s
        visible: editor.editing === "time" || editor.editing === "value"
        autoAccept: editor.guided
        isDuration: editor.editing === "value" && editor.flight.mode !== "arrival"
        title: editor.editing === "time" ? "Heure de départ (bloc), heure locale de " + editor.cityOf(editor.depAirport) : editor.flight.mode === "arrival" ? "Heure d'arrivée (bloc), heure locale de " + editor.cityOf(editor.arrAirport) : "Durée bloc, porte à porte (heures, minutes)"
        hint: draft => editor.hintFor(editor.editing, draft)
        onAccepted: digits => {
            var field = editor.editing;
            editor.apply(f => {
                if (field === "time")
                    f.time = digits;
                else if (f.mode === "arrival")
                    f.arrTime = digits;
                else
                    f.block = parseInt(digits.slice(0, 2), 10) * 60 + parseInt(digits.slice(2), 10);
            });
            editor.advance(field);
        }
        onCancelled: {
            editor.guided = false;
            editor.editing = "";
        }
    }
}
