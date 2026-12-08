pragma ComponentBehavior: Bound
import QtQuick 2.15

// A Talos machine read through the Talos API with the os:reader role:
// versions, extensions, services, disks.
Item {
    id: machine

    property var app
    readonly property real s: app ? app.s : 1
    readonly property var d: app ? (app.store[app.key] || null) : null
    readonly property bool busy: app ? !!app.store["busy:" + app.key] : false
    readonly property string failure: app ? (app.store["error:" + app.key] || "") : ""
    readonly property var p: app ? app.params : ({})

    function nextPage() { page.pageDown(); }
    function prevPage() { return page.pageUp(); }
    function scrollBy(distance) { page.scrollBy(distance); }

    function ask(action) {
        app.askConfirm({
            action: action, kind: "node", ns: "", name: p.name,
            title: action === "cordon" ? "Cordon de cette machine ?" : "Uncordon de cette machine ?",
            lines: [action === "cordon" ? "Plus aucun nouveau pod n'y sera placé ; ceux en place restent." : "Les nouveaux pods pourront de nouveau y être placés.",
                    "Passe par l'API Kubernetes, pas par Talos."]
        });
    }

    Header {
        id: header
        width: parent.width - rail.width
        s: machine.s
        talos: true
        caption: machine.d ? "MACHINE TALOS · " + machine.d.role + " · site " + machine.d.zone : "MACHINE TALOS"
        title: machine.p.name || ""
        mono: true
        meta: machine.d ? (machine.d.uptime ? "up " + machine.d.uptime + " · " : "") + machine.d.ip + "\nlu à " + machine.d.at : ""
    }

    Page {
        id: page
        anchors.top: header.bottom
        anchors.bottom: parent.bottom
        width: header.width
        s: machine.s
        spacing: Math.round(24 * machine.s)

        Item { width: 1; height: Math.round(2 * machine.s) }

        Status {
            s: machine.s
            busy: machine.busy
            failure: machine.failure
            hasData: machine.d !== null
        }

        Row {
            visible: machine.d !== null
            width: parent.width
            spacing: Math.round(12 * machine.s)
            Tile {
                s: machine.s
                width: (parent.width - 2 * parent.spacing) / 3
                big: machine.d ? String(machine.d.pods) : ""
                small: "pods"
                onClicked: machine.app.search("kind:pod on:" + machine.p.name)
            }
            Tile {
                s: machine.s
                width: (parent.width - 2 * parent.spacing) / 3
                talos: true
                big: machine.d ? machine.d.talos : ""
                small: "Talos · " + (machine.d ? machine.d.arch : "")
            }
            Tile {
                s: machine.s
                width: (parent.width - 2 * parent.spacing) / 3
                big: machine.d ? machine.d.kubernetes : ""
                small: "Kubernetes"
                onClicked: machine.app.open("ObjectView", { kind: "node", ns: "", name: machine.p.name })
            }
        }

        Grid {
            visible: machine.d !== null
            columns: 2
            columnSpacing: Math.round(20 * machine.s)
            rowSpacing: Math.round(10 * machine.s)
            Label { s: machine.s; size: 24; color: "#444444"; text: "Extensions" }
            Label { width: page.width - 2 * page.margin - Math.round(240 * machine.s); s: machine.s; mono: true; size: 24; text: machine.d && machine.d.extensions.length > 0 ? machine.d.extensions.join(" · ") : "aucune" }
            Label { s: machine.s; size: 24; color: "#444444"; text: "Secure Boot" }
            Label { s: machine.s; size: 24; text: machine.d && machine.d.secureBoot ? machine.d.secureBoot : "non lu" }
            Label { s: machine.s; size: 24; color: "#444444"; text: "Planification" }
            Label { s: machine.s; size: 24; text: machine.d && machine.d.cordoned ? "cordon : aucun nouveau pod" : "reçoit des pods" }
        }

        Label {
            visible: machine.d !== null && machine.d.services.length > 0
            s: machine.s
            size: 26
            font.bold: true
            text: "Services Talos"
        }
        Grid {
            visible: machine.d !== null && machine.d.services.length > 0
            columns: 3
            spacing: Math.round(12 * machine.s)
            Repeater {
                model: machine.d ? machine.d.services : []
                Rectangle {
                    required property var modelData
                    width: (page.width - 2 * page.margin - Math.round(24 * machine.s)) / 3
                    height: Math.round(64 * machine.s)
                    radius: Math.round(14 * machine.s)
                    border.color: "black"
                    border.width: modelData.shape === "healthy" ? Math.max(2, Math.round(2 * machine.s)) : Math.round(5 * machine.s)
                    Row {
                        x: Math.round(16 * machine.s)
                        anchors.verticalCenter: parent.verticalCenter
                        spacing: Math.round(12 * machine.s)
                        ShapeIcon { anchors.verticalCenter: parent.verticalCenter; shape: parent.parent.modelData.shape; s: machine.s * 0.8 }
                        Label { s: machine.s; mono: true; size: 22; wrapMode: Text.NoWrap; text: parent.parent.modelData.name }
                    }
                }
            }
        }

        Label {
            visible: machine.d !== null && machine.d.disks.length > 0
            s: machine.s
            size: 26
            font.bold: true
            text: "Disques"
        }
        Repeater {
            model: machine.d ? machine.d.disks : []
            Rectangle {
                id: disk
                required property var modelData
                width: page.width - 2 * page.margin
                height: diskColumn.implicitHeight + Math.round(24 * machine.s)
                radius: Math.round(18 * machine.s)
                border.color: "black"
                border.width: Math.max(2, Math.round(2 * machine.s))
                Column {
                    id: diskColumn
                    x: Math.round(24 * machine.s)
                    anchors.verticalCenter: parent.verticalCenter
                    width: parent.width - Math.round(48 * machine.s)
                    spacing: Math.round(8 * machine.s)
                    Row {
                        width: parent.width
                        spacing: Math.round(14 * machine.s)
                        ShapeIcon { anchors.verticalCenter: parent.verticalCenter; shape: disk.modelData.shape; s: machine.s * 0.8 }
                        Label { s: machine.s; mono: true; size: 24; font.bold: true; text: disk.modelData.name }
                        Label { width: parent.width - Math.round(420 * machine.s); s: machine.s; size: 24; elide: Text.ElideRight; wrapMode: Text.NoWrap; text: disk.modelData.role }
                        Label { s: machine.s; size: 24; font.bold: disk.modelData.used >= 85; text: disk.modelData.size + (disk.modelData.used >= 0 ? " · " + disk.modelData.used + " %" : "") }
                    }
                    Rectangle {
                        visible: disk.modelData.used >= 0
                        width: parent.width
                        height: Math.round(16 * machine.s)
                        radius: Math.round(4 * machine.s)
                        border.color: "black"
                        border.width: Math.max(2, Math.round(2 * machine.s))
                        Rectangle { width: parent.width * Math.max(0, disk.modelData.used) / 100; height: parent.height; color: "black" }
                    }
                    Label { s: machine.s; size: 20; color: "#444444"; text: disk.modelData.health }
                }
            }
        }
        Label {
            visible: machine.d !== null && machine.d.disks.length > 0
            width: parent.width
            s: machine.s
            size: 22
            color: "#333333"
            text: "Talos 1.14 n'expose pas SMART : la santé s'affichera quand Talos aura une ressource de santé disque."
        }

        Repeater {
            model: machine.d ? machine.d.unreadable : []
            Label {
                required property string modelData
                width: page.width - 2 * page.margin
                s: machine.s
                size: 22
                text: "Non lu : " + modelData
            }
        }

        Rectangle {
            visible: machine.d !== null
            width: parent.width
            height: roleText.implicitHeight + Math.round(24 * machine.s)
            radius: Math.round(18 * machine.s)
            color: "#ebebeb"
            Label {
                id: roleText
                x: Math.round(20 * machine.s)
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width - Math.round(40 * machine.s)
                s: machine.s
                size: 22
                text: "talosconfig de la tablette : rôle os:reader. Reboot et upgrade demandent os:operator. Cordon passe par l'API Kubernetes."
            }
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: machine.s
        canPageUp: page.canUp
        canPageDown: page.canDown
        onCloseRequested: machine.app.close()
        onBackRequested: machine.app.back()
        onPageUp: page.pageUp()
        onPageDown: page.pageDown()

        RailButton {
            s: machine.s
            caption: "os:operator"
            value: "Reboot"
            enabled: false
        }
        RailButton {
            s: machine.s
            text: machine.d && machine.d.cordoned ? "Uncordon" : "Cordon"
            write: true
            target: machine.p.name || ""
            enabled: machine.d !== null
            onHinted: machine.app.say("Maintiens " + text + " pour " + machine.p.name + ".")
            onHeld: machine.ask(machine.d.cordoned ? "uncordon" : "cordon")
        }
        Item { width: 1; height: Math.round(12 * machine.s) }
        RailButton {
            s: machine.s
            caption: "Actualiser"
            value: machine.d ? machine.d.at : "…"
            onClicked: machine.app.load(true)
        }
        RailButton {
            s: machine.s
            text: "Problèmes"
            onClicked: machine.app.search("on:" + machine.p.name + " is:unhealthy")
        }
        RailButton {
            s: machine.s
            caption: "Pods"
            value: machine.d ? String(machine.d.pods) : "…"
            selected: true
            onClicked: machine.app.search("kind:pod on:" + machine.p.name)
        }
    }
}
