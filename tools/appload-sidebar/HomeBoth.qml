import QtQuick

// Strip above the documents, plus the full-size grid on demand: a tap on the
// reMarkable logo opens the grid, its "My files" tile closes it.
// Installed as Home.qml next to HomeStrip.qml and HomeGrid.qml, and hosted by
// appload-home.qmd.
Item {
    id: home

    property var host: null
    readonly property real reservedHeight: strip.reservedHeight

    HomeStrip {
        id: strip
        anchors.fill: parent
        host: home.host
    }

    HomeGrid {
        id: grid
        anchors.fill: parent
        host: home.host
        wanted: false
    }
}
