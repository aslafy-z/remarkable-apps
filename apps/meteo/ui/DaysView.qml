pragma ComponentBehavior: Bound
import QtQuick 2.15

// Ten days, one row each; a tap opens the hours of that day.
Item {
    id: view

    property real s: 1
    property var forecast: null
    property real nowMs: 0

    signal dayChosen(int index)

    readonly property var days: forecast ? forecast.days : []

    Row {
        id: legend
        width: parent.width
        height: Math.round(40 * view.s)
        spacing: Math.round(12 * view.s)
        Repeater {
            model: [["Jour", 302], ["Min et max sur 10 jours", 330], ["Pluie", 150], ["Vent km/h", 180], ["UV, soleil", 160]]
            Text {
                required property var modelData
                width: Math.round(modelData[1] * view.s)
                text: modelData[0]
                color: "#404040"
                font.family: "Noto Sans"
                font.pixelSize: Math.round(20 * view.s)
            }
        }
    }

    Column {
        anchors.top: legend.bottom
        width: parent.width
        Repeater {
            model: view.days.length
            DayRow {
                required property int index
                width: parent.width
                s: view.s
                day: view.days[index]
                offset: view.forecast ? view.forecast.offset : 0
                nowUnix: Math.floor(view.nowMs / 1000)
                lo: Math.min.apply(null, view.days.map(d => d.min))
                hi: Math.max.apply(null, view.days.map(d => d.max))
                onTapped: view.dayChosen(index)
            }
        }
    }
}
