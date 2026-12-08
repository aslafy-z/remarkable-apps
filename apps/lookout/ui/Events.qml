pragma ComponentBehavior: Bound
import QtQuick 2.15

// Kubernetes events and vmalert alerts, nine a page. New rows never push
// the list: a banner counts them until Actualiser.
Item {
    id: events

    property var app
    readonly property real s: app ? app.s : 1
    readonly property var d: app ? (app.store[app.key] || null) : null
    readonly property bool busy: app ? !!app.store["busy:" + app.key] : false
    readonly property string failure: app ? (app.store["error:" + app.key] || "") : ""
    readonly property var p: app ? app.params : ({})
    readonly property int pageIndex: d ? d.page : 0

    function nextPage() {
        if (d && pageIndex < d.pages - 1)
            app.update({ page: pageIndex + 1 });
    }
    function prevPage() {
        if (d && pageIndex > 0) {
            app.update({ page: pageIndex - 1 });
            return true;
        }
        return false;
    }

    Header {
        id: header
        width: parent.width - rail.width
        s: events.s
        caption: (events.p.ns ? "namespace " + events.p.ns : "tous namespaces") + (events.d ? " · " + events.d.retention : "")
        title: "Events"
        meta: events.d ? "page " + (events.pageIndex + 1) + "/" + events.d.pages + "\nlu à " + events.d.at : ""
    }

    Column {
        anchors.top: header.bottom
        anchors.topMargin: Math.round(16 * events.s)
        x: Math.round(32 * events.s)
        width: header.width - Math.round(64 * events.s)
        spacing: Math.round(8 * events.s)

        Status {
            s: events.s
            busy: events.busy
            failure: events.failure
            hasData: events.d !== null
        }

        Rectangle {
            visible: events.d !== null && events.d.newer > 0
            width: parent.width
            height: Math.round(72 * events.s)
            radius: Math.round(18 * events.s)
            border.color: "black"
            border.width: Math.round(4 * events.s)
            Label {
                x: Math.round(24 * events.s)
                anchors.verticalCenter: parent.verticalCenter
                s: events.s
                size: 24
                text: events.d ? events.d.newer + " nouveaux depuis " + events.d.at + ", pas encore affichés" : ""
            }
            Label {
                anchors.right: parent.right
                anchors.rightMargin: Math.round(24 * events.s)
                anchors.verticalCenter: parent.verticalCenter
                s: events.s
                size: 24
                font.bold: true
                text: "Actualiser ›"
            }
            TapArea {
                anchors.fill: parent
                onTapped: events.app.update({ page: 0 })
            }
        }

        Label {
            visible: events.d !== null && events.d.total === 0
            s: events.s
            size: 26
            text: events.p.warnings !== false ? "Aucun warning ni alerte." : "Aucun event."
        }

        Repeater {
            model: events.d ? events.d.items : []
            EventRow {
                required property var modelData
                width: header.width - Math.round(64 * events.s)
                s: events.s
                item: modelData
                onClicked: events.app.openRef(modelData)
            }
        }

        Repeater {
            model: events.d ? events.d.sources.filter(x => x.status !== "ok" && x.status !== "absent") : []
            Label {
                required property var modelData
                width: header.width - Math.round(64 * events.s)
                s: events.s
                size: 22
                text: modelData.name + " " + modelData.status + " : " + modelData.note
            }
        }
    }

    Label {
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Math.round(20 * events.s)
        x: Math.round(32 * events.s)
        s: events.s
        size: 22
        color: "#444444"
        text: "Glisser à gauche : page suivante · la liste ne bouge que sur Actualiser"
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: events.s
        canPageUp: events.pageIndex > 0
        canPageDown: events.d !== null && events.pageIndex < events.d.pages - 1
        onCloseRequested: events.app.close()
        onBackRequested: events.app.back()
        onPageUp: events.prevPage()
        onPageDown: events.nextPage()

        RailButton {
            s: events.s
            caption: "namespace"
            value: events.p.ns ? events.p.ns : "tous"
            enabled: !!events.p.ns
            onClicked: events.app.update({ ns: "", page: 0 })
        }
        RailButton {
            s: events.s
            text: "Regrouper"
            selected: events.p.fold !== false
            onClicked: events.app.update({ fold: events.p.fold === false, page: 0 })
        }
        RailButton {
            s: events.s
            text: "Warnings"
            selected: events.p.warnings !== false
            onClicked: events.app.update({ warnings: events.p.warnings === false, page: 0 })
        }
        Item { width: 1; height: Math.round(12 * events.s) }
        RailButton {
            s: events.s
            caption: "Actualiser"
            value: events.d && events.d.newer > 0 ? "+" + events.d.newer : (events.d ? events.d.at : "…")
            selected: events.d !== null && events.d.newer > 0
            onClicked: {
                events.app.update({ page: 0 });
                events.app.load(true);
            }
        }
    }
}
