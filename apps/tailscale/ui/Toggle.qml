import QtQuick 2.15

// A setting that is on or off: title, one line of explanation, and the
// state as a filled or empty pill on the right. A tap flips it.
Item {
    id: toggle

    // Layout scale, see main.qml.
    property real s: 1
    property string title: ""
    property string detail: ""
    property bool on: false
    property bool busy: false

    signal tapped

    height: Math.round(132 * s)
    opacity: enabled ? 1 : 0.3

    Rectangle {
        anchors.fill: parent
        color: area.armed ? "black" : "white"
    }

    Column {
        x: Math.round(32 * toggle.s)
        width: pill.x - x - Math.round(24 * toggle.s)
        anchors.verticalCenter: parent.verticalCenter
        spacing: Math.round(8 * toggle.s)

        Text {
            width: parent.width
            text: toggle.title
            textFormat: Text.PlainText
            elide: Text.ElideRight
            color: area.armed ? "white" : "black"
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(29 * toggle.s)
        }

        Text {
            width: parent.width
            text: toggle.detail
            textFormat: Text.PlainText
            wrapMode: Text.Wrap
            maximumLineCount: 2
            elide: Text.ElideRight
            color: area.armed ? "white" : "#333333"
            font.family: "Noto Sans"
            font.pixelSize: Math.round(22 * toggle.s)
        }
    }

    Rectangle {
        id: pill
        anchors.right: parent.right
        anchors.rightMargin: Math.round(32 * toggle.s)
        anchors.verticalCenter: parent.verticalCenter
        width: Math.round(120 * toggle.s)
        height: Math.round(60 * toggle.s)
        radius: height / 2
        color: toggle.on !== area.armed ? "black" : "white"
        border.color: area.armed ? "white" : "black"
        border.width: Math.max(2, Math.round(3 * toggle.s))

        Text {
            anchors.centerIn: parent
            text: toggle.busy ? "…" : (toggle.on ? "On" : "Off")
            color: toggle.on !== area.armed ? "white" : "black"
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(24 * toggle.s)
        }
    }

    Rectangle {
        anchors.bottom: parent.bottom
        width: parent.width
        height: 1
        color: "#999999"
    }

    TapArea {
        id: area
        anchors.fill: parent
        enabled: !toggle.busy
        slop: Math.round(40 * toggle.s)
        onTapped: toggle.tapped()
    }
}
