pragma ComponentBehavior: Bound
import QtQuick 2.15
import "Flight.js" as Flight

// "Vols": the saved flights. A tap makes a flight the active one; the rail
// creates, edits, reverses or deletes.
Item {
    id: page

    property real s: 1
    property var flights: []
    property string activeId: ""
    property string status: ""

    readonly property real pad: Math.round(32 * s)

    signal activated(string id)

    Header {
        id: header
        width: parent.width
        s: page.s
        title: "Vols enregistrés"
        status: page.status
    }

    Column {
        anchors.top: header.bottom
        anchors.topMargin: Math.round(12 * page.s)
        x: page.pad
        width: parent.width - 2 * page.pad

        Text {
            visible: page.flights.length === 0
            width: parent.width
            wrapMode: Text.WordWrap
            text: "Aucun vol. « Nouveau » à droite : départ, arrivée, heure de départ et durée (ou heure d'arrivée). Tout est calculé sur la tablette, sans réseau ni GPS."
            font.family: "Noto Sans"
            font.pixelSize: Math.round(32 * page.s)
        }

        Repeater {
            model: page.flights.length

            Rectangle {
                id: row
                required property int index
                readonly property var flight: page.flights[index] || {}
                readonly property bool active: flight.id === page.activeId
                objectName: "flight-" + index
                width: parent.width
                height: Math.round(132 * page.s)
                color: area.armed ? "black" : "white"

                Rectangle {
                    visible: row.active
                    width: Math.round(14 * page.s)
                    height: parent.height - Math.round(20 * page.s)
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
                    x: Math.round(32 * page.s)
                    width: parent.width - x - Math.round(12 * page.s)
                    anchors.verticalCenter: parent.verticalCenter
                    Text {
                        width: parent.width
                        text: Flight.title(row.flight) + (row.active ? "   · vol affiché" : "")
                        color: area.armed ? "white" : "black"
                        elide: Text.ElideRight
                        textFormat: Text.PlainText
                        font.family: "Noto Sans"
                        font.bold: true
                        font.pixelSize: Math.round(40 * page.s)
                    }
                    Text {
                        width: parent.width
                        text: Flight.summary(row.flight)
                        color: area.armed ? "white" : "black"
                        elide: Text.ElideRight
                        textFormat: Text.PlainText
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(28 * page.s)
                    }
                }
                TapArea {
                    id: area
                    anchors.fill: parent
                    slop: Math.round(40 * page.s)
                    onTapped: page.activated(row.flight.id)
                }
            }
        }

        Item { width: 1; height: Math.round(30 * page.s) }

        Text {
            width: parent.width
            wrapMode: Text.WordWrap
            text: "Le modèle : roulage 15 min, montée 20 min, croisière à vitesse constante sur l'orthodromie (ou par les points de passage), descente 25 min, roulage 5 min. « Décollé » ou un passage touché deux fois dans « Dessous » recale l'horaire."
            font.family: "Noto Sans"
            font.pixelSize: Math.round(24 * page.s)
        }

        Item { width: 1; height: Math.round(16 * page.s) }

        Text {
            width: parent.width
            wrapMode: Text.WordWrap
            text: "Données : Natural Earth (domaine public), OurAirports (domaine public), GeoNames (CC BY 4.0, fuseaux horaires des aéroports)."
            font.family: "Noto Sans"
            font.pixelSize: Math.round(22 * page.s)
        }
    }
}
