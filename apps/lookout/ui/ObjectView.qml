pragma ComponentBehavior: Bound
import QtQuick 2.15

// One object and its neighbours: state, Argo CD ownership, containers,
// revisions and what happened. Writes sit at the top of the rail, behind a
// long press and the confirmation sheet.
Item {
    id: obj

    property var app
    readonly property real s: app ? app.s : 1
    readonly property var d: app ? (app.store[app.key] || null) : null
    readonly property bool busy: app ? !!app.store["busy:" + app.key] : false
    readonly property string failure: app ? (app.store["error:" + app.key] || "") : ""
    readonly property var p: app ? app.params : ({})

    function nextPage() { page.pageDown(); }
    function prevPage() { return page.pageUp(); }
    function scrollBy(distance) { page.scrollBy(distance); }

    function can(action) {
        return d !== null && d.actions.indexOf(action) >= 0;
    }

    function ask(action) {
        const lines = [];
        let title = "";
        if (action === "restart") {
            title = "Restart de ce " + d.kindApi + " ?";
            lines.push("Ajoute l'annotation restartedAt au template, comme kubectl rollout restart : les pods sont remplacés un par un.");
            if (d.shape === "failing")
                lines.push("Ne corrige pas une image ou une configuration en échec.");
        } else if (action === "scale") {
            title = "Changer le nombre de replicas ?";
            lines.push("Actuellement " + d.desired + " replica(s).");
            if (d.argo && d.argo.selfHeal)
                lines.push("Argo CD selfHeal remettra la valeur de Git : change-la dans Git pour qu'elle reste.");
        } else if (action === "cordon" || action === "uncordon") {
            title = action === "cordon" ? "Cordon de cette machine ?" : "Uncordon de cette machine ?";
            lines.push(action === "cordon" ? "Plus aucun nouveau pod n'y sera placé ; ceux en place restent." : "Les nouveaux pods pourront de nouveau y être placés.");
        }
        app.askConfirm({ action: action, kind: d.kind, ns: d.ns, name: d.name, replicas: d.desired, title: title, lines: lines });
    }

    Header {
        id: header
        width: parent.width - rail.width
        s: obj.s
        caption: obj.d ? obj.d.kindApi.toUpperCase() + (obj.d.ns ? " · " + obj.d.ns : "") : (obj.p.kind || "").toUpperCase()
        title: obj.p.name || ""
        mono: true
        meta: obj.d ? "lu à " + obj.d.at : ""
    }

    Page {
        id: page
        anchors.top: header.bottom
        anchors.bottom: parent.bottom
        width: header.width
        s: obj.s
        spacing: Math.round(24 * obj.s)

        Item { width: 1; height: Math.round(2 * obj.s) }

        Status {
            s: obj.s
            busy: obj.busy
            failure: obj.failure
            hasData: obj.d !== null
        }

        Rectangle {
            visible: obj.d !== null && obj.d.argo !== null
            width: parent.width
            height: argoText.implicitHeight + Math.round(28 * obj.s)
            radius: Math.round(18 * obj.s)
            color: argoArea.armed ? "#cccccc" : "#ebebeb"
            Label {
                id: argoText
                x: Math.round(24 * obj.s)
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width - Math.round(48 * obj.s)
                s: obj.s
                size: 24
                text: {
                    const a = obj.d ? obj.d.argo : null;
                    if (!a)
                        return "";
                    let t = "Géré par l'app Argo CD " + a.name + " · " + a.sync + " · " + a.health;
                    if (a.commit)
                        t += " · commit " + a.commit;
                    if (a.auto && a.selfHeal)
                        t += ". Auto-sync et selfHeal : une modification directe est annulée, on corrige dans Git.";
                    return t;
                }
            }
            TapArea {
                id: argoArea
                anchors.fill: parent
                onTapped: obj.app.open("ObjectView", { kind: "application", ns: obj.d.argo.ns, name: obj.d.argo.name })
            }
        }

        Row {
            visible: obj.d !== null
            width: parent.width
            spacing: Math.round(28 * obj.s)

            Rectangle {
                visible: obj.d !== null && obj.d.desired > 0
                anchors.verticalCenter: parent.verticalCenter
                width: Math.round(44 * obj.s)
                height: Math.round(80 * obj.s)
                radius: Math.round(10 * obj.s)
                border.color: "black"
                border.width: Math.round(6 * obj.s)
                Rectangle {
                    anchors.bottom: parent.bottom
                    width: parent.width
                    height: obj.d && obj.d.desired > 0 ? parent.height * Math.min(1, obj.d.ready / obj.d.desired) : 0
                    radius: parent.radius
                    color: "black"
                }
            }

            Column {
                width: parent.width - Math.round(360 * obj.s)
                spacing: Math.round(4 * obj.s)
                Label {
                    width: parent.width
                    s: obj.s
                    size: 52
                    font.bold: true
                    text: obj.d ? obj.d.headline : ""
                }
                Row {
                    spacing: Math.round(12 * obj.s)
                    ShapeIcon {
                        anchors.verticalCenter: parent.verticalCenter
                        shape: obj.d ? obj.d.shape : ""
                        s: obj.s
                    }
                    Label {
                        width: page.width - 2 * page.margin - Math.round(460 * obj.s)
                        s: obj.s
                        size: 26
                        text: obj.d ? (obj.d.reason !== "" ? obj.d.reason : ({ healthy: "Sain", degraded: "Dégradé", failing: "En échec", waiting: "En attente" })[obj.d.shape]) : ""
                    }
                }
            }

            Column {
                spacing: Math.round(8 * obj.s)
                Repeater {
                    model: obj.d ? obj.d.conditions.slice(0, 4) : []
                    Rectangle {
                        required property var modelData
                        width: condText.implicitWidth + Math.round(20 * obj.s)
                        height: Math.round(40 * obj.s)
                        radius: Math.round(10 * obj.s)
                        border.color: "black"
                        border.width: modelData.bad ? Math.round(4 * obj.s) : Math.max(2, Math.round(2 * obj.s))
                        Label {
                            id: condText
                            anchors.centerIn: parent
                            s: obj.s
                            size: 20
                            font.bold: parent.modelData.bad
                            wrapMode: Text.NoWrap
                            text: parent.modelData.type + " " + parent.modelData.status
                        }
                    }
                }
            }
        }

        Flow {
            visible: obj.d !== null && obj.d.neighbors.length > 0
            width: parent.width
            spacing: Math.round(10 * obj.s)
            Repeater {
                model: obj.d ? obj.d.neighbors : []
                Chip {
                    required property var modelData
                    s: obj.s
                    label: modelData.label
                    name: modelData.name
                    talos: modelData.talos
                    strong: modelData.shape === "failing"
                    onClicked: obj.app.openRef(modelData)
                }
            }
        }

        Repeater {
            model: obj.d ? obj.d.facts : []
            Row {
                required property var modelData
                width: page.width - 2 * page.margin
                spacing: Math.round(20 * obj.s)
                Label { width: Math.round(220 * obj.s); s: obj.s; size: 24; color: "#444444"; text: parent.modelData.k }
                Label { width: parent.width - Math.round(240 * obj.s); s: obj.s; size: 24; text: parent.modelData.v }
            }
        }

        Label {
            visible: obj.d !== null && obj.d.containers.length > 0
            s: obj.s
            size: 26
            font.bold: true
            text: "Conteneurs"
        }
        Repeater {
            model: obj.d ? obj.d.containers : []
            Rectangle {
                id: ctr
                required property var modelData
                width: page.width - 2 * page.margin
                height: ctrColumn.implicitHeight + Math.round(28 * obj.s)
                radius: Math.round(22 * obj.s)
                border.color: "black"
                border.width: modelData.bad ? Math.round(6 * obj.s) : Math.max(2, Math.round(2 * obj.s))
                color: ctrArea.armed ? "#dddddd" : "white"
                Column {
                    id: ctrColumn
                    x: Math.round(24 * obj.s)
                    anchors.verticalCenter: parent.verticalCenter
                    width: parent.width - Math.round(48 * obj.s)
                    Row {
                        width: parent.width
                        Label { width: parent.width / 2; s: obj.s; mono: true; size: 28; font.bold: true; text: ctr.modelData.name }
                        Label { width: parent.width / 2; s: obj.s; size: 24; font.bold: true; horizontalAlignment: Text.AlignRight; text: ctr.modelData.state + (ctr.modelData.reason ? " · " + ctr.modelData.reason : "") }
                    }
                    Row {
                        width: parent.width
                        Label { width: parent.width * 0.6; s: obj.s; mono: true; size: 22; elide: Text.ElideMiddle; wrapMode: Text.NoWrap; text: ctr.modelData.image }
                        Label {
                            width: parent.width * 0.4
                            s: obj.s
                            size: 22
                            horizontalAlignment: Text.AlignRight
                            text: (ctr.modelData.exitCode ? "exit " + ctr.modelData.exitCode + " · " : "") + ctr.modelData.restarts + " restarts · logs ›"
                        }
                    }
                }
                TapArea {
                    id: ctrArea
                    anchors.fill: parent
                    onTapped: obj.app.open("Logs", { ns: obj.d.ns, pod: ctr.modelData.pod, container: ctr.modelData.name, previous: ctr.modelData.restarts > 0 && ctr.modelData.bad })
                }
            }
        }

        Label {
            visible: obj.d !== null && obj.d.revisions.length > 0
            s: obj.s
            size: 26
            font.bold: true
            text: "Révisions"
        }
        Row {
            visible: obj.d !== null && obj.d.revisions.length > 0
            width: parent.width
            spacing: Math.round(12 * obj.s)
            Repeater {
                model: obj.d ? obj.d.revisions : []
                Rectangle {
                    required property var modelData
                    width: (page.width - 2 * page.margin - Math.round(24 * obj.s)) / 3
                    height: Math.round(96 * obj.s)
                    radius: Math.round(20 * obj.s)
                    color: modelData.current ? "black" : "white"
                    border.color: "black"
                    border.width: Math.max(2, Math.round(2 * obj.s))
                    Column {
                        x: Math.round(20 * obj.s)
                        anchors.verticalCenter: parent.verticalCenter
                        Label { s: obj.s; size: 26; font.bold: true; color: parent.parent.modelData.current ? "white" : "black"; text: "rev " + parent.parent.modelData.rev + (parent.parent.modelData.current ? " · actuelle" : "") }
                        Label { s: obj.s; size: 22; color: parent.parent.modelData.current ? "white" : "black"; text: "il y a " + parent.parent.modelData.age + (parent.parent.modelData.bad ? " · en échec" : "") }
                    }
                }
            }
        }
        Rectangle {
            visible: obj.d !== null && obj.d.diff !== null
            width: parent.width
            height: diffColumn.implicitHeight + Math.round(28 * obj.s)
            radius: Math.round(20 * obj.s)
            border.color: "black"
            border.width: Math.max(2, Math.round(2 * obj.s))
            Column {
                id: diffColumn
                x: Math.round(24 * obj.s)
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width - Math.round(48 * obj.s)
                spacing: Math.round(4 * obj.s)
                Label {
                    s: obj.s
                    size: 22
                    text: obj.d && obj.d.diff ? obj.d.diff.from + " → " + obj.d.diff.to + (obj.d.diff.commit ? " · commit Argo CD " + obj.d.diff.commit : "") : ""
                }
                Repeater {
                    model: obj.d && obj.d.diff ? obj.d.diff.lines : []
                    Label {
                        required property var modelData
                        width: diffColumn.width
                        s: obj.s
                        mono: true
                        size: 22
                        font.bold: modelData.sign === "+"
                        font.strikeout: modelData.sign === "-"
                        text: modelData.sign + " " + modelData.text
                    }
                }
            }
        }

        Label {
            visible: obj.d !== null
            s: obj.s
            size: 26
            font.bold: true
            text: obj.d && obj.d.warnings > 0 ? "Ce qui s'est passé · " + obj.d.warnings + " warnings" : "Ce qui s'est passé"
        }
        Label {
            visible: obj.d !== null && obj.d.timeline.length === 0
            s: obj.s
            size: 24
            color: "#444444"
            text: "Aucun event gardé pour cet objet."
        }
        Repeater {
            model: obj.d ? obj.d.timeline : []
            Row {
                required property var modelData
                width: page.width - 2 * page.margin
                spacing: Math.round(16 * obj.s)
                Label { width: Math.round(76 * obj.s); s: obj.s; size: 22; color: "#444444"; text: parent.modelData.time }
                ShapeIcon { y: Math.round(4 * obj.s); shape: parent.modelData.shape; s: obj.s * 0.8 }
                Label { width: parent.width - Math.round(130 * obj.s); s: obj.s; size: 24; text: parent.modelData.text }
            }
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: obj.s
        canPageUp: page.canUp
        canPageDown: page.canDown
        onCloseRequested: obj.app.close()
        onBackRequested: obj.app.back()
        onPageUp: page.pageUp()
        onPageDown: page.pageDown()

        RailButton {
            visible: obj.can("scale")
            s: obj.s
            text: "Scale"
            write: true
            target: obj.p.name || ""
            onHinted: obj.app.say("Maintiens Scale pour changer les replicas de " + obj.p.name + ".")
            onHeld: obj.ask("scale")
        }
        RailButton {
            objectName: "writeRestart"
            visible: obj.can("restart")
            s: obj.s
            text: "Restart"
            write: true
            target: obj.p.name || ""
            onHinted: obj.app.say("Maintiens Restart pour redémarrer " + obj.p.name + ".")
            onHeld: obj.ask("restart")
        }
        RailButton {
            s: obj.s
            text: obj.d && obj.d.pinned ? "Désépingler" : "Épingler"
            enabled: obj.d !== null
            onClicked: obj.app.send({ op: "pin", kind: obj.d.kind, ns: obj.d.ns, name: obj.d.name, on: !obj.d.pinned }, "pins", false)
        }
        RailButton {
            s: obj.s
            caption: "Actualiser"
            value: obj.d ? obj.d.at : "…"
            onClicked: obj.app.load(true)
        }
        Item { width: 1; height: Math.round(12 * obj.s) }
        RailButton {
            s: obj.s
            caption: "Events"
            value: obj.d ? obj.d.warnings + " warn." : "…"
            onClicked: obj.app.open("Events", { warnings: false, ns: obj.d ? obj.d.ns : "" })
        }
        RailButton {
            s: obj.s
            text: "Logs"
            enabled: obj.d !== null && obj.d.logPod !== ""
            onClicked: obj.app.open("Logs", { ns: obj.d.ns, pod: obj.d.logPod, container: obj.d.logContainer, previous: obj.d.shape === "failing" })
        }
        RailButton {
            s: obj.s
            text: "Expliquer"
            selected: true
            enabled: obj.d !== null && obj.d.kind !== "secret" && obj.d.kind !== "configmap"
            onClicked: obj.app.open("Explain", { kind: obj.d.kind, ns: obj.d.ns, name: obj.d.name })
        }
    }
}
