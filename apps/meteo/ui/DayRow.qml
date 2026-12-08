pragma ComponentBehavior: Bound
import QtQuick 2.15
import "meteo.js" as M

// One day of the forecast on one row: name, pictogram, temperature range
// against the whole period (lo to hi), rain, wind, UV and daylight.
Item {
    id: row

    property real s: 1
    property var day: null
    property int offset: 0
    property int nowUnix: 0
    property real lo: 0
    property real hi: 1
    property bool compact: false

    signal tapped

    height: Math.round((compact ? 112 : 142) * s)

    component Cell: Column {
        id: cell
        property alias upper: a.text
        property alias under: b.text
        property bool strong: true
        anchors.verticalCenter: parent ? parent.verticalCenter : undefined
        Text {
            id: a
            width: parent.width
            elide: Text.ElideRight
            font.family: "Noto Sans"
            font.bold: cell.strong
            font.pixelSize: Math.round(28 * row.s)
        }
        Text {
            id: b
            width: parent.width
            elide: Text.ElideRight
            font.family: "Noto Sans"
            font.pixelSize: Math.round(21 * row.s)
        }
    }

    Rectangle {
        anchors.bottom: parent.bottom
        width: parent.width
        height: Math.max(1, Math.round(2 * row.s))
        color: "#808080"
    }

    Row {
        anchors.fill: parent
        spacing: Math.round(12 * row.s)
        visible: row.day !== null

        Cell {
            width: Math.round(190 * row.s)
            upper: row.day ? M.dayTitle(row.day.t, row.offset, row.nowUnix) : ""
            under: row.day ? M.shortDay(row.day.t, row.offset) : ""
        }
        Picto {
            anchors.verticalCenter: parent.verticalCenter
            width: Math.round((row.compact ? 84 : 100) * row.s)
            height: width
            kind: row.day ? M.codeKind(row.day.code) : "clear"
        }
        Column {
            anchors.verticalCenter: parent.verticalCenter
            width: Math.round(330 * row.s)
            spacing: Math.round(4 * row.s)
            Item {
                width: parent.width
                height: Math.round(36 * row.s)
                Text {
                    id: minText
                    width: Math.round(64 * row.s)
                    anchors.verticalCenter: parent.verticalCenter
                    horizontalAlignment: Text.AlignRight
                    text: row.day ? M.temp(row.day.min) : ""
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(26 * row.s)
                }
                Rectangle {
                    id: track
                    x: minText.width + Math.round(10 * row.s)
                    width: parent.width - 2 * x
                    height: Math.round(12 * row.s)
                    anchors.verticalCenter: parent.verticalCenter
                    radius: height / 2
                    color: "#d8d8d8"
                    Rectangle {
                        readonly property real span: Math.max(1, row.hi - row.lo)
                        x: row.day ? (row.day.min - row.lo) / span * track.width : 0
                        width: row.day ? Math.max(track.height, (row.day.max - row.day.min) / span * track.width) : 0
                        height: parent.height
                        radius: height / 2
                        color: "black"
                    }
                }
                Text {
                    anchors.right: parent.right
                    width: Math.round(64 * row.s)
                    anchors.verticalCenter: parent.verticalCenter
                    text: row.day ? M.temp(row.day.max) : ""
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round(26 * row.s)
                }
            }
            Text {
                width: parent.width
                horizontalAlignment: Text.AlignHCenter
                text: row.day ? M.codeText(row.day.code) : ""
                elide: Text.ElideRight
                font.family: "Noto Sans"
                font.pixelSize: Math.round(21 * row.s)
            }
        }
        Cell {
            width: Math.round(150 * row.s)
            upper: row.day ? M.pct(row.day.prob) : ""
            under: row.day ? M.mm(row.day.rain) : ""
        }
        Cell {
            width: Math.round(180 * row.s)
            strong: false
            upper: row.day ? M.num(Math.round(row.day.wind)) + " " + M.cardinal(row.day.dir) : ""
            under: row.day ? "rafales " + M.num(Math.round(row.day.gust)) : ""
        }
        Cell {
            width: Math.max(0, row.width - x)
            strong: false
            upper: row.day ? "UV " + M.num(Math.round(row.day.uv || 0)) : ""
            under: row.day ? M.hhmm(row.day.sunrise, row.offset) + "-" + M.hhmm(row.day.sunset, row.offset) : ""
        }
    }

    TapArea {
        anchors.fill: parent
        slop: Math.round(40 * row.s)
        onTapped: row.tapped()
    }
}
