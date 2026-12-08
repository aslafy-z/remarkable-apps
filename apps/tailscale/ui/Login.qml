pragma ComponentBehavior: Bound
import QtQuick 2.15
import "qrcode.js" as QR

// Sign-in: tailscaled gives a login URL, shown as a QR code to open on the
// phone, where the identity provider and two-factor run. The tablet goes on
// by itself once the phone has finished.
Item {
    id: login

    // Layout scale, see main.qml.
    property real s: 1
    // idle, waiting (asked for a URL), url, approval.
    property string phase: "idle"
    property string url: ""
    property string error: ""

    readonly property var qr: runs(phase === "url" ? url : "")
    readonly property int cell: qr.n > 0 ? Math.floor(Math.round(700 * s) / (qr.n + 8)) : 1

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
        title: "Sign in to Tailscale"
        subtitle: "With your phone: nothing to type on the tablet"
        aside: login.phase === "waiting" ? "Asking tailscaled…" : ""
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
            text: {
                switch (login.phase) {
                case "url":
                    return "1. Scan the code with your phone.\n2. Sign in with your Tailscale account and connect the device.\nThe tablet continues on its own.";
                case "approval":
                    return "Signed in. An admin of the tailnet has to approve this device in the admin console (Machines). The tablet continues once it is approved.";
                case "waiting":
                    return "Asking tailscaled for a login link…";
                }
                return "Tap Sign in. The tablet shows a QR code; you sign in on your phone. The tablet joins the tailnet the account belongs to.";
            }
            lineHeight: 1.3
            font.family: "Noto Sans"
            font.pixelSize: Math.round(30 * login.s)
        }

        Rectangle {
            objectName: "loginQR"
            anchors.horizontalCenter: parent.horizontalCenter
            visible: login.qr.n > 0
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
            objectName: "loginURL"
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            visible: login.phase === "url"
            wrapMode: Text.WrapAnywhere
            textFormat: Text.PlainText
            text: login.url
            font.family: "Noto Mono"
            font.pixelSize: Math.round(26 * login.s)
        }

        Text {
            objectName: "loginError"
            width: parent.width
            wrapMode: Text.Wrap
            textFormat: Text.PlainText
            visible: text !== ""
            text: login.error
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(30 * login.s)
        }
    }
}
