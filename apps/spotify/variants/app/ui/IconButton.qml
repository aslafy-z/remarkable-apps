import QtQuick 2.15

// A round touch target around an icon: plain, or filled black with a
// white icon for the big play button.
Item {
    id: button

    property real s: 1
    property string icon: ""
    property bool filled: false
    // The icon's own filled variant (liked heart, active shuffle).
    property bool on: false
    property real iconSize: 48 * s
    // Optional text under the icon.
    property string label: ""

    signal clicked
    signal held

    width: Math.max(Math.round(72 * s), iconSize + Math.round(24 * s))
    height: width
    opacity: enabled ? 1 : 0.3

    Rectangle {
        anchors.fill: parent
        radius: width / 2
        color: button.filled ? (area.armed ? "#404040" : "black") : (area.armed ? "#d0d0d0" : "transparent")
    }

    Icon {
        anchors.centerIn: parent
        width: button.iconSize
        height: button.iconSize
        name: button.icon
        filled: button.on
        color: button.filled ? "white" : "black"
    }

    TapArea {
        id: area
        anchors.fill: parent
        anchors.margins: -Math.round(6 * button.s)
        slop: Math.round(40 * button.s)
        onTapped: button.clicked()
        onHeld: button.held()
    }
}
