pragma ComponentBehavior: Bound
import QtQuick 2.15
import "Dates.js" as D

// One day: all-day events in a band at the top, then an hour grid where
// overlapping events sit side by side. A tap on an event opens it.
Item {
    id: dayView

    property real s: 1
    // The backend's day ({d, i, more}) or null while loading.
    property var day: null
    property bool markers: false

    signal eventTapped(string key)

    readonly property var items: day ? day.i : []
    readonly property var allDay: items.filter(it => it.ad)
    readonly property var range: D.hourRange(items)
    readonly property int bandRowH: Math.round(52 * s)
    readonly property int bandH: allDay.length > 0 ? Math.min(allDay.length, 4) * bandRowH + Math.round(16 * s) : 0
    readonly property int gutter: Math.round(84 * s)
    readonly property real gridTop: bandH + Math.round(14 * s)
    readonly property real hourH: (height - gridTop - Math.round(10 * s)) / (range.last - range.first)
    readonly property var placed: D.layoutDay(items, Math.max(15, Math.ceil(44 * s / Math.max(1, hourH) * 60)))

    function yOf(minutes) {
        return gridTop + (minutes / 60 - range.first) * hourH;
    }

    Column {
        x: Math.round(12 * dayView.s)
        y: Math.round(8 * dayView.s)
        width: parent.width - 2 * x

        Repeater {
            model: dayView.allDay.slice(0, dayView.allDay.length > 4 ? 3 : 4)

            Item {
                id: band

                required property var modelData
                width: parent.width
                height: dayView.bandRowH

                Rectangle {
                    anchors.fill: parent
                    anchors.bottomMargin: Math.round(6 * dayView.s)
                    radius: Math.round(6 * dayView.s)
                    color: "black"

                    Text {
                        x: Math.round(14 * dayView.s)
                        width: parent.width - 2 * x
                        anchors.verticalCenter: parent.verticalCenter
                        elide: Text.ElideRight
                        textFormat: Text.PlainText
                        color: "white"
                        text: (band.modelData.b ? "… " : "") + band.modelData.t + (band.modelData.a ? " …" : "") + (band.modelData.l ? "  ·  " + band.modelData.l : "")
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(25 * dayView.s)
                    }
                }

                TapArea {
                    anchors.fill: parent
                    onTapped: dayView.eventTapped(band.modelData.k)
                }
            }
        }

        Text {
            visible: dayView.allDay.length > 4
            height: dayView.bandRowH
            verticalAlignment: Text.AlignVCenter
            text: "+ " + (dayView.allDay.length - 3) + " autres événements sur la journée (liste)"
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(22 * dayView.s)
        }
    }

    Repeater {
        model: dayView.range.last - dayView.range.first + 1

        Item {
            id: hour

            required property int index
            y: dayView.gridTop + index * dayView.hourH
            width: dayView.width

            Rectangle {
                x: dayView.gutter
                width: parent.width - x
                height: 1
                color: "#a0a0a0"
            }

            Text {
                x: Math.round(10 * dayView.s)
                y: -Math.round(14 * dayView.s)
                visible: hour.index < dayView.range.last - dayView.range.first || dayView.range.last < 24
                text: D.pad((dayView.range.first + hour.index) % 24) + ":00"
                font.family: "Noto Sans"
                font.pixelSize: Math.round(21 * dayView.s)
            }
        }
    }

    Repeater {
        model: dayView.placed

        Item {
            id: box

            required property var modelData
            readonly property var it: modelData.it
            readonly property real colW: (dayView.width - dayView.gutter - Math.round(12 * dayView.s)) / modelData.cols
            // Whole lines only: time, as many title lines as fit, then
            // the place if a line is left.
            readonly property int timeH: Math.round(28 * dayView.s)
            readonly property int titleH: Math.round(31 * dayView.s)
            readonly property real room: height - Math.round(12 * dayView.s) - timeH
            readonly property bool compact: room < titleH
            readonly property int linesFit: Math.max(1, Math.floor(room / titleH))
            readonly property bool showLoc: !!it.l && linesFit >= 2
            readonly property int titleLines: showLoc ? linesFit - 1 : linesFit

            function esc(t) {
                return String(t).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
            }

            objectName: "event-" + it.k
            x: dayView.gutter + Math.round(6 * dayView.s) + modelData.col * colW
            y: dayView.yOf(modelData.top)
            width: colW - Math.round(6 * dayView.s)
            height: Math.max(Math.round(40 * dayView.s), dayView.yOf(modelData.bottom) - y - Math.round(4 * dayView.s))

            Rectangle {
                anchors.fill: parent
                color: "white"
                radius: Math.round(6 * dayView.s)
                border.color: "black"
                border.width: Math.max(2, Math.round(3 * dayView.s))
            }

            Rectangle {
                visible: dayView.markers
                width: Math.round(10 * dayView.s)
                height: parent.height
                radius: Math.round(4 * dayView.s)
                color: box.it.c % 4 === 1 ? "#808080" : "black"
            }

            // Too short for time and title on separate lines: one line.
            Text {
                visible: box.compact
                x: Math.round(18 * dayView.s)
                width: parent.width - x - Math.round(10 * dayView.s)
                height: parent.height
                verticalAlignment: Text.AlignVCenter
                elide: Text.ElideRight
                textFormat: Text.StyledText
                text: box.esc(box.it.s || "→") + "  <b>" + box.esc(box.it.t) + "</b>"
                font.family: "Noto Sans"
                font.pixelSize: Math.round(22 * dayView.s)
            }

            Column {
                visible: !box.compact
                x: Math.round(18 * dayView.s)
                y: Math.round(6 * dayView.s)
                width: parent.width - x - Math.round(10 * dayView.s)

                Text {
                    width: parent.width
                    height: box.timeH
                    elide: Text.ElideRight
                    textFormat: Text.PlainText
                    text: D.span(box.it)
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(20 * dayView.s)
                }
                Text {
                    width: parent.width
                    wrapMode: Text.Wrap
                    maximumLineCount: box.titleLines
                    elide: Text.ElideRight
                    textFormat: Text.PlainText
                    text: box.it.t
                    lineHeightMode: Text.FixedHeight
                    lineHeight: box.titleH
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round(24 * dayView.s)
                }
                Text {
                    width: parent.width
                    visible: box.showLoc
                    height: box.timeH
                    elide: Text.ElideRight
                    textFormat: Text.PlainText
                    text: box.it.l || ""
                    color: "#505050"
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(20 * dayView.s)
                }
            }

            TapArea {
                anchors.fill: parent
                onTapped: dayView.eventTapped(box.it.k)
            }
        }
    }

    Text {
        anchors.centerIn: parent
        visible: dayView.day !== null && dayView.items.length === 0
        text: "Rien de prévu"
        color: "#6c6c6c"
        font.family: "Noto Sans"
        font.pixelSize: Math.round(36 * dayView.s)
    }
}
