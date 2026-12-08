pragma ComponentBehavior: Bound
import QtQuick 2.15

// What needs the reader now: counts, the objects in trouble, the Talos
// upgrade on offer and the last hour of events.
Item {
    id: home

    property var app
    readonly property real s: app ? app.s : 1
    readonly property var d: app ? (app.store[app.key] || null) : null
    readonly property bool busy: app ? !!app.store["busy:" + app.key] : false
    readonly property string failure: app ? (app.store["error:" + app.key] || "") : ""
    readonly property int count: d ? d.attention.length : 0

    function nextPage() { page.pageDown(); }
    function prevPage() { return page.pageUp(); }
    function scrollBy(distance) { page.scrollBy(distance); }

    Header {
        id: header
        width: parent.width - rail.width
        s: home.s
        caption: home.d ? "Talos " + home.d.talos + " · Kubernetes " + home.d.kubernetes + " · " + home.d.sites + " sites" : "Lookout"
        title: home.d ? home.d.cluster + " ›" : "Lookout"
        meta: home.d ? "lu à " + home.d.at : ""

        TapArea {
            anchors.fill: parent
            onTapped: home.app.open("Sites", {})
        }
    }

    Page {
        id: page
        anchors.top: header.bottom
        anchors.bottom: parent.bottom
        width: header.width
        s: home.s

        Item { width: 1; height: Math.round(4 * home.s) }

        Status {
            s: home.s
            busy: home.busy
            failure: home.failure
            hasData: home.d !== null
        }

        Label {
            s: home.s
            visible: home.d !== null
            width: parent.width
            size: 52
            font.bold: true
            text: home.count === 0 ? "Rien ne demande ton attention"
                : (home.count === 1 ? "1 chose demande ton attention" : home.count + " choses demandent ton attention")
        }

        Row {
            visible: home.d !== null
            width: parent.width
            spacing: Math.round(12 * home.s)

            Tile {
                s: home.s
                width: (parent.width - 3 * parent.spacing) / 4
                talos: true
                big: home.d ? home.d.machines.ready + "/" + home.d.machines.total : ""
                small: "machines"
                onClicked: home.app.open("Sites", {})
            }
            Tile {
                s: home.s
                width: (parent.width - 3 * parent.spacing) / 4
                big: home.d ? home.d.pods.ready + "/" + home.d.pods.total : ""
                small: "pods prêts"
                onClicked: home.app.search("kind:pod is:unhealthy")
            }
            Tile {
                s: home.s
                width: (parent.width - 3 * parent.spacing) / 4
                talos: true
                big: home.d && home.d.etcd ? home.d.etcd.ready + "/" + home.d.etcd.total : "?"
                small: "etcd"
                onClicked: home.app.open("Etcd", {})
            }
            Tile {
                s: home.s
                width: (parent.width - 3 * parent.spacing) / 4
                dark: home.d !== null && home.d.alerts > 0
                big: home.d && home.d.alertsKnown ? String(home.d.alerts) : "?"
                small: "alertes vmalert"
                onClicked: home.app.open("Events", { warnings: true })
            }
        }

        Repeater {
            model: home.d ? home.d.notes : []

            Row {
                required property string modelData
                width: page.width - 2 * page.margin
                spacing: Math.round(14 * home.s)

                ShapeIcon {
                    shape: "waiting"
                    s: home.s * 0.9
                    anchors.verticalCenter: parent.verticalCenter
                }
                Label {
                    s: home.s
                    size: 22
                    width: parent.width - Math.round(40 * home.s)
                    text: parent.modelData
                    color: "#333333"
                }
            }
        }

        Repeater {
            model: home.d ? home.d.attention : []

            Rectangle {
                id: card
                required property var modelData
                required property int index
                readonly property bool first: index === 0
                width: page.width - 2 * page.margin
                height: cardColumn.implicitHeight + Math.round(28 * home.s)
                radius: Math.round(24 * home.s)
                border.color: "black"
                border.width: modelData.shape === "failing" && first ? Math.round(6 * home.s) : Math.max(2, Math.round(2 * home.s))
                color: cardArea.armed ? "#dddddd" : "white"

                Column {
                    id: cardColumn
                    x: Math.round(24 * home.s)
                    y: Math.round(14 * home.s)
                    width: parent.width - Math.round(48 * home.s)
                    spacing: Math.round(10 * home.s)

                    Row {
                        width: parent.width
                        spacing: Math.round(18 * home.s)

                        ShapeIcon {
                            shape: card.modelData.shape
                            s: home.s * 1.1
                            y: Math.round(8 * home.s)
                        }
                        Column {
                            width: parent.width - Math.round(150 * home.s)
                            Label {
                                s: home.s
                                width: parent.width
                                mono: true
                                size: 30
                                font.bold: true
                                elide: Text.ElideMiddle
                                wrapMode: Text.NoWrap
                                text: card.modelData.title
                            }
                            Label {
                                s: home.s
                                width: parent.width
                                size: 24
                                text: card.modelData.detail
                            }
                        }
                        Label {
                            s: home.s
                            size: 22
                            color: "#444444"
                            text: card.modelData.age
                        }
                    }

                    Rectangle {
                        visible: card.modelData.errorLine !== ""
                        width: parent.width
                        height: errorText.implicitHeight + Math.round(20 * home.s)
                        radius: Math.round(14 * home.s)
                        color: "#ebebeb"
                        Label {
                            id: errorText
                            s: home.s
                            x: Math.round(18 * home.s)
                            anchors.verticalCenter: parent.verticalCenter
                            width: parent.width - Math.round(36 * home.s)
                            mono: true
                            size: 22
                            text: card.modelData.errorLine
                        }
                    }
                }

                TapArea {
                    id: cardArea
                    anchors.fill: parent
                    onTapped: home.app.openRef(card.modelData)
                }
            }
        }

        Rectangle {
            visible: home.d !== null && home.d.upgrade !== null
            width: parent.width
            height: Math.round(100 * home.s)
            radius: Math.round(24 * home.s)
            border.color: "black"
            border.width: Math.max(2, Math.round(2 * home.s))
            clip: true

            Hatch {
                x: parent.border.width
                y: parent.border.width
                width: Math.round(44 * home.s) - parent.border.width
                height: parent.height - 2 * parent.border.width
                radius: parent.radius - parent.border.width
                leftOnly: true
                spacing: Math.round(10 * home.s)
                line: Math.max(1, Math.round(2 * home.s))
            }
            Rectangle {
                x: Math.round(44 * home.s)
                width: Math.max(2, Math.round(2 * home.s))
                height: parent.height
                color: "black"
            }
            Column {
                x: Math.round(68 * home.s)
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width - Math.round(200 * home.s)
                Label {
                    s: home.s
                    size: 28
                    font.bold: true
                    text: home.d && home.d.upgrade ? "Talos " + home.d.upgrade.to + " disponible pour " + home.d.upgrade.machines + " machines" : ""
                }
                Label {
                    s: home.s
                    size: 22
                    width: parent.width
                    text: home.d && home.d.upgrade && home.d.upgrade.skipped.length > 0
                        ? home.d.upgrade.skipped.join(", ") + " ignorée, hors service" : "toutes les machines"
                }
            }
            Label {
                anchors.right: parent.right
                anchors.rightMargin: Math.round(24 * home.s)
                anchors.verticalCenter: parent.verticalCenter
                s: home.s
                size: 24
                font.bold: true
                text: "Plan ›"
            }
            TapArea {
                anchors.fill: parent
                onTapped: home.app.open("Upgrade", {})
            }
        }

        Item {
            visible: home.d !== null
            width: parent.width
            height: Math.round(52 * home.s)

            Label {
                anchors.bottom: parent.bottom
                anchors.bottomMargin: Math.round(8 * home.s)
                s: home.s
                size: 28
                font.bold: true
                text: "Dernière heure"
            }
            Label {
                anchors.right: parent.right
                anchors.bottom: parent.bottom
                anchors.bottomMargin: Math.round(8 * home.s)
                s: home.s
                size: 24
                font.bold: true
                text: "Tous les events ›"
                TapArea {
                    anchors.fill: parent
                    anchors.margins: -Math.round(16 * home.s)
                    onTapped: home.app.open("Events", { warnings: true })
                }
            }
            Rectangle {
                anchors.bottom: parent.bottom
                width: parent.width
                height: Math.max(2, Math.round(2 * home.s))
                color: "black"
            }
        }

        Label {
            visible: home.d !== null && home.d.recent.length === 0
            s: home.s
            size: 24
            color: "#444444"
            text: "Aucun warning ni alerte dans la dernière heure."
        }

        Repeater {
            model: home.d ? home.d.recent : []

            EventRow {
                required property var modelData
                width: page.width - 2 * page.margin
                s: home.s
                compact: true
                item: modelData
                onClicked: home.app.openRef(modelData)
            }
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: home.s
        canBack: false
        canPageUp: page.canUp
        canPageDown: page.canDown
        onCloseRequested: home.app.close()
        onPageUp: page.pageUp()
        onPageDown: page.pageDown()

        RailButton {
            objectName: "homeSearch"
            s: home.s
            text: "Chercher"
            selected: true
            height: Math.round(120 * home.s)
            onClicked: home.app.open("Search", {})
        }
        RailButton {
            s: home.s
            text: "Events"
            onClicked: home.app.open("Events", { warnings: true })
        }
        RailButton {
            s: home.s
            text: "Sites"
            talos: true
            onClicked: home.app.open("Sites", {})
        }
        RailButton {
            s: home.s
            text: "etcd"
            talos: true
            onClicked: home.app.open("Etcd", {})
        }
        RailButton {
            s: home.s
            caption: "Actualiser"
            value: home.d ? home.d.at : "…"
            onClicked: home.app.load(true)
        }
    }
}
