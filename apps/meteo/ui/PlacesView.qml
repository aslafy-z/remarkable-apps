pragma ComponentBehavior: Bound
import QtQuick 2.15
import "meteo.js" as M

// Saved places: tap one to show it, add one by name, remove one.
Item {
    id: view

    property real s: 1
    property var places: []
    property int current: 0
    // Returns the cached current conditions of a place, or null.
    property var summary: function (place) { return null; }

    signal chosen(int index)
    signal removed(int index)
    signal moved(int index)
    signal addRequested

    KButton {
        id: addButton
        objectName: "addPlace"
        s: view.s
        text: "Ajouter un lieu"
        onClicked: view.addRequested()
    }

    Text {
        anchors.left: addButton.right
        anchors.leftMargin: Math.round(24 * view.s)
        anchors.verticalCenter: addButton.verticalCenter
        text: view.places.length + (view.places.length > 1 ? " lieux" : " lieu") + ", le lieu choisi reste affiché à la réouverture"
        color: "#404040"
        font.family: "Noto Sans"
        font.pixelSize: Math.round(22 * view.s)
    }

    Column {
        anchors.top: addButton.bottom
        anchors.topMargin: Math.round(20 * view.s)
        width: parent.width

        Repeater {
            model: view.places.length

            Item {
                id: placeRow
                required property int index
                readonly property var place: view.places[index]
                readonly property var sum: view.summary(place)
                objectName: "place-" + index
                width: parent.width
                height: Math.round(120 * view.s)

                Rectangle {
                    visible: placeRow.index === view.current
                    width: Math.round(10 * view.s)
                    height: parent.height - Math.round(16 * view.s)
                    anchors.verticalCenter: parent.verticalCenter
                    color: "black"
                }
                Rectangle {
                    anchors.bottom: parent.bottom
                    width: parent.width
                    height: Math.max(1, Math.round(2 * view.s))
                    color: "#808080"
                }

                Picto {
                    id: pic
                    x: Math.round(26 * view.s)
                    anchors.verticalCenter: parent.verticalCenter
                    width: Math.round(84 * view.s)
                    height: width
                    visible: placeRow.sum !== null
                    kind: placeRow.sum ? M.codeKind(placeRow.sum.code) : "clear"
                    night: placeRow.sum ? !placeRow.sum.day : false
                }
                Text {
                    id: t
                    anchors.left: pic.right
                    anchors.leftMargin: Math.round(14 * view.s)
                    anchors.verticalCenter: parent.verticalCenter
                    width: Math.round(110 * view.s)
                    text: placeRow.sum ? M.temp(placeRow.sum.temp) : ""
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round(40 * view.s)
                }
                Column {
                    anchors.left: t.right
                    anchors.right: buttons.left
                    anchors.rightMargin: Math.round(12 * view.s)
                    anchors.verticalCenter: parent.verticalCenter
                    Text {
                        width: parent.width
                        text: placeRow.place.name
                        elide: Text.ElideRight
                        textFormat: Text.PlainText
                        font.family: "Noto Sans"
                        font.bold: placeRow.index === view.current
                        font.pixelSize: Math.round(34 * view.s)
                    }
                    Text {
                        width: parent.width
                        text: placeRow.place.detail + "  (" + M.num(placeRow.place.lat, 2) + ", " + M.num(placeRow.place.lon, 2) + ")"
                        elide: Text.ElideRight
                        textFormat: Text.PlainText
                        color: "#404040"
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(22 * view.s)
                    }
                }
                TapArea {
                    anchors.left: parent.left
                    anchors.right: buttons.left
                    height: parent.height
                    slop: Math.round(40 * view.s)
                    onTapped: view.chosen(placeRow.index)
                }
                Row {
                    id: buttons
                    anchors.right: parent.right
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: Math.round(10 * view.s)
                    KButton {
                        objectName: "up-" + placeRow.index
                        s: view.s
                        textSize: 24
                        text: "Monter"
                        enabled: placeRow.index > 0
                        onClicked: view.moved(placeRow.index)
                    }
                    KButton {
                        objectName: "remove-" + placeRow.index
                        s: view.s
                        textSize: 24
                        text: "Retirer"
                        enabled: view.places.length > 1
                        onClicked: view.removed(placeRow.index)
                    }
                }
            }
        }
    }
}
