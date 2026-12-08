pragma ComponentBehavior: Bound
import QtQuick 2.15

// etcd of the control plane, read through the Talos API.
Item {
    id: etcd

    property var app
    readonly property real s: app ? app.s : 1
    readonly property var d: app ? (app.store[app.key] || null) : null
    readonly property bool busy: app ? !!app.store["busy:" + app.key] : false
    readonly property string failure: app ? (app.store["error:" + app.key] || "") : ""

    Header {
        id: header
        width: parent.width - rail.width
        s: etcd.s
        talos: true
        caption: etcd.d ? "ETCD · control plane · v" + etcd.d.version : "ETCD"
        title: etcd.d ? "Quorum " + etcd.d.healthy + " sur " + etcd.d.members.length : "etcd"
        meta: etcd.d ? "lu à " + etcd.d.at : ""
    }

    Column {
        anchors.top: header.bottom
        anchors.topMargin: Math.round(28 * etcd.s)
        x: Math.round(32 * etcd.s)
        width: header.width - Math.round(64 * etcd.s)
        spacing: Math.round(28 * etcd.s)

        Status {
            s: etcd.s
            busy: etcd.busy
            failure: etcd.failure
            hasData: etcd.d !== null
        }

        Row {
            visible: etcd.d !== null
            anchors.horizontalCenter: parent.horizontalCenter
            spacing: Math.round(56 * etcd.s)

            Repeater {
                model: etcd.d ? etcd.d.members : []
                Rectangle {
                    required property var modelData
                    width: Math.round(240 * etcd.s)
                    height: width
                    radius: width / 2
                    border.color: "black"
                    border.width: Math.round(6 * etcd.s)
                    clip: true
                    Hatch { anchors.fill: parent; anchors.margins: parent.border.width; radius: width / 2; spacing: Math.round(10 * etcd.s); line: Math.max(1, Math.round(2 * etcd.s)) }
                    Column {
                        anchors.centerIn: parent
                        Label { anchors.horizontalCenter: parent.horizontalCenter; s: etcd.s; mono: true; size: 30; font.bold: true; text: parent.parent.modelData.name; Rectangle { anchors.fill: parent; z: -1; color: "white" } }
                        Label { anchors.horizontalCenter: parent.horizontalCenter; s: etcd.s; size: 22; text: parent.parent.modelData.leader ? "leader" : (parent.parent.modelData.learner ? "learner" : "membre"); Rectangle { anchors.fill: parent; z: -1; color: "white" } }
                    }
                    TapArea { anchors.fill: parent; onTapped: etcd.app.open("Machine", { name: parent.modelData.name }) }
                }
            }
            Repeater {
                model: etcd.d ? Math.max(0, 3 - etcd.d.members.length) : 0
                Item {
                    width: Math.round(168 * etcd.s)
                    height: Math.round(240 * etcd.s)
                    Rectangle {
                        anchors.centerIn: parent
                        width: parent.width
                        height: width
                        radius: width / 2
                        color: "white"
                        border.color: "#777777"
                        border.width: Math.round(4 * etcd.s)
                        Label { anchors.centerIn: parent; s: etcd.s; size: 22; color: "#444444"; horizontalAlignment: Text.AlignHCenter; text: "aucun\nmembre" }
                    }
                }
            }
        }

        Rectangle {
            visible: etcd.d !== null && etcd.d.warning !== ""
            width: parent.width
            height: warnRow.implicitHeight + Math.round(32 * etcd.s)
            radius: Math.round(20 * etcd.s)
            border.color: "black"
            border.width: Math.round(4 * etcd.s)
            Row {
                id: warnRow
                x: Math.round(24 * etcd.s)
                anchors.verticalCenter: parent.verticalCenter
                spacing: Math.round(16 * etcd.s)
                ShapeIcon { y: Math.round(6 * etcd.s); shape: "degraded"; s: etcd.s }
                Label { width: header.width - Math.round(160 * etcd.s); s: etcd.s; size: 26; text: etcd.d ? etcd.d.warning + (etcd.d.alarms.length === 0 ? " Pas d'alarme etcd." : "") : "" }
            }
        }

        Repeater {
            model: etcd.d ? etcd.d.alarms : []
            Label {
                required property string modelData
                s: etcd.s
                size: 26
                font.bold: true
                text: "Alarme : " + modelData
            }
        }

        Label {
            visible: etcd.d !== null
            s: etcd.s
            size: 26
            font.bold: true
            text: "Base"
        }
        Row {
            visible: etcd.d !== null
            width: parent.width
            Label { width: parent.width / 2; s: etcd.s; size: 24; text: etcd.d ? etcd.d.dbSize + " sur un quota de " + etcd.d.quota : "" }
            Label { width: parent.width / 2; s: etcd.s; size: 24; horizontalAlignment: Text.AlignRight; text: etcd.d ? etcd.d.reclaimable + " récupérables par defrag" : "" }
        }
        Rectangle {
            visible: etcd.d !== null
            width: parent.width
            height: Math.round(24 * etcd.s)
            radius: Math.round(6 * etcd.s)
            border.color: "black"
            border.width: Math.max(2, Math.round(2 * etcd.s))
            Rectangle { width: parent.width * (etcd.d ? etcd.d.usedPercent : 0) / 100; height: parent.height; color: "black" }
        }

        Row {
            visible: etcd.d !== null
            width: parent.width
            spacing: Math.round(12 * etcd.s)
            Tile { s: etcd.s; width: (parent.width - 2 * parent.spacing) / 3; big: etcd.d ? String(etcd.d.raftTerm) : ""; small: "raft term" }
            Tile { s: etcd.s; width: (parent.width - 2 * parent.spacing) / 3; big: etcd.d ? (etcd.d.raftIndex / 1e6).toFixed(1) + " M" : ""; small: "raft index" }
            Tile { s: etcd.s; width: (parent.width - 2 * parent.spacing) / 3; big: etcd.d ? etcd.d.dbInUse : ""; small: "utilisés dans la base" }
        }

        Rectangle {
            width: parent.width
            height: noteText.implicitHeight + Math.round(24 * etcd.s)
            radius: Math.round(18 * etcd.s)
            color: "#ebebeb"
            Label {
                id: noteText
                x: Math.round(20 * etcd.s)
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width - Math.round(40 * etcd.s)
                s: etcd.s
                size: 22
                text: "Snapshot et defrag sont des appels Talos protégés : avec os:reader, la tablette ne fait que lire."
            }
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: etcd.s
        onCloseRequested: etcd.app.close()
        onBackRequested: etcd.app.back()

        RailButton { s: etcd.s; caption: "os:operator"; value: "Defrag"; enabled: false }
        RailButton { s: etcd.s; caption: "os:operator"; value: "Snapshot"; enabled: false }
        Item { width: 1; height: Math.round(12 * etcd.s) }
        RailButton {
            s: etcd.s
            text: etcd.d && etcd.d.members.length > 0 ? etcd.d.members[0].name : "machine"
            talos: true
            enabled: etcd.d !== null && etcd.d.members.length > 0
            onClicked: etcd.app.open("Machine", { name: etcd.d.members[0].name })
        }
        RailButton {
            s: etcd.s
            caption: "Actualiser"
            value: etcd.d ? etcd.d.at : "…"
            selected: true
            onClicked: etcd.app.load(true)
        }
    }
}
