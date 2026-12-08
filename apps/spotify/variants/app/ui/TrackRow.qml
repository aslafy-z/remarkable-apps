import QtQuick 2.15

// A track of an album or playlist: number or cover, title in bold, the
// explicit badge and artists in gray, "…" on the right. The track playing
// is marked with bars and underlined.
Rectangle {
    id: rowItem

    property real s: 1
    property var store: null
    property var row: ({})
    property bool current: false
    // Show the cover instead of the number (playlists, liked tracks).
    property bool thumb: false
    property int number: 0

    signal tapped(var row)
    signal held(var row)

    height: Math.round(112 * s)
    color: area.armed ? "#d8d8d8" : "white"

    Item {
        id: lead
        x: Math.round(32 * rowItem.s)
        width: rowItem.thumb ? Math.round(88 * rowItem.s) : Math.round(64 * rowItem.s)
        height: parent.height

        Cover {
            visible: rowItem.thumb
            anchors.verticalCenter: parent.verticalCenter
            width: parent.width
            height: width
            store: rowItem.store
            url: rowItem.thumb ? (rowItem.row.img || "") : ""
        }
        Text {
            visible: !rowItem.thumb && !rowItem.current
            anchors.verticalCenter: parent.verticalCenter
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            text: rowItem.number > 0 ? rowItem.number : ""
            color: "#505050"
            font.family: "Noto Sans"
            font.pixelSize: Math.round(28 * rowItem.s)
        }
        Icon {
            visible: !rowItem.thumb && rowItem.current
            anchors.centerIn: parent
            width: Math.round(36 * rowItem.s)
            height: width
            name: "bars"
        }
    }

    Column {
        anchors.left: lead.right
        anchors.leftMargin: Math.round(24 * rowItem.s)
        anchors.right: dots.left
        anchors.verticalCenter: parent.verticalCenter
        spacing: Math.round(4 * rowItem.s)

        Row {
            width: parent.width
            spacing: Math.round(10 * rowItem.s)

            Icon {
                visible: rowItem.thumb && rowItem.current
                anchors.verticalCenter: parent.verticalCenter
                width: Math.round(28 * rowItem.s)
                height: width
                name: "bars"
            }
            Text {
                objectName: "trackTitle"
                width: parent.width - (rowItem.thumb && rowItem.current ? Math.round(38 * rowItem.s) : 0)
                text: rowItem.row.t || ""
                elide: Text.ElideRight
                textFormat: Text.PlainText
                font.family: "Noto Sans"
                font.bold: true
                font.underline: rowItem.current
                font.pixelSize: Math.round(30 * rowItem.s)
            }
        }
        Row {
            width: parent.width
            spacing: Math.round(10 * rowItem.s)

            Rectangle {
                visible: rowItem.row.ex === true
                anchors.verticalCenter: parent.verticalCenter
                width: Math.round(28 * rowItem.s)
                height: width
                radius: Math.round(4 * rowItem.s)
                color: "#606060"

                Text {
                    anchors.centerIn: parent
                    text: "E"
                    color: "white"
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round(18 * rowItem.s)
                }
            }
            Text {
                width: parent.width - (rowItem.row.ex === true ? Math.round(38 * rowItem.s) : 0)
                text: rowItem.row.s || ""
                elide: Text.ElideRight
                textFormat: Text.PlainText
                color: "#505050"
                font.family: "Noto Sans"
                font.pixelSize: Math.round(24 * rowItem.s)
            }
        }
    }

    IconButton {
        id: dots
        objectName: "rowMore"
        s: rowItem.s
        icon: "more"
        anchors.right: parent.right
        anchors.rightMargin: Math.round(12 * rowItem.s)
        anchors.verticalCenter: parent.verticalCenter
        onClicked: rowItem.held(rowItem.row)
    }

    TapArea {
        id: area
        anchors.left: parent.left
        anchors.right: dots.left
        height: parent.height
        slop: Math.round(40 * rowItem.s)
        onTapped: rowItem.tapped(rowItem.row)
        onHeld: rowItem.held(rowItem.row)
    }
}
