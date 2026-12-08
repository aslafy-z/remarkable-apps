pragma ComponentBehavior: Bound
import QtQuick 2.15
import "Dates.js" as D

// Six weeks from the Monday on or before the 1st. Each cell lists as many
// events as fit, all-day ones as black bars; a tap opens the day.
Item {
    id: month

    property real s: 1
    // 42 days from the backend, possibly fewer while loading.
    property var days: []
    // Any day of the month shown.
    property date cursor: new Date()
    property string today: ""

    signal dayTapped(string date)

    readonly property int headH: Math.round(44 * s)
    readonly property real cellW: width / 7
    readonly property real cellH: (height - headH) / 6
    readonly property int lineH: Math.round(28 * s)
    readonly property int numberH: Math.round(38 * s)
    readonly property int fit: Math.max(1, Math.floor((cellH - numberH - Math.round(4 * s)) / lineH))
    readonly property var gridStart: D.monthGridStart(cursor)

    Row {
        Repeater {
            model: ["lun.", "mar.", "mer.", "jeu.", "ven.", "sam.", "dim."]

            Text {
                required property string modelData
                width: month.cellW
                height: month.headH
                horizontalAlignment: Text.AlignHCenter
                verticalAlignment: Text.AlignVCenter
                text: modelData
                font.family: "Noto Sans"
                font.pixelSize: Math.round(22 * month.s)
                font.bold: true
            }
        }
    }

    Repeater {
        model: 42

        Item {
            id: cell

            required property int index
            readonly property var date: D.addDays(month.gridStart, index)
            readonly property string iso: D.iso(date)
            readonly property var info: month.days.length === 42 && month.days[index] && month.days[index].d === iso ? month.days[index] : null
            readonly property var items: info ? info.i : []
            readonly property int extra: info && info.more ? info.more : 0
            readonly property int total: items.length + extra
            readonly property int showN: total > month.fit ? month.fit - 1 : items.length
            readonly property bool inMonth: date.getMonth() === month.cursor.getMonth()
            readonly property bool isToday: iso === month.today

            objectName: "cell-" + iso
            x: (index % 7) * month.cellW
            y: month.headH + Math.floor(index / 7) * month.cellH
            width: month.cellW
            height: month.cellH

            Rectangle {
                width: parent.width
                height: Math.max(1, Math.round(2 * month.s))
                color: "black"
            }
            Rectangle {
                visible: cell.index % 7 !== 0
                width: Math.max(1, Math.round(1 * month.s))
                height: parent.height
                color: "black"
            }

            Rectangle {
                x: Math.round(6 * month.s)
                y: Math.round(6 * month.s)
                width: Math.max(dayNumber.implicitWidth + Math.round(14 * month.s), Math.round(36 * month.s))
                height: Math.round(32 * month.s)
                radius: Math.round(6 * month.s)
                color: cell.isToday ? "black" : "transparent"

                Text {
                    id: dayNumber
                    anchors.centerIn: parent
                    text: cell.date.getDate() === 1 ? "1 " + D.monthShort[cell.date.getMonth()] : String(cell.date.getDate())
                    color: cell.isToday ? "white" : (cell.inMonth ? "black" : "#8c8c8c")
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round(23 * month.s)
                }
            }

            Column {
                x: Math.round(4 * month.s)
                y: month.numberH + Math.round(2 * month.s)
                width: parent.width - Math.round(8 * month.s)

                Repeater {
                    model: cell.items.slice(0, cell.showN)

                    Item {
                        id: line

                        required property var modelData
                        width: parent.width
                        height: month.lineH

                        Rectangle {
                            anchors.fill: parent
                            anchors.bottomMargin: Math.round(3 * month.s)
                            visible: line.modelData.ad === true
                            color: "black"
                            radius: Math.round(4 * month.s)
                        }

                        Text {
                            x: Math.round(4 * month.s)
                            width: parent.width - x
                            height: parent.height - Math.round(3 * month.s)
                            verticalAlignment: Text.AlignVCenter
                            elide: Text.ElideRight
                            textFormat: Text.PlainText
                            color: line.modelData.ad ? "white" : (cell.inMonth ? "black" : "#6c6c6c")
                            text: (line.modelData.ad ? "" : D.startLabel(line.modelData) + " ") + line.modelData.t
                            font.family: "Noto Sans"
                            font.pixelSize: Math.round(19 * month.s)
                        }
                    }
                }

                Text {
                    visible: cell.total > cell.showN
                    x: Math.round(4 * month.s)
                    height: month.lineH
                    verticalAlignment: Text.AlignVCenter
                    text: "+ " + (cell.total - cell.showN) + " autre" + (cell.total - cell.showN > 1 ? "s" : "")
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round(19 * month.s)
                }
            }

            TapArea {
                anchors.fill: parent
                slop: Math.round(40 * month.s)
                onTapped: month.dayTapped(cell.iso)
            }
        }
    }
}
