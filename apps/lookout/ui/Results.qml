pragma ComponentBehavior: Bound
import QtQuick 2.15

// Results of a search: the best match with what it connects to, then the
// other matches. Nothing is ever run from here without opening it.
Item {
    id: results

    property var app
    readonly property real s: app ? app.s : 1
    readonly property var d: app ? (app.store[app.key] || null) : null
    readonly property bool busy: app ? !!app.store["busy:" + app.key] : false
    readonly property string failure: app ? (app.store["error:" + app.key] || "") : ""
    readonly property var best: d ? d.best : null
    readonly property bool workload: best !== null && ["deployment", "statefulset", "daemonset", "pod", "job"].indexOf(best.kind) >= 0

    function nextPage() { page.pageDown(); }
    function prevPage() { return page.pageUp(); }
    function scrollBy(distance) { page.scrollBy(distance); }

    Rectangle {
        id: header
        width: parent.width - rail.width
        height: Math.round(116 * results.s)

        Rectangle {
            x: Math.round(32 * results.s)
            anchors.verticalCenter: parent.verticalCenter
            width: parent.width - Math.round(260 * results.s)
            height: Math.round(80 * results.s)
            radius: Math.round(18 * results.s)
            border.color: "black"
            border.width: Math.round(4 * results.s)
            Label {
                x: Math.round(24 * results.s)
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width - Math.round(48 * results.s)
                s: results.s
                mono: true
                size: 32
                elide: Text.ElideLeft
                wrapMode: Text.NoWrap
                text: results.app ? (results.app.params.query || "") : ""
            }
            TapArea {
                anchors.fill: parent
                onTapped: {
                    results.app.query = results.app.params.query;
                    results.app.back();
                }
            }
        }
        Label {
            anchors.right: parent.right
            anchors.rightMargin: Math.round(32 * results.s)
            anchors.verticalCenter: parent.verticalCenter
            s: results.s
            size: 22
            color: "#333333"
            horizontalAlignment: Text.AlignRight
            text: results.d ? results.d.total + " résultats\nlu à " + results.d.at : ""
        }
        Rectangle {
            anchors.bottom: parent.bottom
            width: parent.width
            height: Math.max(2, Math.round(3 * results.s))
            color: "black"
        }
    }

    Page {
        id: page
        anchors.top: header.bottom
        anchors.bottom: parent.bottom
        width: header.width
        s: results.s
        spacing: Math.round(16 * results.s)

        Item { width: 1; height: Math.round(4 * results.s) }

        Status {
            s: results.s
            busy: results.busy
            failure: results.failure
            hasData: results.d !== null
        }

        Label {
            visible: results.d !== null
            width: parent.width
            s: results.s
            size: 22
            color: "#333333"
            text: results.d ? results.d.counts.map(c => c.family + " " + c.n).join(" · ") : ""
        }

        Label {
            visible: results.d !== null && results.d.total === 0
            width: parent.width
            s: results.s
            size: 28
            text: "Rien ne correspond. Les filtres compris : " + (results.d && results.d.tokens.length > 0 ? results.d.tokens.join(" ") : "aucun") + "."
        }

        Rectangle {
            visible: results.best !== null
            width: parent.width
            height: bestColumn.implicitHeight + Math.round(48 * results.s)
            radius: Math.round(28 * results.s)
            border.color: "black"
            border.width: Math.round(6 * results.s)

            Column {
                id: bestColumn
                x: Math.round(24 * results.s)
                y: Math.round(24 * results.s)
                width: parent.width - Math.round(48 * results.s)
                spacing: Math.round(18 * results.s)

                ItemRow {
                    width: parent.width
                    s: results.s
                    item: results.best || ({})
                    match: results.d ? results.d.text : ""
                    onClicked: results.app.openRef(results.best)
                }
                Label {
                    visible: results.best !== null && results.best.neighbors.length > 0
                    s: results.s
                    size: 22
                    color: "#444444"
                    text: "Connecté à"
                }
                Flow {
                    width: parent.width
                    spacing: Math.round(10 * results.s)
                    Repeater {
                        model: results.best ? results.best.neighbors : []
                        Chip {
                            required property var modelData
                            s: results.s
                            label: modelData.label
                            name: modelData.name
                            talos: modelData.talos
                            onClicked: results.app.openRef(modelData)
                        }
                    }
                }
            }
        }

        Repeater {
            model: results.d ? results.d.items.slice(1) : []
            ItemRow {
                required property var modelData
                width: page.width - 2 * page.margin
                s: results.s
                item: modelData
                match: results.d ? results.d.text : ""
                onClicked: results.app.openRef(modelData)
            }
        }

        Label {
            visible: results.d !== null && results.d.total > results.d.items.length
            width: parent.width
            s: results.s
            size: 22
            color: "#444444"
            text: results.d ? "Les " + results.d.items.length + " premiers sur " + results.d.total + ". Ajoute un filtre pour resserrer." : ""
        }

        Repeater {
            model: results.d && results.d.missing ? results.d.missing : []
            Label {
                required property string modelData
                width: page.width - 2 * page.margin
                s: results.s
                size: 22
                color: "#444444"
                text: "Non lu : " + modelData
            }
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: results.s
        canPageUp: page.canUp
        canPageDown: page.canDown
        onCloseRequested: results.app.close()
        onBackRequested: results.app.back()
        onPageUp: page.pageUp()
        onPageDown: page.pageDown()

        RailButton {
            s: results.s
            text: "Stylet"
            onClicked: results.app.open("SearchPen", {})
        }
        RailButton {
            s: results.s
            text: "Clavier"
            onClicked: {
                results.app.query = results.app.params.query;
                results.app.back();
            }
        }
        RailButton {
            s: results.s
            caption: "Actualiser"
            value: results.d ? results.d.at : "…"
            onClicked: results.app.load(true)
        }
        Item { width: 1; height: Math.round(12 * results.s) }
        RailButton {
            s: results.s
            text: "Expliquer"
            enabled: results.workload
            onClicked: results.app.open("Explain", { kind: results.best.kind, ns: results.best.ns, name: results.best.name })
        }
        RailButton {
            s: results.s
            text: "Ouvrir"
            selected: true
            height: Math.round(120 * results.s)
            enabled: results.best !== null
            onClicked: results.app.openRef(results.best)
        }
    }
}
