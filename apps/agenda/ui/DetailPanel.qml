pragma ComponentBehavior: Bound
import QtQuick 2.15

// One event, in a panel over the lower part of the view so the period
// stays in sight. Long descriptions are paged with Previous and Next.
Rectangle {
    id: panel

    property real s: 1
    // The backend's detail, or null while it loads.
    property var detail: null
    property bool loading: false
    property bool markers: false
    property int page: 0

    readonly property real viewH: body.height
    readonly property int pageCount: Math.max(1, Math.ceil((content.height - Math.round(4 * s)) / Math.max(1, viewH)))

    color: "white"

    Rectangle {
        width: parent.width
        height: Math.max(3, Math.round(5 * panel.s))
        color: "black"
    }

    Item {
        id: body
        x: Math.round(40 * panel.s)
        y: Math.round(28 * panel.s)
        width: parent.width - 2 * x
        height: parent.height - y - Math.round(50 * panel.s)
        clip: true

        Column {
            id: content
            width: parent.width
            y: -panel.page * body.height
            spacing: Math.round(14 * panel.s)

            Text {
                width: parent.width
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
                text: panel.detail ? panel.detail.title : (panel.loading ? "Chargement…" : "")
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(38 * panel.s)
            }

            Repeater {
                model: panel.facts()

                Row {
                    id: fact

                    required property var modelData
                    width: content.width
                    spacing: Math.round(16 * panel.s)

                    Text {
                        width: Math.round(170 * panel.s)
                        text: fact.modelData[0]
                        color: "#505050"
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(24 * panel.s)
                    }
                    Text {
                        width: fact.width - Math.round(186 * panel.s)
                        wrapMode: Text.Wrap
                        textFormat: Text.PlainText
                        text: fact.modelData[1]
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(26 * panel.s)
                    }
                }
            }

            Rectangle {
                visible: panel.detail !== null && !!panel.detail.text
                width: parent.width
                height: 1
                color: "#a0a0a0"
            }

            Text {
                objectName: "detailText"
                visible: panel.detail !== null && !!panel.detail.text
                width: parent.width
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
                text: panel.detail ? (panel.detail.text || "") : ""
                lineHeight: 1.15
                font.family: "Noto Sans"
                font.pixelSize: Math.round(25 * panel.s)
            }
        }
    }

    Text {
        anchors.right: parent.right
        anchors.rightMargin: Math.round(40 * panel.s)
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Math.round(12 * panel.s)
        visible: panel.pageCount > 1
        text: "Page " + (panel.page + 1) + " / " + panel.pageCount
        font.family: "Noto Sans"
        font.pixelSize: Math.round(22 * panel.s)
    }

    function facts() {
        const d = detail;
        if (!d)
            return [];
        const rows = [["Quand", d.when]];
        if (d.repeat)
            rows.push(["Récurrence", d.repeat]);
        if (d.loc)
            rows.push(["Lieu", d.loc]);
        if (d.status)
            rows.push(["Statut", d.status]);
        if (d.cal)
            rows.push(["Agenda", d.cal]);
        if (d.org)
            rows.push(["Organisé par", d.org]);
        if (d.att && d.att.length > 0)
            rows.push(["Invités", d.att.join(", ") + (d.attMore ? " et " + d.attMore + " autres" : "")]);
        if (d.url)
            rows.push(["Lien", d.url]);
        return rows;
    }
}
