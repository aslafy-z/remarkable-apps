import QtQuick 2.15

// The control column along the right edge. Every view puts its buttons
// here, stacked from the bottom, so that a thumb resting on that edge
// reaches them by moving up and down only. The last four slots (Fermer,
// Retour, Suivant, Précédent) are the same in every view.
Item {
    id: rail

    // Layout scale, see main.qml.
    property real s: 1
    default property alias buttons: column.data

    width: Math.round(200 * s)

    Rectangle {
        width: Math.max(2, Math.round(3 * rail.s))
        height: parent.height
        color: "black"
    }

    Column {
        id: column
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Math.round(40 * rail.s)
        anchors.horizontalCenter: parent.horizontalCenter
        spacing: Math.round(12 * rail.s)
    }
}
