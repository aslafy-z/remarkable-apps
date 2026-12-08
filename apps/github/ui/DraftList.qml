pragma ComponentBehavior: Bound
import QtQuick 2.15

// The drafts: comments and reviews kept to send by hand. A tap selects a
// draft; Envoyer, Modifier and Supprimer in the rail act on the selected
// one, so nothing is sent from a stray tap on the list.
Item {
    id: list

    // Layout scale, see main.qml.
    property real s: 1
    // Drafts from the backend, newest first, bodies cut to an excerpt.
    property var items: []
    property int selected: 0
    property int page: 0
    property bool offline: false
    property string error: ""

    readonly property int rowHeight: Math.round(176 * s)
    readonly property int rowsFit: Math.max(1, Math.floor((height - bar.height - Math.round(16 * s)) / rowHeight))
    readonly property int pageCount: Math.max(1, Math.ceil(items.length / rowsFit))
    readonly property var shown: items.slice(page * rowsFit, (page + 1) * rowsFit)

    signal picked(int index)

    function actionLabel(action) {
        switch (action) {
        case "approve": return "Approbation";
        case "request": return "Changements demandés";
        }
        return "Commentaire";
    }

    function when(stamp) {
        return stamp ? Qt.formatDateTime(new Date(stamp * 1000), "dd/MM hh:mm") : "";
    }

    TitleBar {
        id: bar
        width: parent.width
        s: list.s
        title: "Brouillons"
        subtitle: list.offline ? "Hors ligne : envoi possible au retour du réseau" : "Rien ne part sans ta confirmation"
        aside: list.items.length > 0 ? "Page " + (list.page + 1) + " / " + list.pageCount : ""
    }

    Column {
        anchors.top: bar.bottom
        anchors.topMargin: Math.round(8 * list.s)
        width: parent.width

        Repeater {
            model: list.shown

            Item {
                id: entry
                required property var modelData
                required property int index
                readonly property int position: list.page * list.rowsFit + index
                readonly property bool chosen: position === list.selected

                objectName: "draft-" + index
                width: parent.width
                height: list.rowHeight

                // The selected draft has a thick bar on its left edge and a
                // frame, not an inverted fill: less ink to repaint.
                Rectangle {
                    anchors.fill: parent
                    anchors.margins: Math.round(6 * list.s)
                    visible: entry.chosen
                    color: "white"
                    radius: Math.round(16 * list.s)
                    border.color: "black"
                    border.width: Math.max(2, Math.round(3 * list.s))
                }

                Rectangle {
                    visible: entry.chosen
                    x: Math.round(6 * list.s)
                    width: Math.round(14 * list.s)
                    height: parent.height - Math.round(36 * list.s)
                    anchors.verticalCenter: parent.verticalCenter
                    color: "black"
                }

                Column {
                    x: Math.round(40 * list.s)
                    width: parent.width - x - Math.round(24 * list.s)
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: Math.round(6 * list.s)

                    Text {
                        width: parent.width
                        text: entry.modelData.repo + " #" + entry.modelData.number + " · " + list.actionLabel(entry.modelData.action)
                            + (entry.modelData.uncertain ? " · peut-être déjà envoyé" : "")
                        textFormat: Text.PlainText
                        elide: Text.ElideRight
                        font.family: "Noto Sans"
                        font.bold: true
                        font.pixelSize: Math.round(28 * list.s)
                    }

                    Text {
                        width: parent.width
                        text: entry.modelData.body !== "" ? entry.modelData.body.replace(/\n+/g, " ") : "(sans texte)"
                        textFormat: Text.PlainText
                        wrapMode: Text.Wrap
                        maximumLineCount: 2
                        elide: Text.ElideRight
                        font.family: "Noto Serif"
                        font.pixelSize: Math.round(26 * list.s)
                    }

                    Text {
                        width: parent.width
                        text: [entry.modelData.title || "", "modifié " + list.when(entry.modelData.updated)].filter(x => x !== "").join(" · ")
                        textFormat: Text.PlainText
                        elide: Text.ElideRight
                        color: "#333333"
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(22 * list.s)
                    }
                }

                Rectangle {
                    anchors.bottom: parent.bottom
                    width: parent.width
                    height: 1
                    color: "#999999"
                }

                TapArea {
                    anchors.fill: parent
                    slop: Math.round(40 * list.s)
                    onTapped: list.picked(entry.position)
                }
            }
        }
    }

    Text {
        objectName: "draftsStatus"
        anchors.centerIn: parent
        width: parent.width - Math.round(120 * list.s)
        horizontalAlignment: Text.AlignHCenter
        wrapMode: Text.Wrap
        textFormat: Text.PlainText
        visible: text !== ""
        text: list.error !== "" ? list.error : (list.items.length === 0 ? "Aucun brouillon. Un commentaire ou une revue écrit hors ligne arrive ici." : "")
        font.family: "Noto Sans"
        font.pixelSize: Math.round(34 * list.s)
    }
}
