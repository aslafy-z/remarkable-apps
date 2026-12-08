pragma ComponentBehavior: Bound
import QtQuick 2.15

// "En dessous": what the model puts under the aircraft, the cities around
// it, and the crossings along the route. A tap on a crossing, then a
// second tap on the same row, recalibrates the flight there.
Item {
    id: sheet

    property real s: 1
    property var info: null
    // The info with the details this view needs, or null: the map view's
    // info leaves them out.
    readonly property var d: info && info.clockDep !== undefined ? info : null
    property int page: 0
    property int armed: -1

    readonly property real pad: Math.round(32 * s)
    readonly property real rowHeight: Math.round(74 * s)
    readonly property var timeline: d ? d.timeline : []
    readonly property int rowsPerPage: Math.max(1, Math.floor((height - list.y - Math.round(24 * s)) / rowHeight))
    readonly property int pages: Math.max(1, Math.ceil(timeline.length / rowsPerPage))
    // First row of the timeline that is still ahead.
    readonly property int nextIndex: {
        for (var i = 0; i < timeline.length; i++)
            if (!timeline[i].past)
                return i;
        return timeline.length;
    }

    signal recalibrate(real distance, string label)

    // The page count follows the number of city rows above the list.
    onPagesChanged: page = Math.min(page, pages - 1)

    function showCurrent() {
        page = Math.min(pages - 1, Math.floor(nextIndex / rowsPerPage));
        armed = -1;
    }
    function nextPage() {
        if (page < pages - 1)
            page++;
        armed = -1;
    }
    function previousPage() {
        if (page > 0)
            page--;
        armed = -1;
    }

    Header {
        id: header
        width: parent.width
        s: sheet.s
        title: "En dessous"
        status: sheet.d ? sheet.d.status : ""
    }

    Column {
        id: upper
        anchors.top: header.bottom
        anchors.topMargin: Math.round(16 * sheet.s)
        x: sheet.pad
        width: parent.width - 2 * sheet.pad
        spacing: Math.round(6 * sheet.s)

        Text {
            objectName: "belowName"
            width: parent.width
            text: sheet.d ? (sheet.d.atGate || sheet.d.arrived ? sheet.d.above : sheet.d.below.name) : ""
            elide: Text.ElideRight
            textFormat: Text.PlainText
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(64 * sheet.s)
        }

        Text {
            width: parent.width
            text: sheet.d ? sheet.d.position + " · selon la route estimée" + (sheet.d.spread ? " (" + sheet.d.spread + ")" : "") : ""
            elide: Text.ElideRight
            font.family: "Noto Sans"
            font.pixelSize: Math.round(26 * sheet.s)
        }

        Text {
            width: parent.width
            text: sheet.d ? "Aéroport le plus proche : " + sheet.d.nearestAirport : ""
            elide: Text.ElideRight
            textFormat: Text.PlainText
            font.family: "Noto Sans"
            font.pixelSize: Math.round(28 * sheet.s)
        }

        Text {
            width: parent.width
            text: sheet.d ? "Soleil : " + sheet.d.sun : ""
            elide: Text.ElideRight
            font.family: "Noto Sans"
            font.pixelSize: Math.round(28 * sheet.s)
        }

        Item { width: 1; height: Math.round(8 * sheet.s) }

        Text {
            text: "Villes à moins de 300 km (côté dans le sens du vol)"
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(28 * sheet.s)
        }

        Text {
            visible: sheet.d !== null && sheet.d.cities.length === 0
            text: "aucune"
            font.family: "Noto Sans"
            font.pixelSize: Math.round(28 * sheet.s)
        }

        Repeater {
            model: sheet.d ? sheet.d.cities.length : 0

            Row {
                id: cityRow
                required property int index
                readonly property var city: sheet.d.cities[index] || {}
                width: upper.width
                height: Math.round(50 * sheet.s)

                Text {
                    width: parent.width * 0.42
                    anchors.verticalCenter: parent.verticalCenter
                    text: (cityRow.city.name || "") + " · " + (cityRow.city.country || "")
                    elide: Text.ElideRight
                    textFormat: Text.PlainText
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round(28 * sheet.s)
                }
                Text {
                    width: parent.width * 0.18
                    anchors.verticalCenter: parent.verticalCenter
                    text: cityRow.city.pop || ""
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(24 * sheet.s)
                }
                Text {
                    width: parent.width * 0.14
                    anchors.verticalCenter: parent.verticalCenter
                    text: cityRow.city.distance || ""
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(26 * sheet.s)
                }
                Text {
                    width: parent.width * 0.26
                    anchors.verticalCenter: parent.verticalCenter
                    text: cityRow.city.side || ""
                    elide: Text.ElideRight
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(26 * sheet.s)
                }
            }
        }

        Item { width: 1; height: Math.round(10 * sheet.s) }

        Item {
            width: parent.width
            height: Math.round(44 * sheet.s)

            Text {
                anchors.verticalCenter: parent.verticalCenter
                text: "Le long de la route"
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(28 * sheet.s)
            }
            Text {
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                text: "page " + (sheet.page + 1) + " / " + sheet.pages + " · toucher deux fois pour recaler"
                font.family: "Noto Sans"
                font.pixelSize: Math.round(22 * sheet.s)
            }
        }
    }

    Column {
        id: list
        anchors.top: upper.bottom
        x: sheet.pad
        width: parent.width - 2 * sheet.pad

        Text {
            visible: sheet.timeline.length === 0
            text: "Pas de côte ni de frontière sur la route."
            font.family: "Noto Sans"
            font.pixelSize: Math.round(28 * sheet.s)
        }

        Repeater {
            model: Math.max(0, Math.min(sheet.rowsPerPage, sheet.timeline.length - sheet.page * sheet.rowsPerPage))

            Rectangle {
                id: eventRow
                required property int index
                readonly property int at: sheet.page * sheet.rowsPerPage + index
                readonly property var event: sheet.timeline[at] || {}
                readonly property bool isArmed: sheet.armed === at
                objectName: "event-" + at
                width: list.width
                height: sheet.rowHeight
                color: isArmed ? "black" : "white"
                border.width: at === sheet.nextIndex ? Math.max(2, Math.round(4 * sheet.s)) : 0
                border.color: "black"

                Rectangle {
                    width: parent.width
                    height: 1
                    anchors.bottom: parent.bottom
                    color: "#808080"
                }

                Text {
                    x: Math.round(14 * sheet.s)
                    width: parent.width * 0.19
                    anchors.verticalCenter: parent.verticalCenter
                    text: eventRow.isArmed ? "Recaler ?" : (eventRow.event.when || "")
                    color: eventRow.isArmed ? "white" : "black"
                    elide: Text.ElideRight
                    font.family: "Noto Sans"
                    font.bold: !eventRow.event.past
                    font.pixelSize: Math.round(24 * sheet.s)
                }
                Text {
                    x: parent.width * 0.22
                    width: parent.width * 0.6
                    anchors.verticalCenter: parent.verticalCenter
                    text: eventRow.isArmed ? "Toucher encore : l'avion est ici maintenant" : (eventRow.event.text || "")
                    color: eventRow.isArmed ? "white" : "black"
                    elide: Text.ElideRight
                    textFormat: Text.PlainText
                    font.family: "Noto Sans"
                    font.bold: !eventRow.event.past
                    font.pixelSize: Math.round(28 * sheet.s)
                }
                Text {
                    anchors.right: parent.right
                    anchors.rightMargin: Math.round(14 * sheet.s)
                    width: parent.width * 0.16
                    horizontalAlignment: Text.AlignRight
                    anchors.verticalCenter: parent.verticalCenter
                    text: eventRow.event.at || ""
                    color: eventRow.isArmed ? "white" : "black"
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(22 * sheet.s)
                }

                TapArea {
                    anchors.fill: parent
                    slop: Math.round(40 * sheet.s)
                    onTapped: {
                        if (sheet.armed === eventRow.at) {
                            sheet.armed = -1;
                            sheet.recalibrate(eventRow.event.d, eventRow.event.text);
                        } else {
                            sheet.armed = eventRow.at;
                        }
                    }
                }
            }
        }
    }
}
