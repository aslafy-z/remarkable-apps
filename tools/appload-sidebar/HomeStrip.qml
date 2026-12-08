import QtQuick

// Row of AppLoad applications above the documents, shown at the root of
// "My files". Installed as Home.qml and hosted by appload-home.qmd.
Item {
    id: home

    // The Loader in Navigator.qml: applications, inMyFiles, inRoot,
    // launch(application).
    property var host: null

    readonly property bool shown: host !== null && host.inMyFiles && host.inRoot
                                  && host.applications.length > 0
    // Height the documents are pushed down by.
    readonly property real reservedHeight: shown ? strip.height : 0

    readonly property int iconSize: 96
    readonly property int tileWidth: 168
    // Room for the page arrows at both ends of the row.
    readonly property int arrowWidth: 64

    Rectangle {
        id: strip
        objectName: "appLoadHomeStrip"
        visible: home.shown
        width: home.width
        height: 176
        color: "white"

        ListView {
            id: list
            objectName: "appLoadHomeStripList"
            anchors.left: parent.left
            anchors.top: parent.top
            anchors.bottom: parent.bottom
            anchors.right: tailscale.left
            // Swipes do not reach the list on the tablet, so a row longer
            // than the screen is paged with the arrows at its ends.
            readonly property bool paged: count * home.tileWidth
                                          > strip.width - tailscale.width - 48
            readonly property real pageStep: Math.max(1, Math.floor(width / home.tileWidth)) * home.tileWidth
            readonly property real maxX: Math.max(0, contentWidth - width)

            function page(direction) {
                contentX = Math.max(0, Math.min(maxX, contentX + direction * pageStep));
            }

            anchors.leftMargin: paged ? home.arrowWidth : 24
            // Paged: a whole number of tiles, so no icon is cut at an edge.
            anchors.rightMargin: paged ? home.arrowWidth
                                         + (strip.width - tailscale.width - 2 * home.arrowWidth) % home.tileWidth
                                       : 24
            orientation: ListView.Horizontal
            boundsBehavior: Flickable.StopAtBounds
            interactive: contentWidth > width
            clip: true
            model: home.host ? home.host.applications : []

            delegate: Item {
                id: tile
                required property var modelData

                objectName: "appLoadHomeApp-" + modelData.id
                width: home.tileWidth
                height: list.height

                Rectangle {
                    anchors.centerIn: icon
                    width: home.iconSize + 16
                    height: home.iconSize + 16
                    radius: 12
                    color: "white"
                    border.color: "black"
                    border.width: tap.pressed ? 4 : 0
                }

                Image {
                    id: icon
                    anchors.horizontalCenter: parent.horizontalCenter
                    y: 20
                    width: home.iconSize
                    height: home.iconSize
                    sourceSize.width: home.iconSize
                    sourceSize.height: home.iconSize
                    fillMode: Image.PreserveAspectFit
                    source: tile.modelData.icon
                }

                Text {
                    anchors.top: icon.bottom
                    anchors.topMargin: 12
                    anchors.horizontalCenter: parent.horizontalCenter
                    width: parent.width - 12
                    horizontalAlignment: Text.AlignHCenter
                    elide: Text.ElideRight
                    font.pixelSize: 24
                    color: "black"
                    text: tile.modelData.name
                }

                MouseArea {
                    id: tap
                    anchors.fill: parent
                    onClicked: home.host.launch(tile.modelData)
                }
            }
        }

        Item {
            id: prev
            objectName: "appLoadHomeStripPrev"
            readonly property bool usable: list.contentX > 0
            visible: list.paged
            anchors.left: parent.left
            anchors.top: parent.top
            anchors.bottom: parent.bottom
            anchors.bottomMargin: 2
            width: home.arrowWidth

            Text {
                anchors.centerIn: parent
                font.pixelSize: 56
                color: "black"
                opacity: prev.usable ? 1 : 0.25
                text: "\u2039"
            }

            MouseArea {
                anchors.fill: parent
                enabled: prev.usable
                onClicked: list.page(-1)
            }
        }

        Item {
            id: next
            objectName: "appLoadHomeStripNext"
            readonly property bool usable: list.contentX < list.maxX - 1
            visible: list.paged
            anchors.left: list.right
            anchors.top: parent.top
            anchors.bottom: parent.bottom
            anchors.bottomMargin: 2
            width: home.arrowWidth

            Text {
                anchors.centerIn: parent
                font.pixelSize: 56
                color: "black"
                opacity: next.usable ? 1 : 0.25
                text: "\u203A"
            }

            MouseArea {
                anchors.fill: parent
                enabled: next.usable
                onClicked: list.page(1)
            }
        }

        // Hidden, and zero wide, until its status file exists.
        TailscaleBadge {
            id: tailscale
            anchors.right: parent.right
            anchors.top: parent.top
            anchors.bottom: parent.bottom
            anchors.bottomMargin: 2
            width: available ? 216 : 0
            visible: available
            active: home.shown
            host: home.host
        }

        Rectangle {
            anchors.bottom: parent.bottom
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.leftMargin: 40
            anchors.rightMargin: 40
            height: 2
            color: "black"
        }
    }
}
