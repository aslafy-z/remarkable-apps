pragma ComponentBehavior: Bound
import QtQuick 2.15

// Full-screen list of saved sessions: a 4 x 5 grid of thumbnails, newest
// first, with its own rail. A tap selects, a second tap opens.
Rectangle {
    id: picker

    property real s: 1
    property real railWidth: 200
    // Rows sent by the backend: {id, updated, strokes, subject, thumb, bytes}.
    property var sessions: []
    property string current: ""
    property bool storageFull: false
    property string selected: ""
    property int page: 0
    property bool confirmDelete: false

    readonly property int perPage: 20
    readonly property int pages: Math.max(1, Math.ceil(sessions.length / perPage))

    signal back
    signal closeApp
    signal openSession(string id)
    signal newSession
    signal exportSession(string id)
    signal deleteSession(string id)

    color: "white"

    function show(list, currentId) {
        sessions = list;
        current = currentId;
        if (selected === "" || !list.some(r => r.id === selected))
            selected = currentId;
        page = Math.min(page, pages - 1);
        confirmDelete = false;
    }

    function turn(delta) {
        page = Math.max(0, Math.min(pages - 1, page + delta));
        confirmDelete = false;
    }

    function label(ms) {
        var d = new Date(ms);
        function two(n) { return (n < 10 ? "0" : "") + n; }
        return two(d.getDate()) + "/" + two(d.getMonth() + 1) + " " + two(d.getHours()) + ":" + two(d.getMinutes());
    }

    // Grid.
    Item {
        id: gridArea
        anchors.left: parent.left
        anchors.top: parent.top
        anchors.bottom: parent.bottom
        width: parent.width - picker.railWidth

        Text {
            id: header
            x: 24 * picker.s
            y: 20 * picker.s
            text: picker.storageFull ? "Stockage plein : supprime des séances"
                                     : (picker.sessions.length + (picker.sessions.length > 1 ? " séances" : " séance") + " · page " + (picker.page + 1) + " / " + picker.pages)
            font.pixelSize: 30 * picker.s
            font.bold: picker.storageFull
        }

        Grid {
            id: grid
            x: 16 * picker.s
            anchors.top: header.bottom
            anchors.topMargin: 16 * picker.s
            columns: 4
            spacing: 12 * picker.s
            readonly property real cellW: (gridArea.width - 32 * picker.s - 3 * spacing) / 4
            readonly property real cellH: (gridArea.height - header.height - 60 * picker.s - 4 * spacing) / 5

            Repeater {
                model: Math.max(0, Math.min(picker.perPage, picker.sessions.length - picker.page * picker.perPage))
                delegate: Rectangle {
                    id: cell
                    required property int index
                    readonly property var row: picker.sessions[picker.page * picker.perPage + index]
                    width: grid.cellW
                    height: grid.cellH
                    border.color: "black"
                    border.width: (row && row.id === picker.selected ? 6 : 1) * picker.s
                    radius: 8 * picker.s

                    Image {
                        anchors.top: parent.top
                        anchors.topMargin: 8 * picker.s
                        anchors.horizontalCenter: parent.horizontalCenter
                        width: parent.width - 16 * picker.s
                        height: parent.height - 70 * picker.s
                        fillMode: Image.PreserveAspectFit
                        cache: false
                        asynchronous: true
                        source: cell.row ? "file://" + cell.row.thumb : ""
                    }
                    Text {
                        anchors.bottom: parent.bottom
                        anchors.bottomMargin: 30 * picker.s
                        x: 10 * picker.s
                        width: parent.width - 20 * picker.s
                        elide: Text.ElideRight
                        text: cell.row ? picker.label(cell.row.updated) + (cell.row.id === picker.current ? " · ouverte" : "") : ""
                        font.pixelSize: 20 * picker.s
                        font.bold: true
                    }
                    Text {
                        anchors.bottom: parent.bottom
                        anchors.bottomMargin: 6 * picker.s
                        x: 10 * picker.s
                        width: parent.width - 20 * picker.s
                        elide: Text.ElideRight
                        text: cell.row ? (cell.row.subject || (cell.row.strokes + " traits")) : ""
                        font.pixelSize: 20 * picker.s
                    }
                    TapHandler {
                        acceptedDevices: PointerDevice.AllDevices
                        onTapped: {
                            if (!cell.row)
                                return;
                            picker.confirmDelete = false;
                            if (picker.selected === cell.row.id)
                                picker.openSession(cell.row.id);
                            else
                                picker.selected = cell.row.id;
                        }
                    }
                }
            }
        }

        Text {
            anchors.centerIn: parent
            visible: picker.sessions.length === 0
            text: "Aucune séance enregistrée"
            font.pixelSize: 32 * picker.s
        }

        // Delete confirmation, at the bottom next to the rail.
        Rectangle {
            visible: picker.confirmDelete
            anchors.bottom: parent.bottom
            anchors.right: parent.right
            anchors.margins: 16 * picker.s
            width: 640 * picker.s
            height: 110 * picker.s
            color: "white"
            border.color: "black"
            border.width: 4 * picker.s
            Text {
                anchors.centerIn: parent
                width: parent.width - 32 * picker.s
                wrapMode: Text.WordWrap
                text: "Supprimer cette séance pour de bon ? Touche Confirmer."
                font.pixelSize: 26 * picker.s
            }
        }

        PointHandler {
            acceptedDevices: PointerDevice.TouchScreen
            property point start
            onActiveChanged: {
                if (active) {
                    start = point.position;
                    return;
                }
                var dx = point.position.x - start.x, dy = point.position.y - start.y;
                if (Math.abs(dx) >= 150 * picker.s && Math.abs(dx) >= 2 * Math.abs(dy))
                    picker.turn(dx < 0 ? 1 : -1);
            }
        }
    }

    Rectangle {
        anchors.right: parent.right
        width: picker.railWidth
        height: parent.height
        color: "white"
        Rectangle { width: 2 * picker.s; height: parent.height; color: "black" }

        Column {
            anchors.bottom: parent.bottom
            anchors.bottomMargin: 12 * picker.s
            anchors.horizontalCenter: parent.horizontalCenter
            spacing: 12 * picker.s
            RailButton {
                s: picker.s
                text: picker.confirmDelete ? "Confirmer" : "Supprimer"
                active: picker.confirmDelete
                enabled: picker.selected !== ""
                onClicked: {
                    if (!picker.confirmDelete) {
                        picker.confirmDelete = true;
                        return;
                    }
                    picker.confirmDelete = false;
                    picker.deleteSession(picker.selected);
                    picker.selected = "";
                }
            }
            RailButton { s: picker.s; text: "Exporter"; enabled: picker.selected !== ""; onClicked: { picker.confirmDelete = false; picker.exportSession(picker.selected); } }
            RailButton { s: picker.s; text: "Nouvelle"; enabled: !picker.storageFull; onClicked: picker.newSession() }
            RailButton { s: picker.s; text: "Ouvrir"; enabled: picker.selected !== ""; onClicked: picker.openSession(picker.selected) }
            RailButton { s: picker.s; text: "‹ Page"; enabled: picker.page > 0; onClicked: picker.turn(-1) }
            RailButton { s: picker.s; text: "Page ›"; enabled: picker.page < picker.pages - 1; onClicked: picker.turn(1) }
            RailButton { s: picker.s; text: "Retour"; onClicked: picker.back() }
            RailButton { s: picker.s; text: "Fermer"; onClicked: picker.closeApp() }
        }
    }
}
