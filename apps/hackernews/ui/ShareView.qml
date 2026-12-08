pragma ComponentBehavior: Bound
import QtQuick 2.15
import "qrcode.js" as QR

// Hands a story over to a phone: a QR code of the article's address or of
// its Hacker News page, with the title printed above it.
Item {
    id: share

    // Layout scale, see main.qml.
    property real s: 1
    property string title: ""
    // Address of the linked page, empty for a post without a link.
    property string articleUrl: ""
    property string hnUrl: ""
    // "article" or "hn": which address the code holds.
    property string target: "article"

    readonly property string url: target === "article" && articleUrl !== "" ? articleUrl : hnUrl
    readonly property var code: visible && url !== "" ? runs(url) : ({ n: 0, runs: [] })
    // Side of one module, for a code about 1000 px wide with the 4-module
    // quiet zone scanners expect.
    readonly property int cell: code.n > 0 ? Math.max(1, Math.floor(1000 * s / (code.n + 8))) : 0
    readonly property int margin: Math.round(40 * s)

    signal backRequested
    signal closeRequested

    // Dark modules of the code, merged into horizontal runs so that it is
    // drawn with a few hundred rectangles.
    function runs(text) {
        const qr = QR.qrcode(0, "M"); // qmllint disable missing-property
        qr.addData(text);
        qr.make();
        const n = qr.getModuleCount();
        const found = [];
        for (let r = 0; r < n; r++) {
            let c = 0;
            while (c < n) {
                if (!qr.isDark(r, c)) {
                    c++;
                    continue;
                }
                const start = c;
                while (c < n && qr.isDark(r, c))
                    c++;
                found.push({ r: r, c: start, len: c - start });
            }
        }
        return { n: n, runs: found };
    }

    // A swipe to the right leaves, like in the reader.
    TapArea {
        anchors.fill: parent
        s: share.s
        onSwiped: direction => {
            if (direction === "right")
                share.backRequested();
        }
    }

    Column {
        anchors.top: parent.top
        anchors.topMargin: Math.round(60 * share.s)
        x: share.margin
        width: rail.x - 2 * share.margin
        spacing: Math.round(30 * share.s)

        Text {
            objectName: "shareTitle"
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            wrapMode: Text.Wrap
            maximumLineCount: 3
            elide: Text.ElideRight
            textFormat: Text.PlainText
            text: share.title
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(38 * share.s)
        }

        Text {
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            text: share.target === "article" && share.articleUrl !== "" ? "Scanner pour ouvrir l'article" : "Scanner pour ouvrir la page Hacker News"
            font.family: "Noto Sans"
            font.pixelSize: Math.round(28 * share.s)
        }

        Item {
            id: codeBox
            objectName: "shareCode"
            anchors.horizontalCenter: parent.horizontalCenter
            width: (share.code.n + 8) * share.cell
            height: width

            Repeater {
                model: share.code.runs

                Rectangle {
                    required property var modelData

                    x: (modelData.c + 4) * share.cell
                    y: (modelData.r + 4) * share.cell
                    width: modelData.len * share.cell
                    height: share.cell
                    color: "black"
                    antialiasing: false
                }
            }
        }

        Text {
            objectName: "shareUrl"
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            wrapMode: Text.WrapAnywhere
            maximumLineCount: 3
            elide: Text.ElideRight
            textFormat: Text.PlainText
            text: share.url
            font.family: "Noto Mono"
            font.pixelSize: Math.round(24 * share.s)
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: share.s

        RailButton {
            objectName: "shareArticle"
            s: share.s
            text: "Article"
            enabled: share.articleUrl !== ""
            selected: share.target === "article" && share.articleUrl !== ""
            onClicked: share.target = "article"
        }

        RailButton {
            objectName: "shareHn"
            s: share.s
            text: "HN"
            selected: share.target === "hn" || share.articleUrl === ""
            onClicked: share.target = "hn"
        }

        RailButton {
            objectName: "shareBack"
            s: share.s
            text: "Retour"
            onClicked: share.backRequested()
        }

        RailButton {
            objectName: "shareClose"
            s: share.s
            text: "Fermer"
            onClicked: share.closeRequested()
        }
    }
}
