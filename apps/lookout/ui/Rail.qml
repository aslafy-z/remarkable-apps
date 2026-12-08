import QtQuick 2.15

// The control column on the right edge, for the right thumb. Buttons stack
// from the bottom; Close, Back, Page down and Page up keep the same place
// in every view and are dimmed, never hidden, when they have nothing to do.
// A view's own buttons go above them, the most frequent lowest.
Item {
    id: rail

    property real s: 1
    property bool canBack: true
    property bool canPageUp: false
    property bool canPageDown: false
    property string backText: "Retour"
    default property alias buttons: extra.data

    signal closeRequested
    signal backRequested
    signal pageUp
    signal pageDown

    width: Math.round(200 * s)

    Rectangle {
        width: Math.max(2, Math.round(3 * rail.s))
        height: parent.height
        color: "black"
    }

    Column {
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Math.round(20 * rail.s)
        anchors.horizontalCenter: parent.horizontalCenter
        anchors.horizontalCenterOffset: Math.round(2 * rail.s)
        spacing: Math.round(12 * rail.s)

        Column {
            id: extra
            spacing: Math.round(12 * rail.s)
        }

        Item {
            width: 1
            height: extra.children.length > 0 ? Math.round(12 * rail.s) : 0
        }

        RailButton {
            objectName: "railPageUp"
            s: rail.s
            text: "Page ↑"
            enabled: rail.canPageUp
            onClicked: rail.pageUp()
        }

        RailButton {
            objectName: "railPageDown"
            s: rail.s
            text: "Page ↓"
            enabled: rail.canPageDown
            onClicked: rail.pageDown()
        }

        RailButton {
            objectName: "railBack"
            s: rail.s
            text: rail.backText
            enabled: rail.canBack
            onClicked: rail.backRequested()
        }

        RailButton {
            objectName: "railClose"
            s: rail.s
            text: "Fermer"
            onClicked: rail.closeRequested()
        }
    }
}
