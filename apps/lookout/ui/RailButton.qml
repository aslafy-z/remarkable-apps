import QtQuick 2.15

// Button of the control column. With a caption it shows a choice and its
// value. A write button has a double border and only acts on a long press;
// while pressed it shows the name of what it will change.
Rectangle {
    id: button

    property real s: 1
    property string text: ""
    property string caption: ""
    property string value: ""
    // Drawn inverted: the most frequent action of the view, or an active
    // toggle.
    property bool selected: false
    property bool talos: false
    property bool write: false
    // Shown in place of the label while a write button is held.
    property string target: ""
    property int textSize: 26

    readonly property bool inverted: (selected && !write) || area.armed

    signal clicked
    // A write button was held long enough.
    signal held
    // A write button was only tapped.
    signal hinted

    width: Math.round(168 * s)
    height: Math.round(92 * s)
    radius: Math.round(24 * s)
    color: inverted ? "black" : "white"
    border.color: "black"
    border.width: Math.max(2, Math.round(2 * s))
    opacity: enabled ? 1 : 0.3

    Hatch {
        anchors.fill: parent
        anchors.margins: button.border.width
        radius: button.radius - button.border.width
        spacing: Math.round(10 * button.s)
        line: Math.max(1, Math.round(2 * button.s))
        visible: button.talos && !button.inverted
    }

    Rectangle {
        visible: button.write
        anchors.fill: parent
        anchors.margins: Math.round(7 * button.s)
        radius: button.radius - anchors.margins
        color: "transparent"
        border.color: button.inverted ? "white" : "black"
        border.width: Math.max(2, Math.round(2 * button.s))
    }

    Column {
        anchors.centerIn: parent
        width: parent.width - Math.round(20 * button.s)
        spacing: 0

        Text {
            visible: button.caption !== ""
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            text: button.caption
            color: button.inverted ? "white" : "black"
            elide: Text.ElideRight
            font.family: "Noto Sans"
            font.pixelSize: Math.round(18 * button.s)
        }

        Text {
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            text: button.write && area.armed && button.target !== "" ? button.target
                : (button.value !== "" ? button.value : button.text)
            textFormat: Text.PlainText
            color: button.inverted ? "white" : "black"
            elide: Text.ElideMiddle
            font.family: button.write && area.armed ? "Noto Mono" : "Noto Sans"
            font.bold: button.value !== ""
            font.pixelSize: Math.round((button.write && area.armed ? 18 : (button.value !== "" ? 24 : button.textSize)) * button.s)
            Rectangle { anchors.fill: parent; z: -1; visible: button.talos && !button.inverted; color: "white" }
        }

        Text {
            visible: button.write
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            text: area.armed ? "maintenir…" : "maintenir"
            color: button.inverted ? "white" : "black"
            font.family: "Noto Sans"
            font.pixelSize: Math.round(16 * button.s)
        }
    }

    TapArea {
        id: area
        anchors.fill: parent
        slop: Math.round(40 * button.s)
        pressAndHoldInterval: 900
        onTapped: {
            if (button.write)
                button.hinted();
            else
                button.clicked();
        }
        onHeld: {
            if (button.write)
                button.held();
        }
    }
}
