import QtQuick 2.15
import "meteo.js" as M

// One day in detail: its summary, then its 24 hours on the chart.
Item {
    id: view

    property real s: 1
    property var forecast: null
    property int index: 0
    property real nowMs: 0

    readonly property var day: forecast && index < forecast.days.length ? forecast.days[index] : null
    readonly property int off: forecast ? forecast.offset : 0

    Column {
        id: head
        width: parent.width
        spacing: Math.round(8 * view.s)
        Text {
            text: view.day ? M.dayHeading(view.day.t, view.off, Math.floor(view.nowMs / 1000)) : ""
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(34 * view.s)
        }
        DayRow {
            width: parent.width
            s: view.s
            day: view.day
            offset: view.off
            nowUnix: Math.floor(view.nowMs / 1000)
            lo: view.day ? view.day.min : 0
            hi: view.day ? view.day.max : 1
        }
        Text {
            text: view.day ? "Pluie pendant " + M.num(view.day.rainHours) + " h, rafales jusqu'à " + M.kmh(view.day.gust)
                + ", jour de " + M.duration(view.day.daylight) : ""
            font.family: "Noto Sans"
            font.pixelSize: Math.round(24 * view.s)
        }
    }

    HoursChart {
        anchors.top: head.bottom
        anchors.topMargin: Math.round(24 * view.s)
        anchors.bottom: parent.bottom
        width: parent.width
        s: view.s
        step: 2
        offset: view.off
        hours: view.forecast && view.day ? M.hoursOfDay(view.forecast.hours, view.day) : []
    }
}
