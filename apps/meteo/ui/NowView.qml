pragma ComponentBehavior: Bound
import QtQuick 2.15
import "meteo.js" as M

// Current conditions, the next twelve hours and the next days on one page.
Item {
    id: view

    property real s: 1
    property var forecast: null
    property real nowMs: 0

    signal dayChosen(int index)

    readonly property var cur: forecast ? forecast.current : null
    readonly property int off: forecast ? forecast.offset : 0
    readonly property int nowUnix: Math.floor(nowMs / 1000)
    readonly property int hourAt: forecast ? M.hourIndex(forecast.hours, nowUnix) : 0
    readonly property int dayAt: forecast ? M.dayIndex(forecast.days, nowUnix) : 0
    readonly property var today: forecast ? forecast.days[dayAt] : null

    component Tile: Item {
        id: tile
        property string title: ""
        property string value: ""
        property string note: ""
        width: (grid.width - 2 * grid.spacing) / 3
        height: Math.round(132 * view.s)

        Rectangle {
            anchors.fill: parent
            color: "white"
            border.color: "black"
            border.width: Math.max(1, Math.round(2 * view.s))
            radius: Math.round(14 * view.s)
        }
        Column {
            x: Math.round(18 * view.s)
            y: Math.round(12 * view.s)
            width: parent.width - 2 * x
            Text {
                text: tile.title
                font.family: "Noto Sans"
                font.pixelSize: Math.round(20 * view.s)
                color: "#404040"
            }
            Text {
                width: parent.width
                text: tile.value
                elide: Text.ElideRight
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(34 * view.s)
            }
            Text {
                width: parent.width
                text: tile.note
                elide: Text.ElideRight
                font.family: "Noto Sans"
                font.pixelSize: Math.round(20 * view.s)
            }
        }
    }

    Column {
        anchors.fill: parent
        spacing: Math.round(22 * view.s)
        visible: view.cur !== null

        // Pictogram, temperature and summary.
        Row {
            spacing: Math.round(28 * view.s)
            height: Math.round(250 * view.s)

            Picto {
                width: Math.round(240 * view.s)
                height: width
                kind: view.cur ? M.codeKind(view.cur.code) : "clear"
                night: view.cur ? !view.cur.day : false
            }
            Text {
                anchors.verticalCenter: parent.verticalCenter
                text: view.cur ? M.temp(view.cur.temp) : ""
                font.family: "Noto Sans"
                font.pixelSize: Math.round(150 * view.s)
            }
            Column {
                anchors.verticalCenter: parent.verticalCenter
                spacing: Math.round(6 * view.s)
                Text {
                    text: view.cur ? M.codeText(view.cur.code) : ""
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round(38 * view.s)
                }
                Text {
                    text: view.cur ? "Ressenti " + M.temp(view.cur.feels) : ""
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(30 * view.s)
                }
                Text {
                    text: view.today ? "Min " + M.temp(view.today.min) + "   Max " + M.temp(view.today.max) : ""
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(30 * view.s)
                }
                Text {
                    text: view.cur ? "Relevé à " + M.hhmm(view.cur.t, view.off) : ""
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(22 * view.s)
                    color: "#404040"
                }
            }
        }

        Grid {
            id: grid
            width: parent.width
            columns: 3
            spacing: Math.round(14 * view.s)

            Tile {
                title: "Vent"
                value: view.cur ? M.kmh(view.cur.wind) + " " + M.cardinal(view.cur.dir) : ""
                note: view.cur ? "rafales " + M.kmh(view.cur.gust) : ""
            }
            Tile {
                title: "Pluie aujourd'hui"
                value: view.today ? M.mm(view.today.rain) : ""
                note: view.today ? "risque " + M.pct(view.today.prob) + ", " + M.num(view.today.rainHours) + " h" : ""
            }
            Tile {
                title: "Deux prochaines heures"
                value: view.forecast ? M.soonText(view.forecast.soon) : ""
                note: view.cur ? "cette heure " + M.mm(view.forecast.hours[view.hourAt].rain) : ""
            }
            Tile {
                title: "Indice UV"
                value: view.forecast ? M.uvText(view.forecast.hours[view.hourAt].uv) : ""
                note: view.today ? "max du jour " + M.uvText(view.today.uv) : ""
            }
            Tile {
                title: "Soleil"
                value: view.today ? M.hhmm(view.today.sunrise, view.off) + " - " + M.hhmm(view.today.sunset, view.off) : ""
                note: view.today ? "jour " + M.duration(view.today.daylight) : ""
            }
            Tile {
                title: "Humidité, pression"
                value: view.cur ? M.pct(view.cur.humidity) : ""
                note: view.cur ? M.num(view.cur.pressure) + " hPa, nuages " + M.pct(view.cur.cloud) : ""
            }
        }

        Text {
            text: "Prochaines heures"
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(28 * view.s)
        }

        // Twelve one-hour columns.
        Row {
            id: strip
            width: parent.width
            Repeater {
                model: view.forecast ? Math.min(12, view.forecast.hours.length - view.hourAt) : 0
                Column {
                    id: hourCol
                    required property int index
                    readonly property var h: view.forecast ? view.forecast.hours[view.hourAt + index] : ({})
                    width: strip.width / 12
                    spacing: Math.round(2 * view.s)
                    Text {
                        width: parent.width
                        horizontalAlignment: Text.AlignHCenter
                        text: M.hourLabel(hourCol.h.t, view.off)
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(20 * view.s)
                    }
                    Picto {
                        anchors.horizontalCenter: parent.horizontalCenter
                        width: Math.round(64 * view.s)
                        height: width
                        kind: M.codeKind(hourCol.h.code)
                        night: !hourCol.h.day
                    }
                    Text {
                        width: parent.width
                        horizontalAlignment: Text.AlignHCenter
                        text: M.temp(hourCol.h.temp)
                        font.family: "Noto Sans"
                        font.bold: true
                        font.pixelSize: Math.round(28 * view.s)
                    }
                    Text {
                        width: parent.width
                        horizontalAlignment: Text.AlignHCenter
                        text: M.pct(hourCol.h.prob)
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(20 * view.s)
                    }
                    Text {
                        width: parent.width
                        horizontalAlignment: Text.AlignHCenter
                        text: hourCol.h.rain > 0 ? M.num(hourCol.h.rain, 1) : ""
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(20 * view.s)
                    }
                    Text {
                        width: parent.width
                        horizontalAlignment: Text.AlignHCenter
                        text: M.num(Math.round(hourCol.h.wind || 0)) + " " + M.cardinal(hourCol.h.dir)
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(18 * view.s)
                    }
                }
            }
        }

        Text {
            text: "Prochains jours"
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(28 * view.s)
        }

        Column {
            width: parent.width
            Repeater {
                model: view.forecast ? Math.min(6, view.forecast.days.length - view.dayAt - 1) : 0
                DayRow {
                    required property int index
                    width: parent.width
                    s: view.s
                    compact: true
                    day: view.forecast ? view.forecast.days[view.dayAt + 1 + index] : null
                    offset: view.off
                    nowUnix: view.nowUnix
                    lo: view.forecast ? Math.min.apply(null, view.forecast.days.map(d => d.min)) : 0
                    hi: view.forecast ? Math.max.apply(null, view.forecast.days.map(d => d.max)) : 1
                    onTapped: view.dayChosen(view.dayAt + 1 + index)
                }
            }
        }
    }
}
