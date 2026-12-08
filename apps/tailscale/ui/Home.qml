pragma ComponentBehavior: Bound
import QtQuick 2.15
import "Look.js" as Look

// The state of the tablet on the tailnet: a large status line, this
// device's name and addresses, the exit node, and a count of the devices.
// Controls are in the rail.
Item {
    id: home

    // Layout scale, see main.qml.
    property real s: 1
    property var st: ({})
    property string error: ""
    property bool busy: false

    readonly property int online: (st.peers || []).filter(p => p.online).length

    TitleBar {
        id: bar
        objectName: "homeBar"
        width: parent.width
        s: home.s
        title: "Tailscale"
        subtitle: home.st.tailnet ? home.st.tailnet + (home.st.account && home.st.account !== home.st.tailnet ? " · " + home.st.account : "") : ""
        aside: {
            if (home.busy)
                return "Working…";
            if (!home.st.syncedAt)
                return "";
            const at = Qt.formatTime(new Date(home.st.syncedAt * 1000), "hh:mm");
            return (home.st.offline === true ? "hors ligne · " : "synchro ") + at;
        }
    }

    Column {
        anchors.top: bar.bottom
        anchors.topMargin: Math.round(56 * home.s)
        x: Math.round(48 * home.s)
        width: parent.width - 2 * x
        spacing: Math.round(40 * home.s)

        Text {
            objectName: "stateText"
            width: parent.width
            text: home.error !== "" && home.st.state === undefined ? "Unavailable" : Look.stateLabel(home.st)
            textFormat: Text.PlainText
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(72 * home.s)
        }

        Text {
            objectName: "homeError"
            width: parent.width
            visible: text !== ""
            text: home.error
            wrapMode: Text.Wrap
            textFormat: Text.PlainText
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(30 * home.s)
        }

        Facts {
            width: parent.width
            s: home.s
            visible: home.st.self !== undefined && home.st.self !== null
            rows: {
                const me = home.st.self || {};
                const r = [
                    { label: "This tablet", value: me.name || "" },
                    { label: "IPv4", value: me.ipv4 || "" },
                    { label: "DNS name", value: me.dns || "" },
                    { label: "Exit node", value: home.st.exitNode ? (home.st.exitNodeName || home.st.exitNode) : "None" },
                    { label: "Devices", value: (home.st.peers || []).length > 0 ? home.online + " online of " + home.st.peers.length : "" }
                ];
                return r.filter(x => x.value !== "");
            }
        }

        Rectangle {
            width: parent.width
            height: 1
            color: "#999999"
            visible: home.st.userspace === true || (home.st.health || []).length > 0
        }

        Text {
            objectName: "userspaceNote"
            width: parent.width
            visible: home.st.userspace === true
            wrapMode: Text.Wrap
            textFormat: Text.PlainText
            text: "Userspace networking: the tailnet can reach this tablet, but the tablet's own apps do not go through Tailscale."
            lineHeight: 1.2
            color: "#333333"
            font.family: "Noto Sans"
            font.pixelSize: Math.round(24 * home.s)
        }

        Repeater {
            model: home.st.health || []

            Text {
                required property string modelData
                width: parent.width
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
                text: "Warning: " + modelData
                lineHeight: 1.2
                font.family: "Noto Sans"
                font.pixelSize: Math.round(24 * home.s)
            }
        }

        Text {
            width: parent.width
            visible: home.st.version !== undefined
            text: "tailscaled " + (home.st.version || "")
            textFormat: Text.PlainText
            color: "#666666"
            font.family: "Noto Sans"
            font.pixelSize: Math.round(22 * home.s)
        }
    }
}
