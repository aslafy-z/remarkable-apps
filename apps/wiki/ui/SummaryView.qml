import QtQuick 2.15
import "util.js" as Util

// Short summary of the article in the reader, written by Claude Haiku on
// request and kept on the tablet, or the reason there is none.
Item {
    id: view

    // Layout scale, see main.qml.
    property real s: 1
    property string title: ""
    property string text: ""
    property string error: ""
    property bool busy: false
    property bool cached: false
    // Unix seconds of the summary.
    property real at: 0
    // Tokens left today.
    property int tokensLeft: -1
    property string status: ""
    readonly property int page: 0

    signal backRequested
    signal closeRequested

    function nextPage() {
    }

    function previousPage() {
    }

    Header {
        id: header
        anchors.left: parent.left
        anchors.right: rail.left
        s: view.s
        title: "Résumé"
        subtitle: view.title
    }

    Column {
        anchors.top: header.bottom
        anchors.topMargin: Math.round(40 * view.s)
        anchors.left: parent.left
        anchors.leftMargin: Math.round(56 * view.s)
        anchors.right: rail.left
        anchors.rightMargin: Math.round(44 * view.s)
        spacing: Math.round(36 * view.s)

        Text {
            objectName: "summaryText"
            width: parent.width
            visible: view.text !== ""
            text: view.text
            textFormat: Text.PlainText
            wrapMode: Text.Wrap
            lineHeight: Math.round(46 * view.s)
            lineHeightMode: Text.FixedHeight
            font.family: "Noto Serif"
            font.pixelSize: Math.round(30 * view.s)
        }

        Text {
            objectName: "summaryNote"
            width: parent.width
            wrapMode: Text.Wrap
            textFormat: Text.PlainText
            text: {
                if (view.busy)
                    return "Résumé en cours… (quelques secondes, connexion nécessaire)";
                if (view.error !== "")
                    return view.error;
                if (view.text === "")
                    return "";
                const origin = "Résumé automatique par Claude Haiku, " + Util.when(view.at, new Date()) + (view.cached ? ", enregistré sur la tablette" : "") + ". À vérifier dans l'article.";
                return origin + (view.tokensLeft >= 0 ? " Reste aujourd'hui : " + Util.count(view.tokensLeft) + " jetons." : "");
            }
            font.family: "Noto Sans"
            font.italic: view.text !== "" && !view.busy
            font.pixelSize: Math.round((view.text === "" ? 32 : 24) * view.s)
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: view.s
        status: view.status

        PageButtons {
            s: view.s
            onBack: view.backRequested()
            onCloseRequested: view.closeRequested()
        }
    }
}
