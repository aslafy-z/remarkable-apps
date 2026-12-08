pragma ComponentBehavior: Bound
import QtQuick 2.15
import "Dates.js" as D

// The list view: one page of rows, a header per day that has events,
// one line per event.
Item {
    id: list

    property real s: 1
    // Rows of the page, from D.paginate(D.listRows(days), n).
    property var rows: []
    property string today: ""
    property bool markers: false
    property bool loaded: false

    signal dayTapped(string date)
    signal eventTapped(string key)

    readonly property int rowH: Math.round(60 * s)

    Column {
        width: parent.width

        Repeater {
            model: list.rows

            Item {
                id: row

                required property var modelData
                required property int index
                readonly property var it: modelData.it || null

                objectName: modelData.head ? "head-" + modelData.d : (it ? "event-" + it.k : "more-" + modelData.d)
                width: list.width
                height: list.rowH

                // Day header.
                Rectangle {
                    visible: row.modelData.head === true
                    anchors.fill: parent
                    anchors.topMargin: row.index > 0 ? Math.round(10 * list.s) : 0
                    color: row.modelData.d === list.today ? "black" : "white"

                    Rectangle {
                        anchors.bottom: parent.bottom
                        width: parent.width
                        height: Math.max(2, Math.round(3 * list.s))
                        color: "black"
                    }

                    Text {
                        x: Math.round(20 * list.s)
                        anchors.verticalCenter: parent.verticalCenter
                        text: D.capital(D.longDate(D.parse(row.modelData.d), false)) + (row.modelData.d === list.today ? " · aujourd'hui" : "")
                        color: row.modelData.d === list.today ? "white" : "black"
                        font.family: "Noto Sans"
                        font.bold: true
                        font.pixelSize: Math.round(27 * list.s)
                    }
                }

                // Event.
                Item {
                    visible: row.it !== null
                    anchors.fill: parent

                    Marker {
                        id: mark
                        x: Math.round(22 * list.s)
                        visible: list.markers
                        anchors.verticalCenter: parent.verticalCenter
                        size: Math.round(16 * list.s)
                        index: row.it ? row.it.c : 0
                    }

                    Text {
                        id: when
                        x: Math.round(54 * list.s)
                        width: Math.round(190 * list.s)
                        anchors.verticalCenter: parent.verticalCenter
                        text: row.it ? D.span(row.it) : ""
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(23 * list.s)
                    }

                    Text {
                        x: when.x + when.width + Math.round(10 * list.s)
                        width: parent.width - x - Math.round(20 * list.s)
                        anchors.verticalCenter: parent.verticalCenter
                        elide: Text.ElideRight
                        textFormat: Text.StyledText
                        text: row.it ? list.esc(row.it.t) + (row.it.l ? "<font color=\"#6c6c6c\"> · " + list.esc(row.it.l) + "</font>" : "") : ""
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(26 * list.s)
                    }

                    Rectangle {
                        anchors.bottom: parent.bottom
                        x: Math.round(54 * list.s)
                        width: parent.width - x
                        height: 1
                        color: "#c0c0c0"
                    }
                }

                Text {
                    visible: row.modelData.more !== undefined
                    x: Math.round(54 * list.s)
                    anchors.verticalCenter: parent.verticalCenter
                    text: "+ " + (row.modelData.more || 0) + " autres : ouvrir le jour"
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round(23 * list.s)
                }

                TapArea {
                    anchors.fill: parent
                    onTapped: {
                        if (row.it)
                            list.eventTapped(row.it.k);
                        else
                            list.dayTapped(row.modelData.d);
                    }
                }
            }
        }
    }

    Text {
        anchors.centerIn: parent
        visible: list.loaded && list.rows.length === 0
        text: "Rien de prévu sur ces quatre semaines"
        color: "#6c6c6c"
        font.family: "Noto Sans"
        font.pixelSize: Math.round(34 * list.s)
    }

    function esc(t) {
        return String(t).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
    }
}
