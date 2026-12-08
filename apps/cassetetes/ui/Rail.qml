import QtQuick 2.15

// The control column along the right edge. Buttons stack from the bottom,
// so that a thumb resting on that edge reaches them by moving up and down;
// the last ones (Accueil, Fermer) keep the same place in every view. The
// top slot holds the rare, destructive actions, away from the stack.
Item {
    id: rail

    // Layout scale, see Main.qml.
    property real s: 1
    default property alias buttons: column.data
    property alias topButtons: topColumn.data

    width: Math.round(232 * s)

    Rectangle {
        width: Math.max(2, Math.round(3 * rail.s))
        height: parent.height
        color: "black"
    }

    Column {
        id: topColumn
        anchors.top: parent.top
        anchors.topMargin: Math.round(24 * rail.s)
        anchors.horizontalCenter: parent.horizontalCenter
        spacing: Math.round(10 * rail.s)
    }

    Column {
        id: column
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Math.round(36 * rail.s)
        anchors.horizontalCenter: parent.horizontalCenter
        spacing: Math.round(10 * rail.s)
    }
}
