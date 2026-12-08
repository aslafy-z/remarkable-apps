pragma ComponentBehavior: Bound
import QtQuick 2.15
import "qrcode.js" as QR

// Sign-in with GitHub's device flow: the tablet shows a code and a QR code
// of the page where it is entered; the phone does the rest, including
// two-factor authentication. Nothing secret is typed on the tablet.
Item {
    id: login

    // Layout scale, see main.qml.
    property real s: 1
    // none or pending, as the backend reports it.
    property string state_: "none"
    property string code: ""
    property string uri: ""
    property string message: ""
    property bool noClient: false
    property bool busy: false

    readonly property var qr: runs(uri)
    readonly property int cell: qr.n > 0 ? Math.floor(Math.round(620 * s) / (qr.n + 8)) : 1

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

    TitleBar {
        id: bar
        width: parent.width
        s: login.s
        title: "Sign in to GitHub"
        subtitle: "With your phone: no password on the tablet"
        aside: login.busy ? "Asking GitHub…" : ""
    }

    Column {
        anchors.top: bar.bottom
        anchors.topMargin: Math.round(60 * login.s)
        x: Math.round(60 * login.s)
        width: parent.width - 2 * x
        spacing: Math.round(36 * login.s)

        Text {
            width: parent.width
            wrapMode: Text.Wrap
            textFormat: Text.PlainText
            visible: login.state_ === "pending"
            text: "1. Scan the code, or open " + login.uri + " on your phone.\n2. Enter the code below and allow access.\nThe tablet continues on its own."
            lineHeight: 1.3
            font.family: "Noto Sans"
            font.pixelSize: Math.round(30 * login.s)
        }

        Rectangle {
            anchors.horizontalCenter: parent.horizontalCenter
            visible: login.state_ === "pending" && login.qr.n > 0
            width: (login.qr.n + 8) * login.cell
            height: width
            border.width: Math.max(2, Math.round(3 * login.s))
            border.color: "black"

            Repeater {
                model: login.qr.runs

                Rectangle {
                    required property var modelData
                    x: (modelData.c + 4) * login.cell
                    y: (modelData.r + 4) * login.cell
                    width: modelData.len * login.cell
                    height: login.cell
                    color: "black"
                }
            }
        }

        Text {
            objectName: "userCode"
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            visible: login.state_ === "pending"
            text: login.code
            textFormat: Text.PlainText
            font.family: "Noto Mono"
            font.bold: true
            font.letterSpacing: Math.round(8 * login.s)
            font.pixelSize: Math.round(96 * login.s)
        }

        Text {
            width: parent.width
            wrapMode: Text.Wrap
            textFormat: Text.PlainText
            visible: login.state_ !== "pending"
            text: "Tap Sign in. The tablet shows a short code; you confirm it on github.com from your phone. The access stays on this tablet only."
            lineHeight: 1.3
            font.family: "Noto Sans"
            font.pixelSize: Math.round(30 * login.s)
        }

        Text {
            objectName: "loginMessage"
            width: parent.width
            wrapMode: Text.Wrap
            textFormat: Text.PlainText
            visible: text !== ""
            text: login.message
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(30 * login.s)
        }
    }
}
