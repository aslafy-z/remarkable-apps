import QtQuick 2.15

// Right rail. Close sits apart at the top; the views and Refresh are
// stacked from the bottom corner, next to the paging buttons of the content,
// where the right thumb rests.
Rectangle {
    id: rail
    property real u: 1
    property var account: null
    property string view: "books"
    property bool unfiltered: true
    property int books: 0
    property int authors: 0
    property int active: 0
    property int finished: 0
    signal pick(string view)
    signal refresh
    signal leave

    color: "white"
    width: 250 * u

    Rectangle { width: 3 * rail.u; height: parent.height; color: "black" }

    Item {
        id: mark
        width: parent.width
        height: 96 * u
        Text {
            x: 22 * rail.u
            y: 12 * rail.u
            text: "Bibliothèque"
            color: "black"
            font.family: "Noto Serif"
            font.bold: true
            font.pixelSize: 29 * rail.u
        }
        Text {
            x: 23 * rail.u
            y: 58 * rail.u
            text: rail.account ? rail.account.name.toUpperCase() : "OPDS"
            color: "#444"
            font.family: "Noto Mono"
            font.pixelSize: 15 * rail.u
            font.letterSpacing: 4 * rail.u
        }
        Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 3 * rail.u; color: "black" }
    }

    Btn {
        anchors.top: mark.bottom
        anchors.topMargin: 16 * u
        x: 22 * u
        width: parent.width - 38 * u
        unit: rail.u
        label: "Close"
        onTapped: rail.leave()
    }

    // One view of the rail: a name, an optional count and a second line.
    component Block: Rectangle {
        id: block
        property string name: ""
        property string key: ""
        property string count: ""
        property string note: ""
        property bool on: rail.view === key
        width: parent ? parent.width : 0
        height: (note !== "" ? 92 : 76) * rail.u
        color: on ? "black" : "white"
        Text {
            x: 20 * rail.u
            y: block.note !== "" ? 14 * rail.u : (parent.height - height) / 2
            width: parent.width - 30 * rail.u - badge.width
            elide: Text.ElideRight
            text: block.name
            color: block.on ? "white" : "black"
            font.family: "Noto Sans"
            font.pixelSize: 24 * rail.u
            font.bold: true
        }
        Text {
            x: 20 * rail.u
            y: 54 * rail.u
            width: parent.width - 30 * rail.u
            visible: block.note !== ""
            elide: Text.ElideRight
            text: block.note
            color: block.on ? "white" : "#444"
            font.family: "Noto Sans"
            font.pixelSize: 17 * rail.u
        }
        Rectangle {
            id: badge
            anchors.right: parent.right
            anchors.rightMargin: 16 * rail.u
            y: block.note !== "" ? 14 * rail.u : (parent.height - height) / 2
            visible: block.count !== ""
            width: visible ? Math.max(36 * rail.u, num.implicitWidth + 16 * rail.u) : 0
            height: 36 * rail.u
            color: block.on ? "white" : "black"
            Text {
                id: num
                anchors.centerIn: parent
                text: block.count
                color: block.on ? "black" : "white"
                font.family: "Noto Mono"
                font.pixelSize: 19 * rail.u
                font.bold: true
            }
        }
        Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: "#999"; visible: !block.on }
        Touch { anchors.fill: parent; unit: rail.u; onTapped: rail.pick(block.key) }
    }

    Column {
        anchors.bottom: parent.bottom
        x: 3 * rail.u
        width: parent.width - 3 * rail.u
        Rectangle { width: parent.width; height: 3 * rail.u; color: "black" }
        Block {
            key: "pair"
            name: "Account"
            note: rail.account && rail.account.paired ? rail.account.user : "Not connected"
        }
        Block {
            key: "downloads"
            name: "Downloads"
            count: rail.active > 0 ? String(rail.active) : rail.finished > 0 ? String(rail.finished) : ""
        }
        Block { key: "authors"; name: "Authors"; count: rail.authors > 0 ? String(rail.authors) : "" }
        Block {
            key: "books"
            name: "All books"
            on: rail.view === "books" && rail.unfiltered
            count: rail.books > 0 ? String(rail.books) : ""
        }
        // Same height as the paging strip of the content, so Refresh lines
        // up with Previous and Next.
        Item {
            width: parent.width
            height: 92 * rail.u
            Rectangle { width: parent.width; height: 3 * rail.u; color: "black" }
            Btn {
                unit: rail.u
                x: 19 * rail.u
                width: parent.width - 38 * rail.u
                anchors.verticalCenter: parent.verticalCenter
                label: "Refresh"
                onTapped: rail.refresh()
            }
        }
    }
}
