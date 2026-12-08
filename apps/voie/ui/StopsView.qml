pragma ComponentBehavior: Bound
import QtQuick 2.15
import "Info.js" as Info

// "Arrêts": the train's stops as a line diagram, with scheduled and
// expected times and where the train is. Stops outside the passenger's
// segment fold into one row at each end. Tapping a stop twice says "the
// train is arriving here now".
Item {
    id: page

    property real s: 1
    property var info: null
    property var jn: null
    property var rec: null
    property bool showAll: false
    property int page_: 0
    property int armed: -1

    readonly property real pad: Math.round(32 * s)
    readonly property real rowHeight: Math.round(78 * s)
    readonly property int rowsPerPage: Math.max(1, Math.floor((height - list.y - Math.round(20 * s)) / rowHeight))
    readonly property var rows: buildRows()
    readonly property int pages: Math.max(1, Math.ceil(rows.length / rowsPerPage))

    signal arrivedHere(int pos)

    onPagesChanged: page_ = Math.min(page_, pages - 1)

    function buildRows() {
        if (!jn || !rec || !info)
            return [];
        var out = [], st = info.st, stops = jn.stops;
        var first = showAll ? 0 : rec.fromPos, last = showAll ? stops.length - 1 : rec.toPos;
        if (first > 0)
            out.push({ kind: "fold", text: first + " arrêt" + (first > 1 ? "s" : "") + " depuis " + stops[0].name + " (toucher pour voir)" });
        for (var i = first; i <= last; i++) {
            out.push({ kind: "stop", pos: i });
            if (st.moving && st.prev === i && i < last)
                out.push({ kind: "train" });
        }
        if (last < stops.length - 1) {
            var n = stops.length - 1 - last;
            out.push({ kind: "fold", text: n + " arrêt" + (n > 1 ? "s" : "") + " jusqu'à " + stops[stops.length - 1].name + " (toucher pour voir)" });
        }
        return out;
    }

    // Opens on the page holding the train.
    function showCurrent() {
        armed = -1;
        for (var i = 0; i < rows.length; i++) {
            var r = rows[i];
            if (r.kind === "train" || (r.kind === "stop" && info && info.st.atStop === r.pos)) {
                page_ = Math.floor(Math.max(0, i - 1) / rowsPerPage);
                return;
            }
        }
        page_ = 0;
    }
    function nextPage() {
        if (page_ < pages - 1)
            page_++;
        armed = -1;
    }
    function previousPage() {
        if (page_ > 0)
            page_--;
        armed = -1;
    }

    Header {
        id: header
        width: parent.width
        s: page.s
        title: page.jn ? "Arrêts du " + page.jn.type + " " + page.jn.num : "Arrêts"
        status: page.info ? page.info.status : ""
    }

    Text {
        id: legend
        anchors.top: header.bottom
        anchors.topMargin: Math.round(10 * page.s)
        x: page.pad
        width: parent.width - 2 * page.pad
        text: "page " + (page.page_ + 1) + " / " + page.pages + " · trait épais : votre trajet · toucher deux fois un arrêt : « le train y arrive maintenant »"
        wrapMode: Text.WordWrap
        font.family: "Noto Sans"
        font.pixelSize: Math.round(22 * page.s)
    }

    Column {
        id: list
        anchors.top: legend.bottom
        anchors.topMargin: Math.round(10 * page.s)
        x: page.pad
        width: parent.width - 2 * page.pad

        Repeater {
            model: Math.max(0, Math.min(page.rowsPerPage, page.rows.length - page.page_ * page.rowsPerPage))

            Item {
                id: row
                required property int index
                readonly property int at: page.page_ * page.rowsPerPage + index
                readonly property var r: page.rows[at] || { kind: "" }
                readonly property var stop: r.kind === "stop" ? page.jn.stops[r.pos] : null
                readonly property bool mine: r.kind === "stop" && r.pos >= page.rec.fromPos && r.pos <= page.rec.toPos
                readonly property bool edge: r.kind === "stop" && (r.pos === page.rec.fromPos || r.pos === page.rec.toPos)
                readonly property bool here: r.kind === "stop" && page.info.st.atStop === r.pos
                readonly property bool isArmed: r.kind === "stop" && page.armed === r.pos
                objectName: r.kind === "stop" ? "stop-" + r.pos : "row-" + at
                width: list.width
                height: page.rowHeight

                Rectangle {
                    anchors.fill: parent
                    color: row.isArmed ? "black" : "white"
                }

                // The line of the diagram.
                Rectangle {
                    x: Math.round(48 * page.s) - width / 2
                    width: row.mine ? Math.round(10 * page.s) : Math.round(3 * page.s)
                    height: parent.height
                    color: row.isArmed ? "white" : "black"
                    visible: row.r.kind !== "fold"
                }
                // The stop: filled where passengers may get on or off, hollow
                // for a technical stop; larger for boarding and alighting.
                Rectangle {
                    visible: row.r.kind === "stop"
                    width: Math.round((row.edge ? 40 : 28) * page.s)
                    height: width
                    radius: width / 2
                    x: Math.round(48 * page.s) - width / 2
                    anchors.verticalCenter: parent.verticalCenter
                    color: row.stop && row.stop.flag === 3 ? "white" : (row.here ? "white" : "black")
                    border.width: Math.max(2, Math.round(4 * page.s))
                    border.color: "black"
                }
                Text {
                    visible: row.r.kind === "train"
                    x: Math.round(80 * page.s)
                    anchors.verticalCenter: parent.verticalCenter
                    text: "← le train est ici · " + (page.info ? page.info.speed : "")
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round(30 * page.s)
                }
                Text {
                    visible: row.r.kind === "fold"
                    x: Math.round(16 * page.s)
                    anchors.verticalCenter: parent.verticalCenter
                    text: row.r.text || ""
                    font.family: "Noto Sans"
                    font.italic: true
                    font.pixelSize: Math.round(26 * page.s)
                }
                Column {
                    visible: row.r.kind === "stop"
                    x: Math.round(96 * page.s)
                    width: parent.width * 0.27
                    anchors.verticalCenter: parent.verticalCenter
                    Text {
                        text: row.stop ? Info.hm(row.stop.arr === row.stop.dep || row.r.pos === 0 ? row.stop.dep : row.stop.arr) + (row.stop.dep - row.stop.arr >= 60000 && row.r.pos > 0 ? " – " + Info.hm(row.stop.dep) : "") : ""
                        color: row.isArmed ? "white" : "black"
                        font.family: "Noto Sans"
                        font.bold: row.mine
                        font.pixelSize: Math.round(28 * page.s)
                    }
                    Text {
                        visible: text !== ""
                        text: {
                            if (!row.stop || !page.info)
                                return "";
                            var t = page.info.times[row.r.pos];
                            var ref = row.r.pos === 0 ? row.stop.dep : row.stop.arr, exp = row.r.pos === 0 ? t.dep : t.arr;
                            return exp !== ref ? "≈ " + Info.hm(exp) : "";
                        }
                        color: row.isArmed ? "white" : "black"
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(24 * page.s)
                    }
                }
                Text {
                    visible: row.r.kind === "stop"
                    x: Math.round(96 * page.s) + parent.width * 0.27
                    width: parent.width - x - Math.round(12 * page.s)
                    anchors.verticalCenter: parent.verticalCenter
                    text: row.isArmed ? "Toucher encore : le train arrive ici maintenant"
                        : row.stop ? row.stop.name + (row.r.pos === page.rec.fromPos ? " · montée" : row.r.pos === page.rec.toPos ? " · descente" : "")
                            + (row.edge ? "" : row.stop.flag === 3 ? " (sans arrêt voyageurs)" : row.stop.flag === 1 ? " (descente seulement)" : row.stop.flag === 2 ? " (montée seulement)" : "") : ""
                    color: row.isArmed ? "white" : "black"
                    elide: Text.ElideRight
                    textFormat: Text.PlainText
                    font.family: "Noto Sans"
                    font.bold: row.mine
                    font.underline: row.edge
                    font.pixelSize: Math.round(row.mine ? 32 : 26) * page.s
                }

                TapArea {
                    anchors.fill: parent
                    slop: Math.round(40 * page.s)
                    onTapped: {
                        if (row.r.kind === "fold") {
                            page.showAll = !page.showAll;
                            page.showCurrent();
                        } else if (row.r.kind === "stop") {
                            if (page.armed === row.r.pos) {
                                page.armed = -1;
                                page.arrivedHere(row.r.pos);
                            } else {
                                page.armed = row.r.pos;
                            }
                        }
                    }
                }
            }
        }
    }
}
