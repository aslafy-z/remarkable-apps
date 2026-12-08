pragma ComponentBehavior: Bound
import QtQuick 2.15

// Claude explains an object from the evidence the backend gathered. Read
// only: the screen lists what was sent, and the ways out are suggestions.
Item {
    id: explain

    property var app
    readonly property real s: app ? app.s : 1
    readonly property var d: app ? (app.store[app.key] || null) : null
    readonly property bool busy: app ? !!app.store["busy:" + app.key] : false
    readonly property string failure: app ? (app.store["error:" + app.key] || "") : ""
    readonly property var p: app ? app.params : ({})

    function nextPage() { page.pageDown(); }
    function prevPage() { return page.pageUp(); }
    function scrollBy(distance) { page.scrollBy(distance); }

    Header {
        id: header
        width: parent.width - rail.width
        s: explain.s
        caption: "EXPLIQUER · lecture seule"
        title: explain.d ? explain.d.title : "Claude lit les preuves…"
        meta: (explain.p.name || "") + "\n" + (explain.p.ns || "")
    }

    Page {
        id: page
        anchors.top: header.bottom
        anchors.bottom: parent.bottom
        width: header.width
        s: explain.s
        spacing: Math.round(24 * explain.s)

        Item { width: 1; height: Math.round(2 * explain.s) }

        Status {
            s: explain.s
            busy: explain.busy
            failure: explain.failure
            hasData: explain.d !== null
            text: explain.failure !== "" ? explain.failure : "Claude lit les logs, les events et les révisions. Compte 10 à 30 secondes."
        }

        Label {
            visible: explain.d !== null
            s: explain.s
            size: 22
            font.bold: true
            text: "Envoyé à Claude"
        }
        Flow {
            visible: explain.d !== null
            width: parent.width
            spacing: Math.round(10 * explain.s)
            Repeater {
                model: explain.d ? explain.d.sent : []
                Chip {
                    required property var modelData
                    s: explain.s * 0.9
                    talos: !!modelData.talos
                    label: "+"
                    name: modelData.label
                }
            }
        }
        Label {
            visible: explain.d !== null
            width: parent.width
            s: explain.s
            size: 22
            color: "#444444"
            text: explain.d ? explain.d.never : ""
        }

        Label {
            visible: explain.d !== null
            width: parent.width
            s: explain.s
            size: 30
            lineHeight: 1.15
            text: explain.d ? explain.d.answer : ""
        }

        Rectangle {
            visible: explain.d !== null && explain.d.evidence.length > 0
            width: parent.width
            height: evidenceColumn.implicitHeight + Math.round(24 * explain.s)
            radius: Math.round(18 * explain.s)
            color: "#ebebeb"
            Column {
                id: evidenceColumn
                x: Math.round(20 * explain.s)
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width - Math.round(40 * explain.s)
                spacing: Math.round(6 * explain.s)
                Repeater {
                    model: explain.d ? explain.d.evidence : []
                    Label {
                        required property string modelData
                        width: evidenceColumn.width
                        s: explain.s
                        mono: true
                        size: 22
                        wrapMode: Text.WrapAnywhere
                        text: modelData
                    }
                }
            }
        }

        Label {
            visible: explain.d !== null && explain.d.confidence !== ""
            width: parent.width
            s: explain.s
            size: 24
            textFormat: Text.StyledText
            text: explain.d ? "<b>Confiance " + explain.d.confidence + " :</b> " + explain.d.confidenceWhy : ""
        }

        Label {
            visible: explain.d !== null && explain.d.ways.length > 0
            s: explain.s
            size: 26
            font.bold: true
            text: "Pistes"
        }
        Repeater {
            model: explain.d ? explain.d.ways : []
            Row {
                required property var modelData
                required property int index
                width: page.width - 2 * page.margin
                spacing: Math.round(18 * explain.s)
                Label { s: explain.s; size: 26; font.bold: true; text: String(parent.index + 1) }
                Column {
                    width: parent.width - Math.round(60 * explain.s)
                    Label { width: parent.width; s: explain.s; size: 26; font.bold: true; text: parent.parent.modelData.title }
                    Label { width: parent.width; s: explain.s; size: 24; text: parent.parent.modelData.detail }
                }
            }
        }

        Rectangle {
            visible: explain.d !== null
            width: parent.width
            height: Math.max(2, Math.round(2 * explain.s))
            color: "black"
        }
        Label {
            visible: explain.d !== null
            width: parent.width
            s: explain.s
            size: 22
            color: "#333333"
            text: explain.d ? explain.d.model + " · effort low · clé partagée des apps de la tablette · " + explain.d.cost + ". Claude lit, il ne modifie jamais le cluster. Il peut se tromper : vérifie les preuves." : ""
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: explain.s
        canPageUp: page.canUp
        canPageDown: page.canDown
        onCloseRequested: explain.app.close()
        onBackRequested: explain.app.back()
        onPageUp: page.pageUp()
        onPageDown: page.pageDown()

        RailButton {
            s: explain.s
            text: "Relancer"
            enabled: !explain.busy
            onClicked: explain.app.load(true)
        }
        RailButton {
            s: explain.s
            text: "Objet"
            onClicked: explain.app.open("ObjectView", { kind: explain.p.kind, ns: explain.p.ns, name: explain.p.name })
        }
    }
}
