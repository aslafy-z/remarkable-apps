pragma ComponentBehavior: Bound
import QtQuick 2.15
import "Dates.js" as D

// A paper week planner: Monday to Thursday on the left, Friday to Sunday
// and the month on the right. One line per event; a tap on a line opens
// the event, a tap on a day's header opens the day.
Item {
    id: week

    property real s: 1
    property var days: []
    property date cursor: new Date()
    property string today: ""
    property bool markers: false

    signal dayTapped(string date)
    signal eventTapped(string key)

    readonly property real blockW: width / 2
    readonly property real blockH: height / 4
    readonly property int headH: Math.round(50 * s)
    readonly property int lineH: Math.round(44 * s)
    readonly property int fit: Math.max(1, Math.floor((blockH - headH - Math.round(8 * s)) / lineH))
    readonly property var start: D.weekStart(cursor)

    Rectangle {
        x: week.blockW
        width: Math.max(1, Math.round(2 * week.s))
        height: parent.height
        color: "black"
    }

    Repeater {
        model: 7

        Item {
            id: block

            required property int index
            readonly property var date: D.addDays(week.start, index)
            readonly property string iso: D.iso(date)
            readonly property var info: week.days.length === 7 && week.days[index] && week.days[index].d === iso ? week.days[index] : null
            // All-day events share one line, so a conference or a trip
            // does not push the day's meetings out of the block.
            readonly property var items: week.mergeAllDay(info ? info.i : [])
            readonly property int total: items.length + (info && info.more ? info.more : 0)
            readonly property int showN: total > week.fit ? week.fit - 1 : items.length
            readonly property bool isToday: iso === week.today

            objectName: "day-" + iso
            x: index < 4 ? 0 : week.blockW
            y: (index % 4) * week.blockH
            width: week.blockW
            height: week.blockH

            Rectangle {
                visible: block.index % 4 !== 0
                width: parent.width
                height: Math.max(1, Math.round(2 * week.s))
                color: "black"
            }

            Rectangle {
                id: head
                y: Math.round(6 * week.s)
                x: Math.round(10 * week.s)
                width: parent.width - 2 * x
                height: week.headH - Math.round(10 * week.s)
                radius: Math.round(6 * week.s)
                color: block.isToday ? "black" : "white"

                Text {
                    x: Math.round(10 * week.s)
                    anchors.verticalCenter: parent.verticalCenter
                    text: D.capital(D.dayLong[block.date.getDay()]) + " " + block.date.getDate() + " " + D.monthShort[block.date.getMonth()]
                    color: block.isToday ? "white" : "black"
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round(26 * week.s)
                }

                Text {
                    anchors.right: parent.right
                    anchors.rightMargin: Math.round(10 * week.s)
                    anchors.verticalCenter: parent.verticalCenter
                    visible: block.isToday || block.total === 0
                    text: block.isToday ? "aujourd'hui" : "libre"
                    color: block.isToday ? "white" : "#6c6c6c"
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(20 * week.s)
                }

                TapArea {
                    anchors.fill: parent
                    onTapped: week.dayTapped(block.iso)
                }
            }

            Column {
                y: week.headH
                x: Math.round(14 * week.s)
                width: parent.width - 2 * x

                Repeater {
                    model: block.items.slice(0, block.showN)

                    Item {
                        id: row

                        required property var modelData
                        objectName: "event-" + modelData.k
                        width: parent.width
                        height: week.lineH

                        Marker {
                            id: mark
                            visible: week.markers
                            anchors.verticalCenter: parent.verticalCenter
                            size: Math.round(14 * week.s)
                            index: row.modelData.c
                        }

                        Rectangle {
                            id: allDayBar
                            visible: row.modelData.ad === true
                            x: week.markers ? mark.width + Math.round(8 * week.s) : 0
                            anchors.verticalCenter: parent.verticalCenter
                            width: Math.round(150 * week.s)
                            height: week.lineH - Math.round(10 * week.s)
                            radius: Math.round(4 * week.s)
                            color: "black"

                            Text {
                                anchors.centerIn: parent
                                text: "journée"
                                color: "white"
                                font.family: "Noto Sans"
                                font.pixelSize: Math.round(18 * week.s)
                            }
                        }

                        Text {
                            id: when
                            visible: row.modelData.ad !== true
                            x: allDayBar.x
                            width: Math.round(150 * week.s)
                            anchors.verticalCenter: parent.verticalCenter
                            text: D.span(row.modelData)
                            elide: Text.ElideRight
                            font.family: "Noto Sans"
                            font.pixelSize: Math.round(22 * week.s)
                        }

                        Text {
                            x: allDayBar.x + allDayBar.width + Math.round(10 * week.s)
                            width: parent.width - x
                            anchors.verticalCenter: parent.verticalCenter
                            elide: Text.ElideRight
                            textFormat: Text.StyledText
                            text: week.esc(row.modelData.t) + (row.modelData.l ? "<font color=\"#6c6c6c\"> · " + week.esc(row.modelData.l) + "</font>" : "")
                            font.family: "Noto Sans"
                            font.pixelSize: Math.round(25 * week.s)
                        }

                        TapArea {
                            anchors.fill: parent
                            onTapped: {
                                if (row.modelData.k)
                                    week.eventTapped(row.modelData.k);
                                else
                                    week.dayTapped(block.iso);
                            }
                        }
                    }
                }

                Text {
                    visible: block.total > block.showN
                    height: week.lineH
                    verticalAlignment: Text.AlignVCenter
                    text: "+ " + (block.total - block.showN) + " autre" + (block.total - block.showN > 1 ? "s" : "") + " : ouvrir le jour"
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round(20 * week.s)

                    TapArea {
                        anchors.fill: parent
                        onTapped: week.dayTapped(block.iso)
                    }
                }
            }
        }
    }

    // The month around the week, to jump to another day.
    Item {
        id: mini

        readonly property var first: new Date(week.cursor.getFullYear(), week.cursor.getMonth(), 1)
        readonly property var gridStart: D.monthGridStart(week.cursor)
        readonly property real cw: (width - Math.round(40 * week.s)) / 7
        readonly property real ch: (height - Math.round(100 * week.s)) / 7

        x: week.blockW
        y: 3 * week.blockH
        width: week.blockW
        height: week.blockH

        Rectangle {
            width: parent.width
            height: Math.max(1, Math.round(2 * week.s))
            color: "black"
        }

        Text {
            x: Math.round(20 * week.s)
            y: Math.round(12 * week.s)
            text: D.capital(D.monthLong[mini.first.getMonth()]) + " " + mini.first.getFullYear()
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(24 * week.s)
        }

        Repeater {
            model: 49

            Item {
                id: miniCell

                required property int index
                readonly property var date: D.addDays(mini.gridStart, index - 7)
                readonly property bool inWeek: index >= 7 && date >= week.start && date < D.addDays(week.start, 7)
                readonly property bool isToday: index >= 7 && D.iso(date) === week.today

                x: Math.round(20 * week.s) + (index % 7) * mini.cw
                y: Math.round(56 * week.s) + Math.floor(index / 7) * mini.ch
                width: mini.cw
                height: mini.ch

                Rectangle {
                    anchors.fill: parent
                    anchors.margins: Math.round(2 * week.s)
                    radius: Math.round(4 * week.s)
                    color: miniCell.isToday ? "black" : "white"
                    border.color: "black"
                    border.width: miniCell.inWeek && !miniCell.isToday ? Math.max(1, Math.round(2 * week.s)) : 0
                }

                Text {
                    anchors.centerIn: parent
                    text: miniCell.index < 7 ? ["L", "M", "M", "J", "V", "S", "D"][miniCell.index] : String(miniCell.date.getDate())
                    color: miniCell.isToday ? "white" : (miniCell.index < 7 || miniCell.date.getMonth() === mini.first.getMonth() ? "black" : "#9c9c9c")
                    font.family: "Noto Sans"
                    font.bold: miniCell.index < 7
                    font.pixelSize: Math.round(20 * week.s)
                }

                TapArea {
                    anchors.fill: parent
                    enabled: miniCell.index >= 7
                    onTapped: week.dayTapped(D.iso(miniCell.date))
                }
            }
        }
    }

    function mergeAllDay(items) {
        const all = items.filter(it => it.ad);
        if (all.length < 2)
            return items;
        const merged = { k: "", c: all[0].c, ad: true, sm: 0, em: 1440, t: all.map(it => it.t).join(" · ") };
        return [merged].concat(items.filter(it => !it.ad));
    }

    function esc(t) {
        return String(t).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
    }
}
