pragma ComponentBehavior: Bound
import QtQuick 2.15

// Spotify's bottom sheet: the item at the top (cover, title, subtitle),
// then one row per action, and Fermer. A tap above it closes it.
Item {
    id: sheet

    property real s: 1
    property var store: null
    // {title, sub, img, round, tile, options: [{key, label, icon, on}],
    //  text, extra: "volume"}
    property var model: null
    property int volume: -1

    signal chosen(string key)
    signal closed

    visible: model !== null

    Rectangle {
        anchors.fill: parent
        color: "#40000000"
    }

    TapArea {
        anchors.fill: parent
        onTapped: sheet.closed()
    }

    Rectangle {
        id: panel
        objectName: "sheetPanel"
        anchors.bottom: parent.bottom
        width: parent.width
        height: content.height + Math.round(48 * sheet.s)
        radius: Math.round(28 * sheet.s)
        color: "white"
        border.color: "black"
        border.width: Math.max(1, Math.round(3 * sheet.s))

        // Swallows taps between the rows.
        MouseArea {
            anchors.fill: parent
        }

        Column {
            id: content
            y: Math.round(24 * sheet.s)
            width: parent.width

            Rectangle {
                anchors.horizontalCenter: parent.horizontalCenter
                width: Math.round(96 * sheet.s)
                height: Math.round(8 * sheet.s)
                radius: height / 2
                color: "#a0a0a0"
            }

            Item {
                width: parent.width
                height: Math.round(160 * sheet.s)

                Cover {
                    id: pic
                    visible: sheet.model !== null && (sheet.model.img !== undefined || sheet.model.tile === true)
                    x: Math.round(40 * sheet.s)
                    anchors.verticalCenter: parent.verticalCenter
                    width: visible ? Math.round(112 * sheet.s) : 0
                    height: width
                    store: sheet.store
                    url: sheet.model && sheet.model.img ? sheet.model.img : ""
                    round: sheet.model !== null && sheet.model.round === true
                    tile: sheet.model !== null && sheet.model.tile === true
                }
                Column {
                    anchors.left: pic.right
                    anchors.leftMargin: Math.round(28 * sheet.s)
                    anchors.right: parent.right
                    anchors.rightMargin: Math.round(40 * sheet.s)
                    anchors.verticalCenter: parent.verticalCenter

                    Text {
                        objectName: "sheetTitle"
                        width: parent.width
                        text: sheet.model ? sheet.model.title : ""
                        elide: Text.ElideRight
                        textFormat: Text.PlainText
                        font.family: "Noto Sans"
                        font.bold: true
                        font.pixelSize: Math.round(34 * sheet.s)
                    }
                    Text {
                        width: parent.width
                        visible: text !== ""
                        text: sheet.model && sheet.model.sub ? sheet.model.sub : ""
                        elide: Text.ElideRight
                        textFormat: Text.PlainText
                        color: "#505050"
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(26 * sheet.s)
                    }
                }
            }

            Rectangle {
                width: parent.width
                height: 1
                color: "#c0c0c0"
            }

            Text {
                visible: text !== ""
                x: Math.round(40 * sheet.s)
                width: parent.width - 2 * x
                topPadding: Math.round(20 * sheet.s)
                bottomPadding: Math.round(12 * sheet.s)
                wrapMode: Text.Wrap
                text: sheet.model && sheet.model.text ? sheet.model.text : ""
                font.family: "Noto Sans"
                font.pixelSize: Math.round(26 * sheet.s)
            }

            Repeater {
                model: sheet.model ? sheet.model.options : []

                Rectangle {
                    id: option

                    required property var modelData
                    objectName: "option-" + modelData.key
                    width: content.width
                    height: Math.round(108 * sheet.s)
                    color: optArea.armed ? "#d8d8d8" : "white"

                    Icon {
                        id: optIcon
                        x: Math.round(48 * sheet.s)
                        anchors.verticalCenter: parent.verticalCenter
                        width: Math.round(44 * sheet.s)
                        height: width
                        name: option.modelData.icon || ""
                        filled: option.modelData.on === true
                    }
                    Text {
                        anchors.left: optIcon.right
                        anchors.leftMargin: Math.round(36 * sheet.s)
                        anchors.right: parent.right
                        anchors.rightMargin: Math.round(40 * sheet.s)
                        anchors.verticalCenter: parent.verticalCenter
                        text: option.modelData.label
                        elide: Text.ElideRight
                        font.family: "Noto Sans"
                        font.bold: option.modelData.on === true
                        font.pixelSize: Math.round(32 * sheet.s)
                    }
                    TapArea {
                        id: optArea
                        anchors.fill: parent
                        slop: Math.round(40 * sheet.s)
                        onTapped: sheet.chosen(option.modelData.key)
                    }
                }
            }

            Item {
                visible: sheet.model !== null && sheet.model.extra === "volume" && sheet.volume >= 0
                width: parent.width
                height: visible ? Math.round(120 * sheet.s) : 0

                IconButton {
                    id: down
                    objectName: "volumeDown"
                    x: Math.round(40 * sheet.s)
                    anchors.verticalCenter: parent.verticalCenter
                    s: sheet.s
                    icon: "minus"
                    onClicked: sheet.chosen("volume:-10")
                }
                Rectangle {
                    anchors.left: down.right
                    anchors.leftMargin: Math.round(20 * sheet.s)
                    anchors.right: up.left
                    anchors.rightMargin: Math.round(20 * sheet.s)
                    anchors.verticalCenter: parent.verticalCenter
                    height: Math.round(10 * sheet.s)
                    radius: height / 2
                    color: "#c0c0c0"

                    Rectangle {
                        width: parent.width * Math.max(0, sheet.volume) / 100
                        height: parent.height
                        radius: height / 2
                        color: "black"
                    }
                }
                IconButton {
                    id: up
                    objectName: "volumeUp"
                    anchors.right: parent.right
                    anchors.rightMargin: Math.round(40 * sheet.s)
                    anchors.verticalCenter: parent.verticalCenter
                    s: sheet.s
                    icon: "plus"
                    onClicked: sheet.chosen("volume:10")
                }
            }

            Item {
                width: parent.width
                height: Math.round(120 * sheet.s)

                Pill {
                    objectName: "sheetClose"
                    anchors.centerIn: parent
                    s: sheet.s
                    text: "Fermer"
                    onClicked: sheet.closed()
                }
            }
        }
    }
}
