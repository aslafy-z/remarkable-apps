pragma ComponentBehavior: Bound
import QtQuick 2.15

// Search typed on large AZERTY keys, above the pinned and recent objects
// and the filters a tap inserts.
Item {
    id: search

    property var app
    readonly property real s: app ? app.s : 1
    readonly property var d: app ? (app.store[app.key] || null) : null
    readonly property string q: app ? app.query : ""
    readonly property var filters: ["ns:", "kind:", "on:", "is:failing", "is:restarting", "since:", "app="]

    function type(sign) {
        app.query = app.query + sign;
    }

    Header {
        id: header
        width: parent.width - rail.width
        s: search.s
        title: "Recherche"
        meta: "noms, kinds, labels et filtres"
    }

    Column {
        id: body
        anchors.top: header.bottom
        anchors.topMargin: Math.round(24 * search.s)
        x: Math.round(32 * search.s)
        width: header.width - Math.round(64 * search.s)
        spacing: Math.round(20 * search.s)

        Rectangle {
            objectName: "searchField"
            width: parent.width
            height: Math.round(104 * search.s)
            radius: Math.round(24 * search.s)
            border.color: "black"
            border.width: Math.round(4 * search.s)

            Text {
                x: Math.round(28 * search.s)
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width - Math.round(56 * search.s)
                text: search.q + "|"
                elide: Text.ElideLeft
                font.family: "Noto Mono"
                font.pixelSize: Math.round(40 * search.s)
            }
        }

        Label {
            visible: search.d !== null && search.d.pins.length > 0
            s: search.s
            size: 26
            font.bold: true
            text: "Épinglés"
        }

        Grid {
            visible: search.d !== null && search.d.pins.length > 0
            width: parent.width
            columns: 2
            spacing: Math.round(12 * search.s)

            Repeater {
                model: search.d ? search.d.pins : []

                Rectangle {
                    required property var modelData
                    width: (body.width - Math.round(12 * search.s)) / 2
                    height: Math.round(88 * search.s)
                    radius: Math.round(18 * search.s)
                    color: modelData.talos ? "white" : "#ebebeb"
                    border.color: "black"
                    border.width: Math.max(2, Math.round(2 * search.s))
                    Hatch {
                        anchors.fill: parent
                        anchors.margins: parent.border.width
                        radius: parent.radius - parent.border.width
                        spacing: Math.round(10 * search.s)
                        line: Math.max(1, Math.round(2 * search.s))
                        visible: parent.modelData.talos
                    }
                    Column {
                        x: Math.round(20 * search.s)
                        anchors.verticalCenter: parent.verticalCenter
                        width: parent.width - Math.round(40 * search.s)
                        Label { s: search.s; mono: true; size: 26; width: parent.width; elide: Text.ElideMiddle; wrapMode: Text.NoWrap; text: parent.parent.modelData.name }
                        Label { s: search.s; size: 20; color: "#444444"; text: parent.parent.modelData.kindApi + (parent.parent.modelData.ns ? " · " + parent.parent.modelData.ns : "") }
                    }
                    TapArea {
                        anchors.fill: parent
                        onTapped: search.app.openRef(parent.modelData)
                    }
                }
            }
        }

        Label {
            visible: search.d !== null && search.d.recents.length > 0
            s: search.s
            size: 26
            font.bold: true
            text: "Récents"
        }

        Repeater {
            model: search.d ? search.d.recents.slice(0, 4) : []
            ItemRow {
                required property var modelData
                width: body.width
                height: Math.round(80 * search.s)
                s: search.s
                item: modelData
                meta: modelData.ago
                onClicked: search.app.openRef(modelData)
            }
        }

        Label {
            s: search.s
            size: 26
            font.bold: true
            text: "Filtres, à toucher pour les insérer"
        }

        Flow {
            width: parent.width
            spacing: Math.round(10 * search.s)
            Repeater {
                model: search.filters
                Chip {
                    required property string modelData
                    s: search.s
                    name: modelData
                    onClicked: search.type((search.q === "" || search.q.endsWith(" ") ? "" : " ") + modelData)
                }
            }
        }
    }

    Rectangle {
        anchors.bottom: keyboard.top
        anchors.bottomMargin: Math.round(24 * search.s)
        x: Math.round(32 * search.s)
        width: header.width - Math.round(64 * search.s)
        height: Math.max(2, Math.round(3 * search.s))
        color: "black"
    }

    Keyboard {
        id: keyboard
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Math.round(28 * search.s)
        x: Math.round(32 * search.s)
        width: header.width - Math.round(64 * search.s)
        s: search.s
        onTyped: sign => search.type(sign)
        onErased: search.app.query = search.q.slice(0, -1)
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: search.s
        onCloseRequested: search.app.close()
        onBackRequested: search.app.back()

        RailButton {
            s: search.s
            text: "Stylet"
            onClicked: search.app.open("SearchPen", {})
        }
        RailButton {
            s: search.s
            text: "Vider"
            enabled: search.q !== ""
            onClicked: search.app.query = ""
        }
        RailButton {
            objectName: "searchGo"
            s: search.s
            text: "Valider"
            selected: true
            height: Math.round(120 * search.s)
            enabled: search.q.trim() !== ""
            onClicked: search.app.search(search.q)
        }
    }
}
