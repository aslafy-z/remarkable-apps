import QtQuick

// Tailscale state at the end of the home strip; a tap opens the Tailscale
// application. The state comes from a JSON file that a systemd timer writes
// once a minute (`entry cli home`, from remarkable-tailscale), because QML
// cannot reach the LocalAPI socket of tailscaled. The badge stays hidden
// while that file is missing or unreadable.
Item {
    id: badge
    objectName: "tailscaleBadge"

    property var host: null
    property url statusUrl: "file:///run/appload-home/tailscale.json"
    // A file older than this means the timer stopped (or the tablet slept).
    property int staleAfter: 180
    // Polls only while the badge is on screen.
    property bool active: visible

    property var status: null
    readonly property bool available: status !== null
    property bool stale: false

    readonly property string stateLabel: {
        if (!status) {
            return "";
        }
        switch (status.state) {
        case "Running": return "Connecté";
        case "Stopped": return "Arrêté";
        case "NeedsLogin": return "Connexion requise";
        case "NeedsMachineAuth": return "Approbation requise";
        case "Starting": return "Démarrage…";
        case "Down": return "Service arrêté";
        default: return status.state;
        }
    }
    readonly property string detailLabel: {
        if (!status) {
            return "";
        }
        if (stale) {
            return "État non mis à jour";
        }
        if (status.lab === true) {
            return "Labo joignable";
        }
        if (status.lab === false) {
            return "Labo injoignable";
        }
        return "";
    }

    function application() {
        const apps = host ? host.applications : [];
        for (let i = 0; i < apps.length; i++) {
            if (apps[i].id === "tailscale") {
                return apps[i];
            }
        }
        return null;
    }

    function refresh() {
        const xhr = new XMLHttpRequest();
        xhr.onreadystatechange = function () {
            if (xhr.readyState !== XMLHttpRequest.DONE) {
                return;
            }
            let parsed = null;
            try {
                parsed = xhr.responseText ? JSON.parse(xhr.responseText) : null;
            } catch (e) {
                parsed = null;
            }
            badge.status = parsed && typeof parsed.state === "string" ? parsed : null;
            badge.stale = badge.status !== null
                          && Date.now() / 1000 - badge.status.time > badge.staleAfter;
        };
        xhr.open("GET", statusUrl);
        xhr.send();
    }

    onActiveChanged: if (active) refresh()
    Component.onCompleted: refresh()

    Timer {
        interval: 30000
        repeat: true
        running: badge.active
        onTriggered: badge.refresh()
    }

    // Separator from the application list.
    Rectangle {
        anchors.left: parent.left
        anchors.verticalCenter: parent.verticalCenter
        width: 2
        height: parent.height - 48
        color: "black"
    }

    Rectangle {
        anchors.fill: parent
        anchors.margins: 12
        anchors.leftMargin: 14
        radius: 12
        color: "white"
        border.color: "black"
        border.width: tap.pressed ? 4 : 0
    }

    Column {
        anchors.verticalCenter: parent.verticalCenter
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.leftMargin: 32
        anchors.rightMargin: 16
        spacing: 6

        Row {
            spacing: 12

            // Filled when connected, hollow otherwise.
            Rectangle {
                objectName: "tailscaleBadgeDot"
                anchors.verticalCenter: parent.verticalCenter
                width: 22
                height: 22
                radius: 11
                border.color: "black"
                border.width: 3
                color: badge.status && badge.status.state === "Running" && !badge.stale ? "black" : "white"
            }

            Text {
                font.pixelSize: 26
                font.bold: true
                color: "black"
                text: "Tailscale"
            }
        }

        Text {
            objectName: "tailscaleBadgeState"
            width: parent.width
            elide: Text.ElideRight
            font.pixelSize: 22
            color: "black"
            text: badge.stateLabel
        }

        Text {
            objectName: "tailscaleBadgeTailnet"
            width: parent.width
            visible: text !== ""
            elide: Text.ElideRight
            font.pixelSize: 22
            color: "black"
            text: badge.status && badge.status.tailnet ? badge.status.tailnet : ""
        }

        Text {
            objectName: "tailscaleBadgeDetail"
            width: parent.width
            visible: text !== ""
            elide: Text.ElideRight
            font.pixelSize: 22
            color: "black"
            text: badge.detailLabel
        }
    }

    MouseArea {
        id: tap
        anchors.fill: parent
        onClicked: {
            const app = badge.application();
            if (app) {
                badge.host.launch(app);
            }
        }
    }
}
