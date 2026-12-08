pragma ComponentBehavior: Bound
import QtQuick 2.15
import "Geo.js" as Geo

// "Trains": the saved journeys. A tap shows a journey; the rail adds one
// by number or by stations, edits the stops, adds the return or deletes.
Item {
    id: trains

    property real s: 1
    property var journeys: []
    property string activeId: ""
    property string status: ""
    property string feedDate: ""
    // The active journey's train is no longer in the timetable.
    property bool missing: false
    property int page: 0
    readonly property int rowsPerPage: 9
    readonly property int pages: Math.max(1, Math.ceil(journeys.length / rowsPerPage))
    onPagesChanged: page = Math.min(page, pages - 1)
    property string feedEnd: ""

    readonly property real pad: Math.round(32 * s)

    signal activated(string id)

    function summary(j) {
        var d = j.date.split("-");
        return Geo.dayLabel(Date.UTC(parseInt(d[0]), parseInt(d[1]) - 1, parseInt(d[2]))) + " · " + j.from + " → " + j.to + (j.seat ? " · " + j.seat : "");
    }

    Header {
        id: header
        width: parent.width
        s: trains.s
        title: "Mes trains"
        status: trains.status
    }

    Column {
        anchors.top: header.bottom
        anchors.topMargin: Math.round(12 * trains.s)
        x: trains.pad
        width: parent.width - 2 * trains.pad

        Text {
            visible: trains.journeys.length === 0
            width: parent.width
            wrapMode: Text.WordWrap
            text: "Aucun train. « Numéro » à droite : le numéro du billet, puis votre arrêt de descente. « Par gares » : départ, arrivée, puis le train. Tout est sur la tablette, sans réseau."
            font.family: "Noto Sans"
            font.pixelSize: Math.round(32 * trains.s)
        }

        Text {
            visible: trains.missing
            width: parent.width
            wrapMode: Text.WordWrap
            text: "Le train affiché est introuvable dans les horaires embarqués (mis à jour depuis ?)."
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(28 * trains.s)
        }

        Repeater {
            model: Math.max(0, Math.min(trains.rowsPerPage, trains.journeys.length - trains.page * trains.rowsPerPage))

            Rectangle {
                id: row
                required property int index
                readonly property var j: trains.journeys[trains.page * trains.rowsPerPage + index] || {}
                readonly property bool active: j.id === trains.activeId
                objectName: "journey-" + index
                width: parent.width
                height: Math.round(124 * trains.s)
                color: area.armed ? "black" : "white"

                Rectangle {
                    visible: row.active
                    width: Math.round(14 * trains.s)
                    height: parent.height - Math.round(20 * trains.s)
                    anchors.verticalCenter: parent.verticalCenter
                    color: area.armed ? "white" : "black"
                }
                Rectangle {
                    anchors.bottom: parent.bottom
                    width: parent.width
                    height: 1
                    color: "#808080"
                }
                Column {
                    x: Math.round(32 * trains.s)
                    width: parent.width - x - Math.round(12 * trains.s)
                    anchors.verticalCenter: parent.verticalCenter
                    Text {
                        width: parent.width
                        text: (row.j.type || "") + " " + (row.j.num || "") + (row.active ? "   · affiché" : "")
                        color: area.armed ? "white" : "black"
                        elide: Text.ElideRight
                        textFormat: Text.PlainText
                        font.family: "Noto Sans"
                        font.bold: true
                        font.pixelSize: Math.round(38 * trains.s)
                    }
                    Text {
                        width: parent.width
                        text: trains.summary(row.j)
                        color: area.armed ? "white" : "black"
                        elide: Text.ElideRight
                        textFormat: Text.PlainText
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(28 * trains.s)
                    }
                }
                TapArea {
                    id: area
                    anchors.fill: parent
                    slop: Math.round(40 * trains.s)
                    onTapped: trains.activated(row.j.id)
                }
            }
        }

        Item { width: 1; height: Math.round(30 * trains.s) }

        Text {
            width: parent.width
            wrapMode: Text.WordWrap
            text: trains.feedDate === "" ? "" : "Horaires SNCF (TGV INOUI, OUIGO, Intercités, TER, ICE, Lyria) du " + trains.feedDate + ", valables jusqu'au " + trains.feedEnd
                + ". Sans temps réel : travaux et retards ne sont pas connus ; « Retard » et « Départ » recalent l'horaire."
            font.family: "Noto Sans"
            font.pixelSize: Math.round(24 * trains.s)
        }
        Item { width: 1; height: Math.round(12 * trains.s) }
        Text {
            width: parent.width
            wrapMode: Text.WordWrap
            text: "Données : SNCF Voyageurs et SNCF Réseau (ODbL), GeoNames (CC BY 4.0), Natural Earth (domaine public)."
            font.family: "Noto Sans"
            font.pixelSize: Math.round(22 * trains.s)
        }
    }
}
