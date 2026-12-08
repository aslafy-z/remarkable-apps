pragma ComponentBehavior: Bound
import QtQuick 2.15

// A container log, forty lines a page, the newest page first. Following
// reloads the end every 15 s but redraws only once a full page has come.
Item {
    id: logs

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
        s: logs.s
        caption: "LOGS · " + (logs.p.container || "") + " · " + (logs.p.previous ? "exécution précédente" : "exécution actuelle")
        title: logs.p.pod || ""
        mono: true
        meta: logs.d ? "page " + (logs.pageIndex + 1) + "/" + logs.d.pages + "\nlu à " + logs.d.at : ""
    }

    Column {
        anchors.top: header.bottom
        anchors.topMargin: Math.round(16 * logs.s)
        x: Math.round(32 * logs.s)
        width: header.width - Math.round(64 * logs.s)
        spacing: Math.round(14 * logs.s)

        Status {
            s: logs.s
            busy: logs.busy
            failure: logs.failure
            hasData: logs.d !== null
        }

        Row {
            visible: logs.d !== null
            spacing: Math.round(14 * logs.s)
            Rectangle {
                width: errText.implicitWidth + Math.round(24 * logs.s)
                height: Math.round(40 * logs.s)
                radius: Math.round(10 * logs.s)
                border.width: Math.round(4 * logs.s)
                Label { id: errText; anchors.centerIn: parent; s: logs.s; size: 22; font.bold: true; wrapMode: Text.NoWrap; text: logs.d ? logs.d.errors + " erreurs" : "" }
            }
            Rectangle {
                width: warnText.implicitWidth + Math.round(24 * logs.s)
                height: Math.round(40 * logs.s)
                radius: Math.round(10 * logs.s)
                border.width: Math.max(2, Math.round(2 * logs.s))
                Label { id: warnText; anchors.centerIn: parent; s: logs.s; size: 22; wrapMode: Text.NoWrap; text: logs.d ? logs.d.warnings + " warnings" : "" }
            }
            Label {
                anchors.verticalCenter: parent.verticalCenter
                s: logs.s
                size: 22
                color: "#333333"
                text: logs.d ? logs.d.total + " lignes lues" + (logs.d.pending ? " · " + logs.d.pending + " nouvelles en attente" : "") : ""
            }
        }

        Rectangle {
            width: parent.width
            height: Math.max(2, Math.round(2 * logs.s))
            color: "black"
        }

        Repeater {
            model: logs.d ? logs.d.lines : []
            Rectangle {
                id: line
                required property var modelData
                width: header.width - Math.round(64 * logs.s)
                height: lineText.implicitHeight + Math.round(6 * logs.s)
                radius: Math.round(6 * logs.s)
                color: modelData.level === "error" ? "black" : "white"
                border.color: "black"
                border.width: modelData.level === "warn" ? Math.max(2, Math.round(3 * logs.s)) : 0
                Row {
                    x: Math.round(8 * logs.s)
                    y: Math.round(3 * logs.s)
                    spacing: Math.round(14 * logs.s)
                    Label {
                        s: logs.s
                        mono: true
                        size: 20
                        color: line.modelData.level === "error" ? "white" : "#555555"
                        wrapMode: Text.NoWrap
                        text: line.modelData.t
                    }
                    Label {
                        id: lineText
                        width: line.width - Math.round(150 * logs.s)
                        s: logs.s
                        mono: true
                        size: 20
                        font.bold: line.modelData.level !== ""
                        color: line.modelData.level === "error" ? "white" : "black"
                        wrapMode: Text.WrapAnywhere
                        maximumLineCount: 3
                        elide: Text.ElideRight
                        text: line.modelData.text
                    }
                }
            }
        }

        Rectangle {
            width: parent.width
            height: Math.max(2, Math.round(2 * logs.s))
            color: "black"
        }

        Label {
            visible: logs.d !== null && logs.d.note !== ""
            width: parent.width
            s: logs.s
            size: 24
            text: logs.d ? logs.d.note : ""
        }

        Label {
            visible: logs.app !== undefined && logs.app !== null && logs.app.follow
            width: parent.width
            s: logs.s
            size: 22
            color: "#333333"
            text: "Suivi actif : l'écran reste figé et la dernière page se redessine quand 40 nouvelles lignes sont arrivées. Actualiser recharge tout de suite."
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: logs.s
        // Page up shows older lines.
        canPageUp: logs.d !== null && logs.pageIndex > 0
        canPageDown: logs.d !== null && logs.pageIndex < logs.d.pages - 1
        onCloseRequested: logs.app.close()
        onBackRequested: logs.app.back()
        onPageUp: logs.prevPage()
        onPageDown: logs.nextPage()

        RailButton {
            s: logs.s
            text: "Actuelle"
            selected: !logs.p.previous
            onClicked: logs.app.update({ previous: false, page: -1 })
        }
        RailButton {
            s: logs.s
            text: "Précédente"
            selected: !!logs.p.previous
            onClicked: logs.app.update({ previous: true, page: -1 })
        }
        Item { width: 1; height: Math.round(12 * logs.s) }
        RailButton {
            s: logs.s
            caption: "Suivre"
            value: logs.app && logs.app.follow ? "par page" : "non"
            selected: logs.app !== null && logs.app.follow
            enabled: !logs.p.previous
            onClicked: logs.app.follow = !logs.app.follow
        }
        RailButton {
            s: logs.s
            caption: "Actualiser"
            value: logs.d ? logs.d.at : "…"
            onClicked: {
                logs.app.update({ page: -1 });
                logs.app.load(true);
            }
        }
        RailButton {
            s: logs.s
            text: "Expliquer"
            selected: true
            onClicked: logs.app.open("Explain", { kind: "pod", ns: logs.p.ns, name: logs.p.pod })
        }
    }
}
