pragma ComponentBehavior: Bound
import QtQuick 2.15

// Sites joined by KubeSpan, as the control plane sees its WireGuard peers.
Item {
    id: sites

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
        s: sites.s
        talos: true
        caption: "SITES · maillage KubeSpan"
        title: sites.d ? sites.d.linked + " sites reliés sur " + sites.d.sites.length : "Sites"
        meta: sites.d ? "lu à " + sites.d.at : ""
    }

    Page {
        id: page
        anchors.top: header.bottom
        anchors.bottom: parent.bottom
        width: header.width
        s: sites.s
        spacing: Math.round(4 * sites.s)

        Item { width: 1; height: Math.round(16 * sites.s) }

        Status {
            s: sites.s
            busy: sites.busy
            failure: sites.failure
            hasData: sites.d !== null
        }

        Row {
            visible: sites.d !== null
            spacing: Math.round(40 * sites.s)
            Row {
                spacing: Math.round(12 * sites.s)
                Rectangle { anchors.verticalCenter: parent.verticalCenter; width: Math.round(52 * sites.s); height: Math.round(6 * sites.s); color: "black" }
                Label { s: sites.s; size: 22; text: "WireGuard actif" }
            }
            Row {
                spacing: Math.round(12 * sites.s)
                Row {
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: Math.round(6 * sites.s)
                    Repeater { model: 3; Rectangle { width: Math.round(12 * sites.s); height: Math.round(6 * sites.s); color: "black" } }
                }
                Label { s: sites.s; size: 22; text: "pas de handshake" }
            }
        }

        Label {
            visible: sites.d !== null && sites.d.note !== ""
            width: parent.width
            s: sites.s
            size: 24
            font.bold: true
            text: sites.d ? sites.d.note : ""
        }

        Repeater {
            model: sites.d ? sites.d.sites : []
            Item {
                id: site
                required property var modelData
                width: page.width - 2 * page.margin
                height: siteColumn.implicitHeight + Math.round(36 * sites.s)

                Column {
                    x: Math.round(24 * sites.s)
                    y: Math.round(12 * sites.s)
                    height: parent.height - Math.round(24 * sites.s)
                    spacing: Math.round(8 * sites.s)
                    visible: !site.modelData.linked
                    Repeater {
                        model: Math.floor(parent.height / Math.round(20 * sites.s))
                        Rectangle { width: Math.round(6 * sites.s); height: Math.round(12 * sites.s); color: "black" }
                    }
                }
                Rectangle {
                    visible: site.modelData.linked
                    x: Math.round(24 * sites.s)
                    y: Math.round(12 * sites.s)
                    width: Math.round(6 * sites.s)
                    height: parent.height - Math.round(24 * sites.s)
                    color: "black"
                }

                Column {
                    id: siteColumn
                    x: Math.round(76 * sites.s)
                    y: Math.round(18 * sites.s)
                    width: parent.width - Math.round(76 * sites.s)
                    spacing: Math.round(10 * sites.s)

                    Label {
                        width: parent.width
                        s: sites.s
                        size: 28
                        font.bold: true
                        text: site.modelData.zone + (site.modelData.region ? "  ·  " + site.modelData.region : "")
                    }
                    Flow {
                        width: parent.width
                        spacing: Math.round(12 * sites.s)
                        Repeater {
                            model: site.modelData.machines
                            Chip {
                                required property var modelData
                                s: sites.s
                                talos: true
                                strong: modelData.state === "point de vue"
                                shape: modelData.shape
                                name: modelData.name
                                onClicked: sites.app.open("Machine", { name: modelData.name })
                            }
                        }
                    }
                    Repeater {
                        model: site.modelData.machines
                        Label {
                            required property var modelData
                            width: siteColumn.width
                            s: sites.s
                            size: 22
                            text: {
                                const m = modelData;
                                if (m.state === "point de vue")
                                    return m.name + " : control plane, endpoint " + m.endpoint + ", point de vue de cette page";
                                if (m.outOfService)
                                    return m.name + " : pas de handshake, machine en taint out-of-service, attendu";
                                const parts = [m.name + " : WireGuard " + m.state];
                                if (m.handshake)
                                    parts.push("handshake il y a " + m.handshake);
                                if (m.received)
                                    parts.push(m.received + " reçus");
                                return parts.join(" · ");
                            }
                        }
                    }
                }

                Rectangle {
                    anchors.bottom: parent.bottom
                    width: parent.width
                    height: Math.max(1, Math.round(2 * sites.s))
                    color: "#cccccc"
                }
            }
        }

        Label {
            visible: sites.d !== null
            width: parent.width
            topPadding: Math.round(20 * sites.s)
            s: sites.s
            size: 22
            color: "#333333"
            text: sites.d ? "Lu dans le statut des peers KubeSpan de Talos, vu depuis " + sites.d.from + "." : ""
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: sites.s
        canPageUp: page.canUp
        canPageDown: page.canDown
        onCloseRequested: sites.app.close()
        onBackRequested: sites.app.back()
        onPageUp: page.pageUp()
        onPageDown: page.pageDown()

        RailButton { s: sites.s; text: "Upgrade"; talos: true; onClicked: sites.app.open("Upgrade", {}) }
        RailButton { s: sites.s; text: "etcd"; talos: true; onClicked: sites.app.open("Etcd", {}) }
        RailButton {
            s: sites.s
            caption: "Actualiser"
            value: sites.d ? sites.d.at : "…"
            selected: true
            onClicked: sites.app.load(true)
        }
    }
}
