pragma ComponentBehavior: Bound
import QtQuick 2.15

// The rolling Talos upgrade as the lab runs it, laid out with the checks
// that can be read beforehand. The tablet only shows the plan.
Item {
    id: upgrade

    property var app
    readonly property real s: app ? app.s : 1
    readonly property var d: app ? (app.store[app.key] || null) : null
    readonly property bool busy: app ? !!app.store["busy:" + app.key] : false
    readonly property string failure: app ? (app.store["error:" + app.key] || "") : ""

    function nextPage() { page.pageDown(); }
    function prevPage() { return page.pageUp(); }
    function scrollBy(distance) { page.scrollBy(distance); }

    Header {
        id: header
        width: parent.width - rail.width
        s: upgrade.s
        talos: true
        caption: "UPGRADE TALOS · plan, une machine à la fois"
        title: upgrade.d ? upgrade.d.from + " → " + upgrade.d.to : "Upgrade Talos"
        meta: upgrade.d ? "lu à " + upgrade.d.at : ""
    }

    Page {
        id: page
        anchors.top: header.bottom
        anchors.bottom: parent.bottom
        width: header.width
        s: upgrade.s
        spacing: Math.round(22 * upgrade.s)

        Item { width: 1; height: Math.round(2 * upgrade.s) }

        Status {
            s: upgrade.s
            busy: upgrade.busy
            failure: upgrade.failure
            hasData: upgrade.d !== null
        }

        Label {
            visible: upgrade.d !== null && upgrade.d.warning !== ""
            width: parent.width
            s: upgrade.s
            size: 28
            font.bold: true
            text: upgrade.d ? upgrade.d.warning : ""
        }

        Label {
            visible: upgrade.d !== null
            s: upgrade.s
            size: 26
            font.bold: true
            text: "Vérifié maintenant"
        }
        Repeater {
            model: upgrade.d ? upgrade.d.checks : []
            Row {
                required property var modelData
                width: page.width - 2 * page.margin
                spacing: Math.round(16 * upgrade.s)
                ShapeIcon { y: Math.round(6 * upgrade.s); shape: parent.modelData.shape; s: upgrade.s * 0.9 }
                Label { width: parent.width - Math.round(50 * upgrade.s); s: upgrade.s; size: 24; text: parent.modelData.label }
            }
        }

        Label {
            visible: upgrade.d !== null
            s: upgrade.s
            size: 26
            font.bold: true
            text: "Ordre : workers d'abord, control plane en dernier"
        }
        Repeater {
            model: upgrade.d ? upgrade.d.machines : []
            Rectangle {
                id: m
                required property var modelData
                required property int index
                width: page.width - 2 * page.margin
                height: Math.round(104 * upgrade.s)
                radius: Math.round(20 * upgrade.s)
                border.color: "black"
                border.width: modelData.role === "control plane" ? Math.round(5 * upgrade.s) : Math.max(2, Math.round(2 * upgrade.s))
                opacity: modelData.skip ? 0.5 : 1
                Row {
                    x: Math.round(24 * upgrade.s)
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: Math.round(18 * upgrade.s)
                    Label { anchors.verticalCenter: parent.verticalCenter; s: upgrade.s; size: 28; font.bold: true; text: m.modelData.skip ? "–" : String(m.index + 1) }
                    ShapeIcon { anchors.verticalCenter: parent.verticalCenter; shape: m.modelData.shape; s: upgrade.s * 0.9 }
                    Column {
                        anchors.verticalCenter: parent.verticalCenter
                        Label { s: upgrade.s; mono: true; size: 28; font.bold: true; text: m.modelData.name }
                        Label {
                            width: page.width - 2 * page.margin - Math.round(160 * upgrade.s)
                            s: upgrade.s
                            size: 22
                            text: [m.modelData.role, m.modelData.zone, m.modelData.arch, "Talos " + m.modelData.version, m.modelData.note].filter(x => x !== "").join(" · ")
                        }
                    }
                }
            }
        }

        Rectangle {
            visible: upgrade.d !== null
            width: parent.width
            height: whyText.implicitHeight + Math.round(28 * upgrade.s)
            radius: Math.round(18 * upgrade.s)
            color: "#ebebeb"
            Label {
                id: whyText
                x: Math.round(20 * upgrade.s)
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width - Math.round(40 * upgrade.s)
                s: upgrade.s
                size: 24
                text: upgrade.d ? upgrade.d.why : ""
            }
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: upgrade.s
        canPageUp: page.canUp
        canPageDown: page.canDown
        onCloseRequested: upgrade.app.close()
        onBackRequested: upgrade.app.back()
        onPageUp: page.pageUp()
        onPageDown: page.pageDown()

        RailButton { s: upgrade.s; caption: "os:operator"; value: "Lancer"; enabled: false }
        RailButton { s: upgrade.s; text: "Sites"; talos: true; onClicked: upgrade.app.open("Sites", {}) }
        RailButton {
            s: upgrade.s
            caption: "Actualiser"
            value: upgrade.d ? upgrade.d.at : "…"
            selected: true
            onClicked: upgrade.app.load(true)
        }
    }
}
