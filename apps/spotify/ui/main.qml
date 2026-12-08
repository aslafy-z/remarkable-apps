pragma ComponentBehavior: Bound
import QtQuick 2.15
import net.asivery.AppLoad 1.0

// Spotify for AppLoad: a remote for the user's Spotify Connect devices and
// a discovery of artists close to theirs. The backend talks to Spotify,
// MusicBrainz and ListenBrainz; this file only draws and asks.
//
// Views: lecture (now playing and queue), discover, library (playlists,
// albums, liked tracks), page (artist, album or playlist, stacked for
// Back) and pair (not signed in). A long press on a row opens its menu in
// a panel over the lower part of the view, with its actions in the rail.
// Every control is in the rail on the right edge, stacked from the bottom;
// swipes turn pages, a swipe up from the bottom edge closes the app.
//
// Messages are JSON objects of AppLoad type 1. Requests carry "op" and a
// "req" number that the answer echoes. Events carry "ev": ready, hello,
// player, queue, devices, list, similar, discover (also pushed with req 0
// while it computes), done, error.
Rectangle {
    id: root

    // AppLoad contract: emitting close() closes the application, and
    // unloading() is called before the frontend is destroyed.
    signal close

    function unloading() {
        watchdog.stop();
        poll.stop();
        noticeTimer.stop();
    }

    // Layout scale, 1 on the 1404 px wide screen of the rM2.
    readonly property real s: width > 0 ? Math.max(0.3, width / 1404) : 1

    property alias endpoint: appload

    property int requestId: 0
    property bool backendSeen: false
    property int helloReq: 0
    property bool paired: true
    property string user: ""

    property string view: "lecture"
    // The top view a detail page returns to once the stack is empty.
    property string topView: "lecture"
    property string libKind: "playlists"
    // Keys of the open detail pages, the last one in front.
    property var stack: []
    // Lists by key ("lib:albums", "artist:<id>", ...): {req, title, sub,
    // ctx, rows, total, next, note, loading, page, more}.
    property var lists: ({})

    property var player: null
    property string playerJson: ""
    property bool playerLoaded: false
    property int playerSeen: 0
    property string idleMessage: "Rien ne joue : ouvre Spotify sur le téléphone"
    property var queueRows: []
    property int queueReq: 0
    property string queueFor: ""
    property int devicesReq: 0

    property var disc: ({ rows: [], done: 0, total: 0, running: false, at: 0 })
    property int discPage: 0

    // Open long-press menu or device picker: {title, facts, text, options:
    // [{key, label, selected}], row}.
    property var menu: null
    property string notice: ""

    readonly property var shownList: {
        if (view === "library")
            return lists["lib:" + libKind] || null;
        if (view === "page" && stack.length > 0)
            return lists[stack[stack.length - 1]] || null;
        return null;
    }
    readonly property var pageKind: view === "page" && stack.length > 0 ? stack[stack.length - 1].split(":")[0] : ""

    anchors.fill: parent
    color: "white"

    function send(payload) {
        requestId += 1;
        payload.req = requestId;
        appload.sendMessage(1, JSON.stringify(payload));
        return requestId;
    }

    function hello() {
        helloReq = send({ op: "hello" });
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
            hello();
            break;
        case "hello":
            onHello(ev);
            break;
        case "player":
            onPlayer(ev);
            break;
        case "queue":
            if (ev.req === queueReq)
                queueRows = ev.rows || [];
            break;
        case "devices":
            if (ev.req === devicesReq)
                showDevices(ev.list || []);
            break;
        case "list":
            onList(ev);
            break;
        case "similar":
            onSimilar(ev);
            break;
        case "discover":
            onDiscover(ev);
            break;
        case "done":
            showNotice(ev.message);
            break;
        case "error":
            onError(ev);
            break;
        }
    }

    function onHello(ev) {
        if (ev.req !== helloReq)
            return;
        paired = ev.paired;
        user = ev.user || "";
        if (!paired) {
            view = "pair";
            return;
        }
        if (view === "pair")
            view = "lecture";
        if (view === "lecture")
            pollPlayer();
    }

    function onPlayer(ev) {
        if (ev.req < playerSeen)
            return;
        playerSeen = ev.req;
        playerLoaded = true;
        const json = JSON.stringify(ev.p);
        // Redraw only on change: a paused track polls equal.
        if (json === playerJson)
            return;
        playerJson = json;
        player = ev.p;
        idleMessage = "Rien ne joue : ouvre Spotify sur le téléphone";
        const uri = player ? player.uri : "";
        if (uri !== queueFor) {
            queueFor = uri;
            if (uri !== "")
                queueReq = send({ op: "queue" });
            else
                queueRows = [];
        }
    }

    function onError(ev) {
        if (ev.code === "unpaired") {
            paired = false;
            view = "pair";
            menu = null;
            return;
        }
        if (ev.op === "devices" && ev.req === devicesReq) {
            devicesReq = 0;
            menu = null;
        }
        if (ev.op === "player" && ev.code === "nodevice") {
            playerLoaded = true;
            player = null;
            playerJson = "null";
            return;
        }
        if (ev.op === "queue")
            return;
        const key = listKeyOfReq(ev.req);
        if (key !== "")
            patchList(key, { loading: false, more: false, error: ev.message });
        showNotice(ev.message);
    }

    function listKeyOfReq(req) {
        for (const k in lists) {
            if (lists[k].req === req)
                return k;
        }
        return "";
    }

    // Lists.

    function patchList(key, patch) {
        const next = Object.assign({}, lists);
        next[key] = Object.assign({}, lists[key] || {}, patch);
        lists = next;
    }

    function loadList(key, payload) {
        const req = send(payload);
        patchList(key, { req: req, firstReq: req, title: "", sub: "", ctx: "", rows: [], total: 0, next: -1, note: "", loading: true, more: false, page: 0, error: "" });
    }

    function onList(ev) {
        const l = lists[ev.key];
        if (!l || l.req !== ev.req)
            return;
        const append = ev.offset > 0;
        const rows = append ? l.rows.concat(ev.rows || []) : (ev.rows || []);
        const patch = { rows: rows, total: ev.total, next: ev.next, note: ev.note || "", loading: false, more: false };
        if (!append) {
            patch.title = ev.title || l.title || "";
            patch.sub = ev.sub || "";
            patch.ctx = ev.ctx || "";
        } else if (l.more) {
            patch.page = l.page + 1;
        }
        patchList(ev.key, patch);
    }

    function onSimilar(ev) {
        const l = lists[ev.key];
        if (!l || l.firstReq !== ev.req)
            return;
        let rows = ev.rows || [];
        if (rows.length <= 1)
            rows = rows.concat([{ k: "head", t: "Aucun artiste proche trouvé" }]);
        patchList(ev.key, { rows: l.rows.concat(rows) });
    }

    function libKey(kind) {
        return "lib:" + kind;
    }

    function setLib(kind) {
        menu = null;
        const again = view === "library" && libKind === kind;
        libKind = kind;
        setView("library");
        if (again || !lists[libKey(kind)])
            loadList(libKey(kind), { op: "library", kind: kind });
    }

    // title shows while the page loads.
    function openPage(kind, id, title) {
        if (!id)
            return;
        menu = null;
        const key = kind + ":" + id;
        if (view !== "page")
            topView = view;
        stack = stack.concat([key]);
        view = "page";
        if (!lists[key] || lists[key].error) {
            loadList(key, { op: kind, id: id });
            patchList(key, { title: title || "" });
        }
    }

    function setView(v) {
        menu = null;
        stack = [];
        view = v;
        if (v === "lecture")
            pollPlayer();
        if (v === "discover")
            send({ op: "discover" });
        if (v === "library" && !lists[libKey(libKind)])
            loadList(libKey(libKind), { op: "library", kind: libKind });
    }

    // Lecture.

    function pollPlayer() {
        if (paired && backendSeen)
            send({ op: "player" });
    }

    function control(act, val) {
        const payload = { op: "ctl", act: act };
        if (val !== undefined)
            payload.val = String(val);
        send(payload);
    }

    function volume(delta) {
        if (player && player.volume >= 0)
            control("volume", Math.max(0, Math.min(100, player.volume + delta)));
    }

    function nextRepeat() {
        const order = ["off", "context", "track"];
        const cur = player ? order.indexOf(player.repeat) : 0;
        control("repeat", order[(Math.max(0, cur) + 1) % 3]);
    }

    readonly property string repeatLabel: !player ? "" : (player.repeat === "context" ? "tout" : (player.repeat === "track" ? "titre" : "non"))

    function askDevices() {
        devicesReq = send({ op: "devices" });
        menu = { title: "Appareils", facts: [], text: "Recherche des appareils…", options: [], row: null };
    }

    function showDevices(list) {
        devicesReq = 0;
        const options = list.map(d => ({ key: "dev:" + d.id, label: d.name, selected: d.active }));
        const facts = list.map(d => [d.active ? "Actif" : d.type, d.name + (d.vol >= 0 ? " · volume " + d.vol + " %" : "")]);
        menu = {
            title: "Appareils",
            facts: facts,
            text: list.length === 0 ? "Aucun appareil : ouvre Spotify sur le téléphone, puis Appareils à nouveau." : "Touche un appareil pour y envoyer la lecture.",
            options: options.slice(0, 8),
            row: null
        };
    }

    function playRow(row) {
        if (row.k !== "track")
            return;
        if (!row.ctx && !row.uri)
            return;
        const p = { op: "play" };
        if (row.ctx)
            p.ctx = row.ctx;
        if (row.uri)
            p.uri = row.uri;
        playerSeen = send(p);
        showNotice("Lecture : " + row.t);
    }

    function tapRow(row) {
        if (row.k === "track") {
            if (row.ctx)
                playRow(row);
            else
                openMenu(row);
        } else if (row.k === "album" || row.k === "artist" || row.k === "playlist") {
            openPage(row.k, row.id, row.t);
        }
    }

    // Menu.

    function openMenu(row) {
        if (!row || row.k === "head")
            return;
        const o = [];
        const facts = [];
        if (row.k === "track") {
            if (row.ctx || (row.uri && view !== "lecture"))
                o.push({ key: "play", label: "Lire" });
            o.push({ key: "enqueue", label: "Ajouter à la file" });
            o.push({ key: "save", label: "Liker" });
            if (row.ar)
                o.push({ key: "artist", label: "Voir l'artiste" });
            if (row.al)
                o.push({ key: "album", label: "Voir l'album" });
            facts.push(["Artiste", row.s || ""]);
            if (row.aln)
                facts.push(["Album", row.aln]);
            if (row.a)
                facts.push(["Durée", row.a]);
        } else {
            o.push({ key: "open", label: "Ouvrir" });
            o.push({ key: "playctx", label: "Lire" });
            o.push({ key: "save", label: row.k === "artist" ? "Suivre" : "Enregistrer" });
            if (row.k === "album" && row.ar)
                o.push({ key: "artist", label: "Voir l'artiste" });
            if (row.s)
                facts.push([row.k === "artist" ? "" : (row.k === "playlist" ? "Par" : "Artiste"), row.s]);
            if (row.a)
                facts.push([row.k === "album" ? "Année" : (row.k === "artist" ? "Genre" : "Titres"), row.a]);
        }
        menu = { title: row.t, facts: facts, text: row.lk ? "Spotify ne donne pas les titres de cette playlist." : "", options: o, row: row };
    }

    function choose(key) {
        const m = menu;
        menu = null;
        if (!m)
            return;
        if (key.indexOf("dev:") === 0) {
            playerSeen = send({ op: "transfer", id: key.slice(4) });
            return;
        }
        const row = m.row;
        switch (key) {
        case "play":
            playRow(row);
            break;
        case "playctx":
            playerSeen = send({ op: "play", ctx: row.uri });
            showNotice("Lecture : " + row.t);
            break;
        case "enqueue":
            send({ op: "enqueue", uri: row.uri });
            break;
        case "save":
            send({ op: "save", uri: row.uri });
            break;
        case "artist":
            openPage("artist", row.ar, row.an);
            break;
        case "album":
            openPage("album", row.al, row.aln);
            break;
        case "open":
            openPage(row.k, row.id, row.t);
            break;
        }
    }

    function nowRow() {
        if (!player)
            return null;
        return { k: "track", uri: player.uri, t: player.title, s: player.artist, ar: player.artistId || "", al: player.albumId || "", aln: player.album };
    }

    // Pages.

    readonly property int pageCount: {
        if (view === "discover")
            return discList.pageCount;
        if (shownList)
            return Math.max(listView.pageCount, 1);
        return 1;
    }
    readonly property int currentPage: view === "discover" ? discPage : (shownList ? shownList.page || 0 : 0)
    readonly property bool canMore: shownList !== null && shownList.next >= 0
    readonly property bool canPrevious: menu === null && currentPage > 0
    readonly property bool canNext: menu === null && (currentPage + 1 < pageCount || (canMore && !shownList.more))
    readonly property bool canBack: menu !== null || view === "page"

    function setPage(p) {
        if (view === "discover")
            discPage = p;
        else if (shownList)
            patchList(view === "library" ? libKey(libKind) : stack[stack.length - 1], { page: p });
    }

    function next() {
        if (!canNext)
            return;
        if (currentPage + 1 < pageCount) {
            setPage(currentPage + 1);
            return;
        }
        const key = view === "library" ? libKey(libKind) : stack[stack.length - 1];
        const l = shownList;
        const parts = key.split(":");
        const payload = parts[0] === "lib" ? { op: "library", kind: parts[1] } : { op: parts[0], id: parts[1] };
        payload.offset = l.next;
        const req = send(payload);
        patchList(key, { req: req, more: true });
    }

    function previous() {
        if (canPrevious)
            setPage(currentPage - 1);
    }

    function back() {
        if (menu !== null) {
            menu = null;
            return;
        }
        if (view !== "page")
            return;
        const rest = stack.slice(0, -1);
        if (rest.length === 0) {
            stack = [];
            view = topView;
            if (view === "lecture")
                pollPlayer();
        } else {
            stack = rest;
        }
    }

    function onDiscover(ev) {
        const d = { rows: ev.rows || [], done: ev.done, total: ev.total, running: ev.running, at: ev.at, error: ev.error || "" };
        if (JSON.stringify(d) === JSON.stringify(disc))
            return;
        disc = d;
        if (discPage >= discList.pageCount)
            discPage = 0;
    }

    function discLine() {
        if (disc.running)
            return "Calcul en cours : " + disc.done + " / " + disc.total + " de tes artistes lus";
        if (disc.error)
            return "Échec : " + disc.error;
        if (disc.at > 0) {
            const d = new Date(disc.at * 1000);
            return disc.rows.length + " artistes · calculé le " + d.getDate() + "/" + (d.getMonth() + 1) + " à " + d.getHours() + "h" + (d.getMinutes() < 10 ? "0" : "") + d.getMinutes();
        }
        return "";
    }

    AppLoad {
        id: appload
        applicationID: "spotify"
        onMessageReceived: (type, contents) => root.handleMessage(type, contents)
    }

    // AppLoad drops what the frontend sends before the backend connected:
    // ask again until something comes back.
    Timer {
        id: watchdog
        interval: 2000
        repeat: true
        running: !root.backendSeen
        onTriggered: root.hello()
    }

    // The player is read every 5 s, only while Lecture is in front.
    Timer {
        id: poll
        interval: 5000
        repeat: true
        running: root.backendSeen && root.paired && root.view === "lecture" && root.menu === null
        onTriggered: root.pollPlayer()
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

        TitleBar {
            id: bar
            width: parent.width
            s: root.s
            title: {
                switch (root.view) {
                case "lecture":
                    return "Lecture";
                case "discover":
                    return "Découvrir";
                case "library":
                    return "Bibliothèque · " + ({ playlists: "Playlists", albums: "Albums", tracks: "Titres likés" })[root.libKind];
                case "page":
                    return root.shownList && root.shownList.title ? root.shownList.title : "Chargement…";
                }
                return "Spotify";
            }
            subtitle: {
                switch (root.view) {
                case "lecture":
                    return root.player ? "Sur " + root.player.device + (root.user ? " · " + root.user : "") : (root.user ? "Compte " + root.user : "");
                case "discover":
                    return root.discLine();
                case "library":
                    return root.shownList && !root.shownList.loading ? root.shownList.total + " au total" : "";
                case "page":
                    return root.shownList ? ({ artist: "Artiste", album: "Album", playlist: "Playlist" })[root.pageKind] + (root.shownList.sub ? " · " + root.shownList.sub : "") : "";
                }
                return "";
            }
            aside: {
                if (root.shownList && (root.shownList.loading || root.shownList.more))
                    return "Chargement…";
                if (root.pageCount > 1)
                    return "Page " + (root.currentPage + 1) + " / " + root.pageCount + (root.canMore ? "+" : "");
                return "";
            }
        }

        Item {
            id: body
            anchors.top: bar.bottom
            anchors.bottom: parent.bottom
            width: parent.width

            NowPlaying {
                objectName: "nowPlaying"
                anchors.fill: parent
                visible: root.view === "lecture"
                s: root.s
                player: root.player
                loaded: root.playerLoaded
                message: root.idleMessage
                queue: root.queueRows
                onTitleTapped: root.openMenu(root.nowRow())
                onArtistTapped: {
                    if (root.player)
                        root.openPage("artist", root.player.artistId, root.player.artist.split(", ")[0]);
                }
                onAlbumTapped: {
                    if (root.player)
                        root.openPage("album", root.player.albumId, root.player.album);
                }
                onQueueTapped: row => root.openMenu(row)
            }

            RowList {
                id: discList
                objectName: "discoverList"
                anchors.fill: parent
                anchors.topMargin: Math.round(8 * root.s)
                visible: root.view === "discover"
                s: root.s
                rows: root.disc.rows
                page: root.discPage
                empty: root.disc.running ? "Recherche d'artistes proches des tiens…\nLa première fois prend une minute environ." : (root.disc.error ? root.disc.error : "Aucun artiste proche trouvé.")
                onTapped: row => root.tapRow(row)
                onHeld: row => root.openMenu(row)
            }

            Text {
                id: note
                objectName: "noteText"
                x: Math.round(32 * root.s)
                y: Math.round(16 * root.s)
                width: parent.width - 2 * x
                visible: (root.view === "library" || root.view === "page") && text !== ""
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
                text: root.shownList ? root.shownList.note || "" : ""
                font.family: "Noto Sans"
                font.pixelSize: Math.round(26 * root.s)
            }

            RowList {
                id: listView
                objectName: "listView"
                anchors.top: note.visible ? note.bottom : parent.top
                anchors.topMargin: Math.round((note.visible ? 24 : 8) * root.s)
                anchors.bottom: parent.bottom
                width: parent.width
                visible: root.view === "library" || root.view === "page"
                s: root.s
                rows: root.shownList ? root.shownList.rows : []
                page: root.shownList ? root.shownList.page || 0 : 0
                empty: {
                    const l = root.shownList;
                    if (!l || l.loading)
                        return "Chargement…";
                    if (l.error)
                        return l.error;
                    return l.note ? "" : "Rien ici.";
                }
                onTapped: row => root.tapRow(row)
                onHeld: row => root.openMenu(row)
            }

            Column {
                objectName: "pairScreen"
                visible: root.view === "pair"
                x: Math.round(48 * root.s)
                y: Math.round(48 * root.s)
                width: parent.width - 2 * x
                spacing: Math.round(28 * root.s)

                Text {
                    width: parent.width
                    wrapMode: Text.Wrap
                    text: "Tablette non associée à Spotify"
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round(40 * root.s)
                }
                Text {
                    width: parent.width
                    wrapMode: Text.Wrap
                    textFormat: Text.PlainText
                    lineHeight: 1.2
                    text: "Sur le PC, dans le dossier remarkable-spotify, la tablette branchée en USB :\n\n1.  mise run pair\n     connexion à Spotify dans le navigateur du PC\n\n2.  mise run push-token\n     envoie le jeton à la tablette et l'efface du PC\n\nPuis touche « Réessayer »."
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(30 * root.s)
                }
            }

            DetailPanel {
                objectName: "menuPanel"
                visible: root.menu !== null
                anchors.bottom: parent.bottom
                width: parent.width
                height: Math.round(parent.height * 0.45)
                s: root.s
                title: root.menu ? root.menu.title : ""
                facts: root.menu ? root.menu.facts : []
                text: root.menu ? root.menu.text : ""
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

        // Menu or device picker: its actions replace the view's buttons.
        Repeater {
            model: root.menu ? root.menu.options : []

            RailButton {
                required property var modelData
                objectName: "option-" + modelData.key
                s: root.s
                text: modelData.label
                textSize: modelData.label.length > 12 ? 20 : 24
                selected: modelData.selected === true
                onClicked: root.choose(modelData.key)
            }
        }

        // Lecture.
        RailButton {
            objectName: "devicesButton"
            visible: root.menu === null && root.view === "lecture"
            s: root.s
            text: "Appareils"
            textSize: 24
            onClicked: root.askDevices()
        }
        RailButton {
            objectName: "repeatButton"
            visible: root.menu === null && root.view === "lecture"
            enabled: root.player !== null
            s: root.s
            caption: "Répéter"
            value: root.repeatLabel || "non"
            onClicked: root.nextRepeat()
        }
        RailButton {
            objectName: "shuffleButton"
            visible: root.menu === null && root.view === "lecture"
            enabled: root.player !== null
            s: root.s
            caption: "Aléatoire"
            value: root.player && root.player.shuffle ? "oui" : "non"
            onClicked: root.control("shuffle", !(root.player && root.player.shuffle))
        }
        Row {
            visible: root.menu === null && root.view === "lecture"
            spacing: Math.round(12 * root.s)

            RailButton {
                objectName: "volumeDownButton"
                width: Math.round(78 * root.s)
                enabled: root.player !== null && root.player.volume >= 0
                s: root.s
                text: "Vol−"
                textSize: 22
                onClicked: root.volume(-10)
            }
            RailButton {
                objectName: "volumeUpButton"
                width: Math.round(78 * root.s)
                enabled: root.player !== null && root.player.volume >= 0
                s: root.s
                text: "Vol+"
                textSize: 22
                onClicked: root.volume(10)
            }
        }
        Row {
            visible: root.menu === null && root.view === "lecture"
            spacing: Math.round(12 * root.s)

            RailButton {
                objectName: "previousTrackButton"
                width: Math.round(78 * root.s)
                enabled: root.player !== null
                s: root.s
                text: "«"
                textSize: 44
                onClicked: root.control("previous")
            }
            RailButton {
                objectName: "nextTrackButton"
                width: Math.round(78 * root.s)
                enabled: root.player !== null
                s: root.s
                text: "»"
                textSize: 44
                onClicked: root.control("next")
            }
        }
        RailButton {
            objectName: "playButton"
            visible: root.menu === null && root.view === "lecture"
            enabled: root.player !== null
            s: root.s
            text: root.player && root.player.playing ? "Pause" : "Lire"
            selected: root.player !== null && root.player.playing
            onClicked: root.control(root.player && root.player.playing ? "pause" : "play")
        }

        // Découvrir.
        RailButton {
            objectName: "refreshButton"
            visible: root.menu === null && root.view === "discover"
            enabled: !root.disc.running
            s: root.s
            text: root.disc.running ? "Calcul…" : "Actualiser"
            textSize: 24
            onClicked: root.send({ op: "discover", refresh: true })
        }

        // Bibliothèque.
        RailButton {
            objectName: "playlistsButton"
            visible: root.menu === null && root.view === "library"
            s: root.s
            text: "Playlists"
            selected: root.libKind === "playlists"
            onClicked: root.setLib("playlists")
        }
        RailButton {
            objectName: "albumsButton"
            visible: root.menu === null && root.view === "library"
            s: root.s
            text: "Albums"
            selected: root.libKind === "albums"
            onClicked: root.setLib("albums")
        }
        RailButton {
            objectName: "tracksButton"
            visible: root.menu === null && root.view === "library"
            s: root.s
            text: "Titres"
            selected: root.libKind === "tracks"
            onClicked: root.setLib("tracks")
        }

        // Detail page.
        RailButton {
            objectName: "playContextButton"
            visible: root.menu === null && root.view === "page"
            enabled: root.shownList !== null && root.shownList.ctx !== ""
            s: root.s
            text: "Lire"
            onClicked: {
                root.playerSeen = root.send({ op: "play", ctx: root.shownList.ctx });
                root.showNotice("Lecture : " + root.shownList.title);
            }
        }
        RailButton {
            objectName: "saveButton"
            visible: root.menu === null && root.view === "page"
            enabled: root.shownList !== null && root.shownList.ctx !== ""
            s: root.s
            text: root.pageKind === "artist" ? "Suivre" : "Enregistrer"
            textSize: 24
            onClicked: root.send({ op: "save", uri: root.shownList.ctx })
        }

        // Not signed in.
        RailButton {
            objectName: "retryButton"
            visible: root.view === "pair"
            s: root.s
            text: "Réessayer"
            textSize: 24
            onClicked: root.hello()
        }

        Item {
            width: 1
            height: Math.round(14 * root.s)
        }
        RailButton {
            objectName: "lectureButton"
            visible: root.menu === null && root.view !== "pair"
            s: root.s
            text: "Lecture"
            selected: root.view === "lecture"
            onClicked: root.setView("lecture")
        }
        RailButton {
            objectName: "discoverButton"
            visible: root.menu === null && root.view !== "pair"
            s: root.s
            text: "Découvrir"
            textSize: 24
            selected: root.view === "discover"
            onClicked: root.setView("discover")
        }
        RailButton {
            objectName: "libraryButton"
            visible: root.menu === null && root.view !== "pair"
            s: root.s
            text: "Biblio."
            selected: root.view === "library"
            onClicked: root.setView("library")
        }
        Item {
            width: 1
            height: Math.round(14 * root.s)
        }
        RailButton {
            objectName: "previousButton"
            s: root.s
            text: "Page ‹"
            enabled: root.canPrevious
            onClicked: root.previous()
        }
        RailButton {
            objectName: "nextButton"
            s: root.s
            text: "Page ›"
            enabled: root.canNext
            onClicked: root.next()
        }
        RailButton {
            objectName: "backButton"
            s: root.s
            text: root.menu !== null ? "Annuler" : "Retour"
            enabled: root.canBack
            onClicked: root.back()
        }
        RailButton {
            objectName: "closeButton"
            s: root.s
            text: "Fermer"
            onClicked: root.close()
        }
    }

    // One-finger gestures over the whole app; controls underneath still
    // get their touches.
    SwipeArea {
        anchors.fill: parent
        minTravel: Math.round(150 * root.s)
        edge: Math.round(120 * root.s)
        closeTravel: Math.round(375 * root.s)
        onSwipedLeft: root.next()
        onSwipedRight: {
            if (root.menu !== null || (root.view === "page" && root.currentPage === 0))
                root.back();
            else
                root.previous();
        }
        onDragged: distance => {
            if (distance > 0)
                root.next();
            else
                root.previous();
        }
        onSwipedUpFromBottom: root.close()
    }
}
