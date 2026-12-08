pragma ComponentBehavior: Bound
import QtQuick 2.15
import net.asivery.AppLoad 1.0
import "Look.js" as Look

// Tailscale for AppLoad. This file owns the state, the exchange with the
// backend, the navigation and the gestures; the other files draw.
//
// Views: home (state of the tablet on the tailnet), login (QR code for
// the phone), peers and peer (devices of the tailnet), exit (exit node
// choice) and settings (preferences, accounts, sign out). Controls live in
// one column on the right edge (Rail.qml), stacked from the bottom, with
// Previous, Next, Back and Close always at the same place.
//
// Messages are JSON objects of AppLoad type 1. Requests carry "op" and a
// "req" number that the backend echoes. Events carry "ev": ready, status
// (a full snapshot, also pushed with req 0 when tailscaled changes state),
// login, done or error. A status served from the backend's cache while
// tailscaled is unreachable carries offline: true; syncedAt is the unix
// time of the snapshot either way.
Rectangle {
    id: root

    // AppLoad contract: emitting close() closes the application, and
    // unloading() is called before the frontend is destroyed.
    signal close

    function unloading() {
        watchdog.stop();
        noticeTimer.stop();
    }

    // Layout scale, 1 on the 1404 px wide screen of the rM2.
    readonly property real s: width > 0 ? Math.max(0.3, width / 1404) : 1

    property alias endpoint: appload

    // home, login, peers, peer, exit or settings.
    property string view: "home"
    property var trail: []
    property int requestId: 0
    property bool backendSeen: false

    // Last snapshot from tailscaled, and the request it answered.
    property var st: ({})
    property int statusReq: 0
    property string error: ""
    // Request number of the action in flight, 0 when none.
    property int actReq: 0
    // Setting key being changed, to show "…" on its toggle.
    property string actKey: ""

    property string loginPhase: "idle"
    property string loginURL: ""
    property string loginError: ""
    property int loginReq: 0

    property var peer: ({})
    property bool onlineOnly: false
    property int page: 0

    property string sheetKind: ""
    property string sheetTitle: ""
    property string sheetDetail: ""
    property var sheetOptions: []
    property var sheetTarget: null
    property string notice: ""

    readonly property bool busy: actReq !== 0
    readonly property bool signedIn: st.state !== undefined && st.loggedIn === true && st.state !== "NeedsLogin"
    readonly property var peerList: onlineOnly ? (st.peers || []).filter(p => p.online) : (st.peers || [])
    // Exit node choice: "None" first, then the devices that offer it.
    readonly property var exitList: [{ id: "", name: "None", none: true }].concat((st.peers || []).filter(p => p.exitOption))
    readonly property var pageItems: view === "peers" ? peerList : (view === "exit" ? exitList : [])
    readonly property int rowHeight: Math.round(112 * s)
    readonly property int rowsFit: Math.max(1, Math.floor((height - Math.round(136 * s)) / rowHeight))
    readonly property int pageCount: Math.max(1, Math.ceil(pageItems.length / rowsFit))
    readonly property bool paged: view === "peers" || view === "exit"
    readonly property bool atFirstPage: !paged || page === 0
    readonly property bool atLastPage: !paged || page + 1 >= pageCount

    anchors.fill: parent
    color: "white"

    function send(payload) {
        requestId += 1;
        payload.req = requestId;
        appload.sendMessage(1, JSON.stringify(payload));
        return requestId;
    }

    function refresh() {
        statusReq = send({ op: "status" });
    }

    // An action changes tailscaled and answers with a fresh status.
    function act(payload, key) {
        actKey = key || "";
        actReq = send(payload);
    }

    function showNotice(text) {
        notice = text;
        noticeTimer.restart();
    }

    function handleMessage(type, contents) {
        if (type !== 1)
            return;
        let ev;
        try {
            ev = JSON.parse(contents);
        } catch (e) {
            return;
        }
        backendSeen = true;
        switch (ev.ev) {
        case "ready":
            refresh();
            break;
        case "status":
            onStatus(ev);
            break;
        case "login":
            onLogin(ev);
            break;
        case "done":
            onDone(ev);
            break;
        case "error":
            onError(ev);
            break;
        }
    }

    function onStatus(ev) {
        // A pushed snapshot (req 0) is always current; an answer older
        // than one already shown is not.
        if (ev.req !== 0 && ev.req < statusReq && ev.req !== actReq)
            return;
        if (ev.req > statusReq)
            statusReq = ev.req;
        if (ev.req === actReq)
            actReq = 0;
        st = ev;
        error = "";
        if (view === "peer") {
            const fresh = (ev.peers || []).filter(p => p.id === peer.id);
            if (fresh.length > 0)
                peer = fresh[0];
        }
        if (page >= pageCount)
            page = pageCount - 1;
        if (view === "login" && signedIn && ev.state === "Running")
            finishLogin();
    }

    function onLogin(ev) {
        if (ev.req !== loginReq)
            return;
        if (ev.state === "url") {
            loginPhase = "url";
            loginURL = ev.url;
        } else if (ev.state === "approval") {
            loginPhase = "approval";
        } else if (ev.state === "done") {
            finishLogin();
        }
    }

    function finishLogin() {
        loginPhase = "idle";
        loginURL = "";
        loginReq = 0;
        if (view === "login") {
            trail = [];
            view = "home";
            showNotice("Signed in.");
        }
    }

    function onDone(ev) {
        if (ev.req === actReq) {
            actReq = 0;
            actKey = "";
        }
        if (ev.op === "suggest") {
            if (ev.message)
                act({ op: "exitnode", id: ev.message });
            else
                showNotice("No exit node to suggest.");
        }
    }

    function onError(ev) {
        if (ev.op === "login") {
            if (ev.req === loginReq) {
                loginError = ev.message;
                loginPhase = "idle";
            }
            return;
        }
        if (ev.req === actReq) {
            actReq = 0;
            actKey = "";
            showNotice(ev.message);
            return;
        }
        if (ev.op === "status" && ev.req === statusReq)
            error = ev.message;
    }

    // Navigation.

    function go(next) {
        trail = trail.concat([{ view: view, page: page }]);
        view = next;
        page = 0;
    }

    function back() {
        if (trail.length === 0) {
            view = "home";
            return;
        }
        const last = trail[trail.length - 1];
        trail = trail.slice(0, -1);
        view = last.view;
        page = last.page;
    }

    function nextPage() {
        if (!atLastPage)
            page += 1;
    }

    function previousPage() {
        if (!atFirstPage)
            page -= 1;
    }

    function startLogin() {
        if (view !== "login")
            go("login");
        loginError = "";
        loginURL = "";
        loginPhase = "waiting";
        loginReq = send({ op: "login" });
    }

    function primary() {
        if (!signedIn || st.state === "NeedsMachineAuth")
            startLogin();
        else if (Look.isUp(st))
            act({ op: "down" });
        else
            act({ op: "up" });
    }

    function openPeer(p) {
        peer = p;
        go("peer");
    }

    function chooseExit(p) {
        if (p.none === true ? !st.exitNode : p.id === st.exitNode)
            return;
        act({ op: "exitnode", id: p.id });
    }

    // Sheets: a question answered from the rail.

    function openSheet(kind, title, detail, options, target) {
        sheetKind = kind;
        sheetTitle = title;
        sheetDetail = detail;
        sheetOptions = options;
        sheetTarget = target;
    }

    function closeSheet() {
        sheetKind = "";
        sheetTarget = null;
    }

    function onSheetChosen(key) {
        const kind = sheetKind;
        const target = sheetTarget;
        closeSheet();
        if (kind === "signout" && key === "yes") {
            act({ op: "logout" });
            trail = [];
            view = "home";
        } else if (kind === "profile" && key === "yes") {
            act({ op: "profile", id: target.id });
        }
    }

    AppLoad {
        id: appload
        applicationID: "tailscale"
        onMessageReceived: (type, contents) => root.handleMessage(type, contents)
    }

    // AppLoad drops what the frontend sends before the backend connected:
    // ask again until something comes back.
    Timer {
        id: watchdog
        interval: 2000
        repeat: true
        running: !root.backendSeen
        onTriggered: root.refresh()
    }

    Timer {
        id: noticeTimer
        interval: 5000
        onTriggered: root.notice = ""
    }

    Item {
        id: content
        anchors.left: parent.left
        anchors.right: rail.left
        height: parent.height

        Home {
            anchors.fill: parent
            visible: root.view === "home"
            s: root.s
            st: root.st
            error: root.error
            busy: root.busy
        }

        Login {
            anchors.fill: parent
            visible: root.view === "login"
            s: root.s
            phase: root.loginPhase
            url: root.loginURL
            error: root.loginError
        }

        // Devices and exit nodes: one page of rows.
        Item {
            anchors.fill: parent
            visible: root.paged

            TitleBar {
                id: listBar
                width: parent.width
                s: root.s
                title: root.view === "exit" ? "Exit node" : "Devices"
                subtitle: {
                    if (root.view === "exit")
                        return root.st.userspace === true ? "Userspace networking: only traffic sent through tailscaled uses it" : "Traffic to the internet leaves through the chosen device";
                    const all = (root.st.peers || []).length;
                    const on = (root.st.peers || []).filter(p => p.online).length;
                    return on + " online of " + all + (root.onlineOnly ? " · online only" : "");
                }
                aside: root.busy ? "Working…" : "Page " + (root.page + 1) + " / " + root.pageCount
            }

            Column {
                anchors.top: listBar.bottom
                anchors.topMargin: Math.round(8 * root.s)
                width: parent.width

                Repeater {
                    model: root.pageItems.slice(root.page * root.rowsFit, (root.page + 1) * root.rowsFit)

                    PeerRow {
                        required property var modelData
                        required property int index
                        objectName: "row-" + index
                        width: parent.width
                        s: root.s
                        peer: modelData
                        meta: modelData.none === true ? "Traffic to the internet leaves from the tablet itself" : ""
                        marked: root.view === "exit" && (modelData.none === true ? !root.st.exitNode : modelData.id === root.st.exitNode)
                        onTapped: root.view === "exit" ? root.chooseExit(modelData) : root.openPeer(modelData)
                    }
                }
            }

            Text {
                anchors.centerIn: parent
                width: parent.width - Math.round(120 * root.s)
                horizontalAlignment: Text.AlignHCenter
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
                visible: root.pageItems.length === 0
                text: root.signedIn ? "No device to show." : "Sign in to see the devices of the tailnet."
                font.family: "Noto Sans"
                font.pixelSize: Math.round(34 * root.s)
            }
        }

        // One device.
        Item {
            anchors.fill: parent
            visible: root.view === "peer"

            TitleBar {
                id: peerBar
                width: parent.width
                s: root.s
                title: root.peer.name || ""
                subtitle: root.peer.dns || ""
                aside: root.peer.online ? "Online" : "Offline"
            }

            Facts {
                anchors.top: peerBar.bottom
                anchors.topMargin: Math.round(48 * root.s)
                x: Math.round(48 * root.s)
                width: parent.width - 2 * x
                s: root.s
                rows: Look.peerFacts(root.peer)
            }
        }

        // Preferences and accounts.
        Item {
            anchors.fill: parent
            visible: root.view === "settings"

            TitleBar {
                id: setBar
                width: parent.width
                s: root.s
                title: "Settings"
                subtitle: root.st.account || ""
                aside: root.busy ? "Working…" : ""
            }

            Column {
                anchors.top: setBar.bottom
                anchors.topMargin: Math.round(8 * root.s)
                width: parent.width

                Repeater {
                    model: [
                        { key: "routeAll", title: "Use subnet routes", detail: "Reach the networks other devices advertise, such as a home LAN." },
                        { key: "corpDNS", title: "Use Tailscale DNS", detail: "MagicDNS names and the tailnet's DNS settings." },
                        { key: "lanAccess", title: "Local network with an exit node", detail: "Keep reaching the local network while an exit node is in use." },
                        { key: "ssh", title: "Tailscale SSH", detail: "Let the tailnet's SSH rules open shells on the tablet." },
                        { key: "shieldsUp", title: "Block incoming connections", detail: "The tablet can reach the tailnet but no device can reach it." }
                    ]

                    Toggle {
                        required property var modelData
                        objectName: "pref-" + modelData.key
                        width: parent.width
                        s: root.s
                        title: modelData.title
                        detail: modelData.detail
                        on: root.st.prefs ? root.st.prefs[modelData.key] === true : false
                        busy: root.busy && root.actKey === modelData.key
                        enabled: root.signedIn && !root.busy
                        onTapped: root.act({ op: "pref", key: modelData.key, value: !on }, modelData.key)
                    }
                }

                Text {
                    x: Math.round(32 * root.s)
                    topPadding: Math.round(36 * root.s)
                    bottomPadding: Math.round(12 * root.s)
                    visible: (root.st.profiles || []).length > 0
                    text: "Accounts"
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round(32 * root.s)
                }

                Repeater {
                    model: root.st.profiles || []

                    PeerRow {
                        required property var modelData
                        required property int index
                        objectName: "profile-" + index
                        width: parent.width
                        s: root.s
                        peer: ({ name: modelData.account || "Unnamed account", online: true })
                        meta: modelData.tailnet + (modelData.current ? " · in use" : " · tap to switch")
                        marked: modelData.current
                        onTapped: {
                            if (!modelData.current)
                                root.openSheet("profile", "Switch to " + (modelData.account || "this account") + "?", "The tablet leaves " + (root.st.tailnet || "the current tailnet") + " and joins " + modelData.tailnet + ".", [{ key: "yes", label: "Switch" }], modelData);
                        }
                    }
                }
            }
        }

        Rectangle {
            objectName: "notice"
            visible: root.notice !== ""
            anchors.bottom: parent.bottom
            anchors.bottomMargin: Math.round(40 * root.s)
            anchors.horizontalCenter: parent.horizontalCenter
            width: Math.min(parent.width - Math.round(80 * root.s), noticeText.implicitWidth + Math.round(64 * root.s))
            height: noticeText.implicitHeight + Math.round(36 * root.s)
            radius: Math.round(20 * root.s)
            color: "black"

            Text {
                id: noticeText
                anchors.centerIn: parent
                width: Math.min(implicitWidth, content.width - Math.round(140 * root.s))
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
                text: root.notice
                color: "white"
                font.family: "Noto Sans"
                font.pixelSize: Math.round(28 * root.s)
            }
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: root.s

        // Home.
        RailButton {
            objectName: "primaryButton"
            visible: root.view === "home"
            s: root.s
            selected: true
            text: {
                if (root.st.state === undefined)
                    return "Connect";
                if (!root.signedIn || root.st.state === "NeedsMachineAuth")
                    return "Sign in";
                return Look.isUp(root.st) ? "Disconnect" : "Connect";
            }
            textSize: 24
            enabled: root.st.state !== undefined && !root.busy
            onClicked: root.primary()
        }
        RailButton {
            objectName: "devicesButton"
            visible: root.view === "home"
            s: root.s
            caption: "Devices"
            value: (root.st.peers || []).length > 0 ? String((root.st.peers || []).filter(p => p.online).length) + " on" : ""
            enabled: root.signedIn
            onClicked: root.go("peers")
        }
        RailButton {
            objectName: "exitButton"
            visible: root.view === "home"
            s: root.s
            caption: "Exit node"
            value: root.st.exitNode ? (root.st.exitNodeName || "On") : "None"
            enabled: root.signedIn
            onClicked: root.go("exit")
        }
        RailButton {
            objectName: "settingsButton"
            visible: root.view === "home"
            s: root.s
            text: "Settings"
            enabled: root.st.state !== undefined
            onClicked: root.go("settings")
        }

        // Sign-in.
        RailButton {
            objectName: "loginButton"
            visible: root.view === "login"
            s: root.s
            selected: true
            text: root.loginPhase === "url" ? "New link" : "Sign in"
            enabled: root.loginPhase !== "waiting"
            onClicked: root.startLogin()
        }

        // Devices.
        RailButton {
            objectName: "filterButton"
            visible: root.view === "peers"
            s: root.s
            caption: "Show"
            value: root.onlineOnly ? "Online" : "All"
            onClicked: {
                root.onlineOnly = !root.onlineOnly;
                root.page = 0;
            }
        }

        // One device.
        RailButton {
            objectName: "useExitButton"
            visible: root.view === "peer" && root.peer.exitOption === true
            s: root.s
            text: root.peer.id === root.st.exitNode ? "Stop exit" : "Use as exit"
            textSize: 24
            enabled: !root.busy
            onClicked: root.act({ op: "exitnode", id: root.peer.id === root.st.exitNode ? "" : root.peer.id })
        }

        // Exit node.
        RailButton {
            objectName: "suggestButton"
            visible: root.view === "exit"
            s: root.s
            text: "Suggested"
            enabled: !root.busy && root.exitList.length > 1
            onClicked: root.act({ op: "suggest" })
        }

        // Settings.
        RailButton {
            objectName: "signOutButton"
            visible: root.view === "settings"
            s: root.s
            text: "Sign out"
            enabled: root.signedIn && !root.busy
            onClicked: root.openSheet("signout", "Sign out of Tailscale?", "The tablet leaves the tailnet. Signing in again needs the phone.", [{ key: "yes", label: "Sign out" }], null)
        }

        // Always at the same place.
        RailButton {
            objectName: "refreshButton"
            visible: root.view !== "login"
            s: root.s
            text: "Refresh"
            onClicked: root.refresh()
        }
        RailButton {
            objectName: "previousPage"
            visible: root.paged
            s: root.s
            text: "Previous"
            enabled: !root.atFirstPage
            onClicked: root.previousPage()
        }
        RailButton {
            objectName: "nextPage"
            visible: root.paged
            s: root.s
            text: "Next"
            enabled: !root.atLastPage
            onClicked: root.nextPage()
        }
        RailButton {
            objectName: "backButton"
            visible: root.view !== "home"
            s: root.s
            text: "Back"
            onClicked: root.back()
        }
        RailButton {
            objectName: "closeButton"
            s: root.s
            text: "Close"
            onClicked: root.close()
        }
    }

    Sheet {
        anchors.fill: parent
        visible: root.sheetKind !== ""
        s: root.s
        title: root.sheetTitle
        detail: root.sheetDetail
        options: root.sheetOptions
        onChosen: key => root.onSheetChosen(key)
        onCancelled: root.closeSheet()
    }

    SwipeArea {
        anchors.fill: parent
        visible: root.sheetKind === ""
        enabled: root.sheetKind === ""
        onSwipedLeft: root.nextPage()
        onSwipedRight: {
            if (root.atFirstPage && root.view !== "home")
                root.back();
            else
                root.previousPage();
        }
        onDragged: distance => {
            if (Math.abs(distance) < 150)
                return;
            if (distance > 0)
                root.nextPage();
            else
                root.previousPage();
        }
        onSwipedUpFromBottom: root.close()
    }
}
