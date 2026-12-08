pragma ComponentBehavior: Bound
import QtQuick 2.15

// "Dessous": where the train is, what is around (towns and stations with
// their side for the passenger), and the points along the way: borders,
// stations passed without stopping, reversals. Tapping one twice says "the
// train is here now".
Item {
    id: sheet

    property real s: 1
    property var info: null
    property int page: 0
    property int armed: -1
    // The info with the details this view needs, or null: the map view's
    // info leaves them out.
    readonly property var d: info && info.timeline !== undefined ? info : null

    readonly property real pad: Math.round(32 * s)
    readonly property real rowHeight: Math.round(68 * s)
    readonly property var timeline: d ? d.timeline : []
    readonly property int rowsPerPage: Math.max(1, Math.floor((height - list.y - Math.round(20 * s)) / rowHeight))
    readonly property int pages: Math.max(1, Math.ceil(timeline.length / rowsPerPage))
    readonly property int nextIndex: {
        for (var i = 0; i < timeline.length; i++)
            if (!timeline[i].past)
                return i;
        return timeline.length;
    }

    signal hereNow(real km, string label)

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
        title: "Dessous"
        status: sheet.d ? sheet.d.status : ""
    }

    Column {
        id: upper
        anchors.top: header.bottom
        anchors.topMargin: Math.round(14 * sheet.s)
        x: sheet.pad
        width: parent.width - 2 * sheet.pad
        spacing: Math.round(6 * sheet.s)

        Text {
            objectName: "areaText"
            width: parent.width
            text: sheet.d ? (sheet.d.below.department || sheet.d.below.country || "—") : ""
            elide: Text.ElideRight
            textFormat: Text.PlainText
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(60 * sheet.s)
        }
        Text {
            width: parent.width
            text: sheet.d ? (sheet.d.below.region ? "Région " + sheet.d.below.region + " · " : "") + sheet.d.position : ""
            elide: Text.ElideRight
            font.family: "Noto Sans"
            font.pixelSize: Math.round(26 * sheet.s)
        }
        Text {
            width: parent.width
            text: sheet.d ? "Assis " + sheet.d.facing + " (bouton « Assis » à droite) · " + sheet.d.sun : ""
            elide: Text.ElideRight
            font.family: "Noto Sans"
            font.pixelSize: Math.round(28 * sheet.s)
        }

        Item { width: 1; height: Math.round(6 * sheet.s) }

        Text {
            text: "Autour, à moins de 30 km"
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(28 * sheet.s)
        }
        Repeater {
            model: sheet.d ? Math.min(6, sheet.d.near.length) : 0

            Row {
                id: nearRow
                required property int index
                readonly property var p: sheet.d.near[index] || {}
                width: upper.width
                height: Math.round(46 * sheet.s)
                Text {
                    width: parent.width * 0.55
                    anchors.verticalCenter: parent.verticalCenter
                    text: nearRow.p.name || ""
                    elide: Text.ElideRight
                    textFormat: Text.PlainText
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round(28 * sheet.s)
                }
                Text {
                    width: parent.width * 0.15
                    anchors.verticalCenter: parent.verticalCenter
                    text: nearRow.p.distance || ""
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(26 * sheet.s)
                }
                Text {
                    width: parent.width * 0.3
                    anchors.verticalCenter: parent.verticalCenter
                    text: nearRow.p.side || ""
                    elide: Text.ElideRight
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(26 * sheet.s)
                }
            }
        }

        Item { width: 1; height: Math.round(6 * sheet.s) }

        Item {
            width: parent.width
            height: Math.round(40 * sheet.s)
            Text {
                anchors.verticalCenter: parent.verticalCenter
                text: "Le long du trajet"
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
            text: "Rien de notable sur votre trajet."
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
                    x: Math.round(12 * sheet.s)
                    width: parent.width * 0.2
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
                    width: parent.width * 0.64
                    anchors.verticalCenter: parent.verticalCenter
                    text: eventRow.isArmed ? "Toucher encore : le train est ici maintenant" : (eventRow.event.text || "")
                    color: eventRow.isArmed ? "white" : "black"
                    elide: Text.ElideRight
                    textFormat: Text.PlainText
                    font.family: "Noto Sans"
                    font.bold: !eventRow.event.past
                    font.pixelSize: Math.round(26 * sheet.s)
                }
                Text {
                    anchors.right: parent.right
                    anchors.rightMargin: Math.round(12 * sheet.s)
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
                            sheet.hereNow(eventRow.event.km, eventRow.event.text);
                        } else {
                            sheet.armed = eventRow.at;
                        }
                    }
                }
            }
        }
    }
}
