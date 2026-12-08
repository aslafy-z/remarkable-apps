import QtQuick 2.15

// The server's screen, as the BMC's console preview captures it. Each
// capture costs the BMC a few seconds, so it happens on opening, on
// Capture, and every 30 s only while Auto is on.
Item {
    id: con
    property real u: 1
    property string base: ""
    property string key: ""
    property bool shown: false
    // From the companion's state: the last capture's time and error.
    property real capturedAt: 0
    property string failure: ""
    property bool auto: false
    property int stamp: 0
    property bool capturing: false
    signal captured

    readonly property real pad: 24 * u

    function capture() {
        if (key === "" || capturing) return;
        capturing = true;
        stamp++;
        shot.source = base + "/local/screen.png?k=" + key + "&fresh=1&n=" + stamp;
    }

    function clockAt(t) {
        var d = new Date(t * 1000);
        return (d.getHours() < 10 ? "0" : "") + d.getHours() + ":" + (d.getMinutes() < 10 ? "0" : "") + d.getMinutes() + ":" + (d.getSeconds() < 10 ? "0" : "") + d.getSeconds();
    }

    onShownChanged: if (shown) capture(); else auto = false

    Timer {
        interval: 30000
        repeat: true
        running: con.shown && con.auto
        onTriggered: con.capture()
    }

    Rectangle {
        id: frame
        x: con.pad
        y: con.pad
        width: parent.width - 2 * con.pad
        height: strip.y - 2 * con.pad
        color: "white"
        border.width: 3 * con.u
        border.color: "black"
        Image {
            id: shot
            anchors.fill: parent
            anchors.margins: 6 * con.u
            fillMode: Image.PreserveAspectFit
            asynchronous: true
            cache: false
            onStatusChanged: if (status === Image.Ready || status === Image.Error) { con.capturing = false; con.captured(); }
        }
        Text {
            anchors.centerIn: parent
            width: parent.width - 80 * con.u
            horizontalAlignment: Text.AlignHCenter
            wrapMode: Text.WordWrap
            visible: shot.status !== Image.Ready
            text: con.capturing ? "Asking the BMC for a capture…" : con.failure !== "" ? "No capture: " + con.failure : "No capture yet."
            font.family: "Noto Serif"
            font.italic: true
            font.pixelSize: 26 * con.u
        }
    }

    Item {
        id: strip
        anchors.bottom: parent.bottom
        width: parent.width
        height: 92 * con.u
        Rectangle { width: parent.width; height: 3 * con.u; color: "black" }
        Text {
            x: con.pad
            anchors.right: row.left
            anchors.rightMargin: 16 * con.u
            anchors.verticalCenter: parent.verticalCenter
            elide: Text.ElideRight
            text: con.capturing ? "Capturing…"
                : con.failure !== "" && shot.status === Image.Ready ? "Kept " + con.clockAt(con.capturedAt) + ", new capture failed: " + con.failure
                : con.capturedAt > 0 ? "Captured " + con.clockAt(con.capturedAt) + (con.auto ? "  ·  every 30 s" : "")
                : ""
            color: "#222"
            font.family: "Noto Mono"
            font.pixelSize: 18 * con.u
        }
        Row {
            id: row
            anchors.right: parent.right
            anchors.rightMargin: con.pad
            anchors.verticalCenter: parent.verticalCenter
            spacing: 10 * con.u
            Btn { unit: con.u; label: "Auto 30 s"; active: con.auto; onTapped: con.auto = !con.auto }
            Btn { unit: con.u; width: 150 * con.u; label: "Capture"; dim: con.capturing; onTapped: con.capture() }
        }
    }
}
