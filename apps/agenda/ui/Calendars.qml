pragma ComponentBehavior: Bound
import QtQuick 2.15
import "Dates.js" as D
import "qrcode.js" as QR

// The subscribed calendars (show, hide, remove) and, when asked, the QR
// code of the phone page that adds calendars.
Item {
    id: cals

    property real s: 1
    property var list: []
    // Address of the phone page; empty when it is not open.
    property string url: ""
    property string error: ""
    property bool asking: false
    // Calendar id waiting for a second tap on Remove.
    property string confirmRemove: ""
    property var now: new Date()

    signal toggle(string id, bool hidden)
    signal remove(string id)

    readonly property var qr: runs(url)
    readonly property int qrSide: Math.round(560 * s)
    readonly property int cell: qr.n > 0 ? Math.floor(qrSide / (qr.n + 8)) : 1
    readonly property int rowH: Math.round(96 * s)

    // Dark modules merged into horizontal runs, so the code needs few
    // rectangles.
    function runs(text) {
        if (!text)
            return { n: 0, runs: [] };
        const q = QR.qrcode(0, "M");
        q.addData(text);
        q.make();
        const n = q.getModuleCount();
        const out = [];
        for (let r = 0; r < n; r++) {
            let c = 0;
            while (c < n) {
                if (!q.isDark(r, c)) {
                    c++;
                    continue;
                }
                const start = c;
                while (c < n && q.isDark(r, c))
                    c++;
                out.push({ r: r, c: start, len: c - start });
            }
        }
        return { n: n, runs: out };
    }

    Column {
        width: parent.width

        Repeater {
            model: cals.list

            Item {
                id: row

                required property var modelData
                required property int index
                objectName: "cal-" + modelData.id
                width: cals.width
                height: cals.rowH

                Marker {
                    x: Math.round(28 * cals.s)
                    anchors.verticalCenter: parent.verticalCenter
                    size: Math.round(26 * cals.s)
                    index: row.index
                }

                Column {
                    x: Math.round(76 * cals.s)
                    width: removeBox.x - x - Math.round(16 * cals.s)
                    anchors.verticalCenter: parent.verticalCenter

                    Text {
                        width: parent.width
                        elide: Text.ElideRight
                        textFormat: Text.PlainText
                        text: row.modelData.name + (row.modelData.hidden ? " (masqué)" : "")
                        color: row.modelData.hidden ? "#7c7c7c" : "black"
                        font.family: "Noto Sans"
                        font.bold: true
                        font.pixelSize: Math.round(29 * cals.s)
                    }
                    Text {
                        width: parent.width
                        elide: Text.ElideRight
                        textFormat: Text.PlainText
                        text: {
                            const c = row.modelData;
                            let t = c.events + " événements · synchro " + D.at(c.synced, cals.now);
                            if (c.error)
                                t = "Échec : " + c.error + (c.cached ? " · copie de " + D.at(c.synced, cals.now) : "");
                            return t;
                        }
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(21 * cals.s)
                    }
                }

                TapArea {
                    anchors.left: parent.left
                    anchors.right: removeBox.left
                    height: parent.height
                    onTapped: cals.toggle(row.modelData.id, !row.modelData.hidden)
                }

                Rectangle {
                    id: removeBox
                    anchors.right: parent.right
                    anchors.rightMargin: Math.round(24 * cals.s)
                    anchors.verticalCenter: parent.verticalCenter
                    width: Math.round(180 * cals.s)
                    height: Math.round(64 * cals.s)
                    radius: Math.round(18 * cals.s)
                    border.color: "black"
                    border.width: Math.max(1, Math.round(2 * cals.s))
                    color: cals.confirmRemove === row.modelData.id ? "black" : "white"

                    Text {
                        anchors.centerIn: parent
                        text: cals.confirmRemove === row.modelData.id ? "Confirmer" : "Retirer"
                        color: cals.confirmRemove === row.modelData.id ? "white" : "black"
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(23 * cals.s)
                    }

                    TapArea {
                        anchors.fill: parent
                        onTapped: {
                            if (cals.confirmRemove === row.modelData.id) {
                                cals.confirmRemove = "";
                                cals.remove(row.modelData.id);
                            } else {
                                cals.confirmRemove = row.modelData.id;
                            }
                        }
                    }
                }

                Rectangle {
                    anchors.bottom: parent.bottom
                    width: parent.width
                    height: 1
                    color: "#a0a0a0"
                }
            }
        }

        Item {
            width: 1
            height: Math.round(30 * cals.s)
        }

        Text {
            x: Math.round(40 * cals.s)
            width: cals.width - 2 * x
            wrapMode: Text.Wrap
            textFormat: Text.PlainText
            lineHeight: 1.25
            text: {
                if (cals.url !== "")
                    return "Scannez avec le téléphone (même Wi-Fi que la tablette). La page explique où copier l'adresse secrète iCal de chaque agenda Google ; collez-la, la tablette ajoute l'agenda toute seule.";
                if (cals.asking)
                    return "Ouverture de la page d'ajout…";
                if (cals.list.length === 0)
                    return "Aucun agenda. Touchez Ajouter : un QR code s'affiche, à ouvrir sur le téléphone.";
                return "Toucher un agenda l'affiche ou le masque. Ajouter montre un QR code pour en ajouter depuis le téléphone.";
            }
            font.family: "Noto Sans"
            font.pixelSize: Math.round(27 * cals.s)
        }

        Item {
            width: 1
            height: Math.round(30 * cals.s)
        }

        Rectangle {
            objectName: "pairQR"
            anchors.horizontalCenter: parent.horizontalCenter
            visible: cals.qr.n > 0
            width: (cals.qr.n + 8) * cals.cell
            height: width
            border.width: Math.max(2, Math.round(3 * cals.s))
            border.color: "black"

            Repeater {
                model: cals.qr.runs

                Rectangle {
                    required property var modelData
                    x: (modelData.c + 4) * cals.cell
                    y: (modelData.r + 4) * cals.cell
                    width: modelData.len * cals.cell
                    height: cals.cell
                    color: "black"
                }
            }
        }

        Text {
            objectName: "pairURL"
            visible: cals.url !== ""
            x: Math.round(40 * cals.s)
            width: cals.width - 2 * x
            topPadding: Math.round(18 * cals.s)
            horizontalAlignment: Text.AlignHCenter
            wrapMode: Text.WrapAnywhere
            textFormat: Text.PlainText
            text: cals.url + "\nLa page reste ouverte 15 minutes."
            font.family: "Noto Mono"
            font.pixelSize: Math.round(24 * cals.s)
        }

        Text {
            visible: cals.error !== ""
            x: Math.round(40 * cals.s)
            width: cals.width - 2 * x
            wrapMode: Text.Wrap
            textFormat: Text.PlainText
            text: cals.error
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(28 * cals.s)
        }
    }
}
