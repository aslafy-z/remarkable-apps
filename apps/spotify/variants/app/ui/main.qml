pragma ComponentBehavior: Bound
import QtQuick 2.15
import net.asivery.AppLoad 1.0

// Spotify for AppLoad, laid out like Spotify's phone app for e-ink: tabs
// Accueil, Rechercher and Bibliothèque along the bottom with the
// mini-player above them, artist, album and playlist pages stacked over
// the tab, full-screen Now Playing with its queue, and bottom sheets for
// "…", devices and settings. Same backend as the first variant.
//
// Gestures: a horizontal swipe turns the shelf it starts on, otherwise a
// swipe to the right goes back; a vertical drag turns the page (down
// closes Now Playing and sheets); a swipe up from the very bottom edge
// closes the app. Long press is the "…" of a row.
//
// Messages are JSON objects of AppLoad type 1. Requests carry "op" and a
// "req" number that the answer echoes. Events: ready, hello, player,
// queue, devices, home, discover, search, list, artist, similar, img,
// liked, done, error.
Rectangle {
    id: root

    // AppLoad contract: emitting close() closes the application, and
    // unloading() is called before the frontend is destroyed.
    signal close

    function unloading() {
        watchdog.stop();
        poll.stop();
        noticeTimer.stop();
        searchTimer.stop();
    }

    // Layout scale, 1 on the 1404 px wide screen of the rM2.
    readonly property real s: width > 0 ? Math.max(0.3, width / 1404) : 1

    property alias endpoint: appload
    property alias images: imageStore

    property int requestId: 0
    property bool backendSeen: false
    property int helloReq: 0
    property bool paired: true
    property string user: ""

    property string tab: "home"
    // Pages over the tab: [{kind, id, title}], the last one in front.
    property var stack: []
    // Data of pages by key ("album:<id>", "artist:<id>", "lib:tracks").
    property var pages: ({})
    property bool nowOpen: false
    property bool queueOpen: false
    // Open bottom sheet: {kind, title, sub, img, round, tile, options,
    // text, extra, row}.
    property var sheet: null

    property var player: null
    property string playerJson: ""
    property bool playerLoaded: false
    property int playerSeen: 0
    property var queueRows: []
    property string queueFor: ""
    property int queueReq: 0
    property int devicesReq: 0

    property var home: null
    property int homeReq: 0
    property var discRows: []
    property bool discRunning: false

    property string query: ""
    property var searchResults: null
    property int searchReq: 0
    property bool keyboard: false

    property var libPlaylists: []
    property var libAlbums: []
    property var libArtists: []
    property var libReqs: ({})
    property bool libLoaded: false

    property string notice: ""
    property var now: new Date()

    readonly property var front: stack.length > 0 ? stack[stack.length - 1] : null
    readonly property string topKey: front ? (front.kind === "liked" ? "lib:tracks" : front.kind + ":" + front.id) : ""
    readonly property var topData: topKey !== "" ? (pages[topKey] || null) : null
    readonly property string playingUri: player ? player.uri : ""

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
        case "home":
            if (ev.req === homeReq)
                home = ev;
            break;
        case "discover":
            onDiscover(ev);
            break;
        case "search":
            if (ev.req === searchReq) {
                searchResults = ev;
            }
            break;
        case "list":
            onList(ev);
            break;
        case "artist":
            onArtist(ev);
            break;
        case "similar":
            onSimilar(ev);
            break;
        case "img":
            imageStore.arrived(ev);
            break;
        case "liked":
            onLiked(ev);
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
        if (!paired)
            return;
        pollPlayer();
        if (home === null)
            loadHome();
        if (tab === "library")
            loadLibrary();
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
            sheet = null;
            return;
        }
        if (ev.op === "player" && ev.code === "nodevice") {
            playerLoaded = true;
            player = null;
            playerJson = "null";
            return;
        }
        if (ev.op === "queue")
            return;
        if (ev.op === "devices" && ev.req === devicesReq) {
            devicesReq = 0;
            sheet = null;
        }
        for (const k in pages) {
            if (pages[k].req === ev.req)
                patchPage(k, { loading: false, more: false, error: ev.message });
        }
        showNotice(ev.message);
    }

    // Accueil.

    function loadHome() {
        homeReq = send({ op: "home" });
    }

    function onDiscover(ev) {
        discRunning = ev.running;
        if (JSON.stringify(ev.rows) !== JSON.stringify(discRows))
            discRows = (ev.rows || []).slice(0, 20);
    }

    // Rechercher.

    function editQuery(text) {
        query = text;
        searchTimer.restart();
        if (text.trim() === "")
            searchResults = null;
    }

    function runSearch() {
        searchTimer.stop();
        const q = query.trim();
        if (q === "")
            return;
        if (searchResults && searchResults.q === q)
            return;
        searchResults = null;
        searchReq = send({ op: "search", id: q });
    }

    // Bibliothèque.

    function loadLibrary() {
        const reqs = {};
        for (const kind of ["playlists", "albums", "artists", "tracks"])
            reqs[kind] = send({ op: "library", kind: kind });
        libReqs = reqs;
        patchPage("lib:tracks", { req: reqs.tracks, firstReq: reqs.tracks, loading: true, rows: (pages["lib:tracks"] || {}).rows || [] });
    }

    // Pages.

    function patchPage(key, patch) {
        const next = Object.assign({}, pages);
        next[key] = Object.assign({}, pages[key] || {}, patch);
        pages = next;
    }

    function openRow(row) {
        if (!row)
            return;
        switch (row.k) {
        case "track":
            playTrack(row);
            break;
        case "album":
        case "playlist":
        case "artist":
            push(row.k, row.id, row);
            break;
        case "liked":
            push("liked", "", row);
            break;
        }
    }

    function push(kind, id, row) {
        if (kind !== "liked" && !id)
            return;
        sheet = null;
        queueOpen = false;
        nowOpen = false;
        keyboard = false;
        stack = stack.concat([{ kind: kind, id: id }]);
        const key = topKey;
        if (kind === "artist") {
            artistPage.reset();
            if (!pages[key] || pages[key].error) {
                const req = send({ op: "artistpage", id: id });
                patchPage(key, { req: req, loading: true, name: row && row.t ? row.t : "", img: row ? row.img : "" });
            }
        } else {
            collectionPage.reset();
            if (!pages[key] || pages[key].error) {
                const payload = kind === "liked" ? { op: "library", kind: "tracks" } : { op: kind, id: id };
                const req = send(payload);
                patchPage(key, { req: req, firstReq: req, loading: true, rows: [], title: row && row.t ? row.t : "", img: row ? row.img : "", next: -1 });
            }
        }
    }

    function onList(ev) {
        if (ev.key.indexOf("lib:") === 0 && ev.key !== "lib:tracks") {
            const kind = ev.key.slice(4);
            if (libReqs[kind] !== ev.req)
                return;
            if (kind === "playlists")
                libPlaylists = ev.rows || [];
            else if (kind === "albums")
                libAlbums = ev.rows || [];
            else
                libArtists = ev.rows || [];
            libLoaded = true;
            return;
        }
        const d = pages[ev.key];
        if (!d || d.req !== ev.req)
            return;
        const append = ev.offset > 0;
        const patch = {
            rows: append ? (d.rows || []).concat(ev.rows || []) : (ev.rows || []),
            total: ev.total,
            next: ev.next,
            note: ev.note || "",
            loading: false,
            more: false,
            error: ""
        };
        if (!append) {
            patch.title = ev.title || d.title || "Titres likés";
            patch.sub = ev.sub || "";
            patch.ctx = ev.ctx || ((ev.rows || []).length > 0 ? ev.rows[0].ctx : "");
            patch.uri = ev.uri || "";
            patch.img = ev.img || d.img || "";
            patch.meta = ev.meta || "";
            patch.liked = ev.liked === true;
        }
        patchPage(ev.key, patch);
    }

    function loadMore() {
        const d = topData;
        if (!d || d.next < 0 || d.more)
            return;
        const t = front;
        const payload = t.kind === "liked" ? { op: "library", kind: "tracks" } : { op: t.kind, id: t.id };
        payload.offset = d.next;
        patchPage(topKey, { req: send(payload), more: true });
    }

    function onArtist(ev) {
        const d = pages[ev.key];
        if (!d || d.req !== ev.req)
            return;
        patchPage(ev.key, Object.assign({}, ev, { loading: false, error: "", similar: d.similar }));
    }

    function onSimilar(ev) {
        const d = pages[ev.key];
        if (!d || d.req !== ev.req)
            return;
        patchPage(ev.key, { similar: ev.rows || [] });
    }

    function onLiked(ev) {
        showNotice(ev.message);
        if (player && player.uri === ev.uri) {
            const p = Object.assign({}, player, { liked: ev.on });
            player = p;
            playerJson = JSON.stringify(p);
        }
        for (const k in pages) {
            const d = pages[k];
            if (d.ctx === ev.uri || d.uri === ev.uri)
                patchPage(k, d.name !== undefined ? { followed: ev.on } : { liked: ev.on });
        }
    }

    function back() {
        if (sheet !== null) {
            sheet = null;
            return true;
        }
        if (queueOpen) {
            queueOpen = false;
            return true;
        }
        if (nowOpen) {
            nowOpen = false;
            return true;
        }
        if (stack.length > 0) {
            stack = stack.slice(0, -1);
            return true;
        }
        return false;
    }

    function setTab(t) {
        sheet = null;
        nowOpen = false;
        queueOpen = false;
        if (tab === t && stack.length === 0) {
            // A second tap on the tab reloads it, as Spotify scrolls up.
            if (t === "home")
                loadHome();
            if (t === "library")
                loadLibrary();
            currentPage().turn(-100);
            return;
        }
        tab = t;
        stack = [];
        keyboard = false;
        if (t === "library" && !libLoaded)
            loadLibrary();
    }

    function currentPage() {
        if (stack.length > 0)
            return front.kind === "artist" ? artistPage : collectionPage;
        if (tab === "search")
            return searchPage;
        if (tab === "library")
            return libraryPage;
        return homePage;
    }

    // Playback.

    function pollPlayer() {
        if (paired && backendSeen)
            send({ op: "player" });
    }

    function playTrack(row) {
        const p = { op: "play", uri: row.uri };
        if (row.ctx)
            p.ctx = row.ctx;
        else if (row.al)
            p.ctx = "spotify:album:" + row.al;
        playerSeen = send(p);
        showChosen(row.uri, row.t, row.s || "", row.img || "", p.ctx || "");
        showNotice("Lecture : " + row.t);
    }

    // Shows the chosen track in the mini-player at once; Spotify takes up
    // to a few seconds to report it, and the next reading replaces this.
    function showChosen(uri, title, artist, cover, ctx) {
        const p = player ? Object.assign({}, player) : { device: "", volume: -1, shuffle: false, repeat: "off", liked: false };
        p.uri = uri;
        p.title = title;
        p.artist = artist;
        p.cover = cover;
        p.ctx = ctx;
        p.playing = true;
        p.progress = 0;
        p.liked = false;
        player = p;
        playerJson = "";
    }

    function playContext(ctx, shuffle, title) {
        if (!ctx)
            return;
        if (!shuffle && player && player.ctx === ctx) {
            control(player.playing ? "pause" : "play", "");
            return;
        }
        playerSeen = send({ op: "play", ctx: ctx, shuffle: shuffle === true });
        showNotice((shuffle ? "Lecture aléatoire : " : "Lecture : ") + title);
    }

    function control(act, val) {
        const p = { op: "ctl", act: act };
        if (val !== "")
            p.val = String(val);
        playerSeen = send(p);
    }

    function like(uri, on) {
        if (uri)
            send({ op: "like", uri: uri, val: on ? "true" : "false" });
    }

    function askDevices() {
        devicesReq = send({ op: "devices" });
        sheet = { kind: "devices", title: "Appareils", sub: "", text: "Recherche des appareils…", options: [] };
    }

    function showDevices(list) {
        devicesReq = 0;
        const active = list.filter(d => d.active)[0];
        sheet = {
            kind: "devices",
            title: "Appareils",
            sub: active ? "Écoute en cours sur " + active.name : "Aucun appareil actif",
            text: list.length === 0 ? "Aucun appareil : ouvre Spotify sur le téléphone, puis réessaie." : "",
            options: list.slice(0, 8).map(d => ({ key: "dev:" + d.id, label: d.name + (d.active ? " · en cours" : ""), icon: "devices", on: d.active })),
            extra: active && active.vol >= 0 ? "volume" : ""
        };
    }

    // Sheets.

    function moreSheet(row) {
        if (!row)
            return;
        const o = [];
        if (row.k === "track") {
            const liked = player && player.uri === row.uri && player.liked;
            o.push({ key: "like", label: liked ? "Retirer des titres likés" : "Ajouter aux titres likés", icon: "heart", on: liked });
            o.push({ key: "enqueue", label: "Ajouter à la file d'attente", icon: "queue" });
            if (row.ar)
                o.push({ key: "artist", label: "Aller à l'artiste", icon: "artist" });
            if (row.al)
                o.push({ key: "album", label: "Aller à l'album", icon: "album" });
        } else if (row.k === "artist") {
            o.push({ key: "like", label: "Suivre", icon: "plus" });
            o.push({ key: "playctx", label: "Lire", icon: "play" });
            o.push({ key: "open", label: "Ouvrir la page", icon: "artist" });
        } else if (row.k === "album" || row.k === "playlist") {
            o.push({ key: "like", label: "Ajouter à la bibliothèque", icon: "plus" });
            o.push({ key: "playctx", label: "Lire", icon: "play" });
            o.push({ key: "open", label: row.k === "album" ? "Ouvrir l'album" : "Ouvrir la playlist", icon: row.k === "album" ? "album" : "note" });
            if (row.k === "album" && row.ar)
                o.push({ key: "artist", label: "Aller à l'artiste", icon: "artist" });
        } else {
            return;
        }
        sheet = { kind: "row", row: row, title: row.t, sub: row.s || "", img: row.img || "", round: row.k === "artist", options: o };
    }

    // "…" of the page in front (album, playlist or artist header).
    function pageSheet() {
        const d = topData;
        if (!d)
            return;
        if (front.kind === "artist") {
            moreSheet({ k: "artist", id: d.id, uri: d.uri, t: d.name, img: d.img });
            return;
        }
        moreSheet({ k: front.kind, id: front.id, uri: d.ctx, t: d.title, s: (d.sub || "").split(" · ")[0], img: d.img });
    }

    function nowSheet() {
        if (!player)
            return;
        moreSheet({ k: "track", uri: player.uri, t: player.title, s: player.artist, img: player.cover, ar: player.artistId, an: player.artist, al: player.albumId, aln: player.album });
    }

    function settingsSheet() {
        sheet = {
            kind: "settings",
            title: user ? "Connecté : " + user : "Spotify",
            sub: "Réglages",
            options: [{ key: "reload", label: "Actualiser l'accueil", icon: "home" }, { key: "rediscover", label: "Recalculer les découvertes", icon: "search" }, { key: "quit", label: "Fermer l'application", icon: "close" }]
        };
    }

    function choose(key) {
        const sh = sheet;
        sheet = null;
        if (!sh)
            return;
        if (key.indexOf("dev:") === 0) {
            playerSeen = send({ op: "transfer", id: key.slice(4) });
            return;
        }
        if (key.indexOf("volume:") === 0) {
            if (player && player.volume >= 0)
                control("volume", String(Math.max(0, Math.min(100, player.volume + Number(key.slice(7))))));
            sheet = sh;
            return;
        }
        const row = sh.row;
        switch (key) {
        case "like":
            like(row.uri, !(row.k === "track" && player && player.uri === row.uri && player.liked));
            break;
        case "enqueue":
            send({ op: "enqueue", uri: row.uri });
            break;
        case "artist":
            push("artist", row.ar, { t: row.an });
            break;
        case "album":
            push("album", row.al, { t: row.aln });
            break;
        case "open":
            openRow(row);
            break;
        case "playctx":
            playContext(row.uri, false, row.t);
            break;
        case "reload":
            loadHome();
            break;
        case "rediscover":
            send({ op: "discover", refresh: true });
            showNotice("Calcul des découvertes en cours");
            break;
        case "quit":
            root.close();
            break;
        }
    }

    AppLoad {
        id: appload
        applicationID: "spotify-app"
        onMessageReceived: (type, contents) => root.handleMessage(type, contents)
    }

    // Local grayscale copies of Spotify images, rendered by the backend at
    // the size they are drawn. Requests and arrivals are batched so that
    // a page of covers costs one message and one redraw.
    QtObject {
        id: imageStore

        property var paths: ({})
        property var asked: ({})
        property var wanted: []
        property var landed: ({})

        function keyOf(u, w, h, r) {
            return u + "@" + w + "x" + h + (r ? "r" : "");
        }

        function want(u, w, h, r) {
            const k = keyOf(u, w, h, r);
            if (asked[k])
                return;
            asked[k] = true;
            wanted.push({ u: u, z: w, h: h, r: r });
            wantTimer.restart();
        }

        function flushWanted() {
            const items = wanted;
            wanted = [];
            for (let i = 0; i < items.length; i += 40)
                root.send({ op: "img", items: items.slice(i, i + 40) });
        }

        function arrived(ev) {
            landed[keyOf(ev.u, ev.z, ev.h || ev.z, ev.r === true)] = ev.path;
            landTimer.restart();
        }

        function flushLanded() {
            paths = Object.assign({}, paths, landed);
            landed = {};
        }
    }

    Timer {
        id: wantTimer
        interval: 30
        onTriggered: imageStore.flushWanted()
    }

    Timer {
        id: landTimer
        interval: 250
        onTriggered: imageStore.flushLanded()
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

    // The player is read every 5 s on Now Playing, every 10 s otherwise
    // for the mini-player.
    Timer {
        id: poll
        interval: root.nowOpen ? 5000 : 10000
        repeat: true
        running: root.backendSeen && root.paired
        onTriggered: root.pollPlayer()
    }

    Timer {
        id: searchTimer
        interval: 900
        onTriggered: root.runSearch()
    }

    Timer {
        id: noticeTimer
        interval: 4000
        onTriggered: root.notice = ""
    }

    // Greeting by time of day.
    Timer {
        interval: 300000
        repeat: true
        running: true
        onTriggered: root.now = new Date()
    }

    Item {
        id: content
        anchors.top: parent.top
        anchors.bottom: mini.top
        anchors.bottomMargin: Math.round(12 * root.s)
        width: parent.width

        HomePage {
            id: homePage
            objectName: "homePage"
            anchors.fill: parent
            visible: root.tab === "home" && root.stack.length === 0
            s: root.s
            store: imageStore
            home: root.home
            discover: root.discRows
            now: root.now
            onOpen: row => root.openRow(row)
            onMore: row => root.moreSheet(row)
            onSettings: root.settingsSheet()
            onCloseApp: root.close()
        }

        SearchPage {
            id: searchPage
            objectName: "searchPage"
            anchors.fill: parent
            visible: root.tab === "search" && root.stack.length === 0
            s: root.s
            store: imageStore
            query: root.query
            results: root.searchResults
            browse: root.home ? (root.home.shelves.filter(x => x.key === "top")[0] || { rows: [] }).rows : []
            keyboard: root.keyboard
            playingUri: root.playingUri
            onKeyboardWanted: on => root.keyboard = on
            onEdit: text => root.editQuery(text)
            onSubmit: root.runSearch()
            onOpen: row => root.openRow(row)
            onMore: row => root.moreSheet(row)
            onCloseApp: root.close()
        }

        LibraryPage {
            id: libraryPage
            objectName: "libraryPage"
            anchors.fill: parent
            visible: root.tab === "library" && root.stack.length === 0
            s: root.s
            store: imageStore
            user: root.user
            playlists: root.libPlaylists
            albums: root.libAlbums
            artists: root.libArtists
            likedTotal: root.pages["lib:tracks"] ? root.pages["lib:tracks"].total || 0 : 0
            loading: !root.libLoaded
            onOpen: row => root.openRow(row)
            onMore: row => root.moreSheet(row)
            onCloseApp: root.close()
        }

        CollectionPage {
            id: collectionPage
            objectName: "collectionPage"
            anchors.fill: parent
            visible: root.front !== null && root.front.kind !== "artist"
            s: root.s
            store: imageStore
            kind: root.front && root.front.kind !== "artist" ? root.front.kind : "album"
            info: visible ? root.topData : null
            playingUri: root.playingUri
            playingCtx: root.player ? root.player.ctx || "" : ""
            playing: root.player !== null && root.player.playing
            onBack: root.back()
            onOpen: row => root.openRow(row)
            onMore: row => row === null ? root.pageSheet() : root.moreSheet(row)
            onPlay: shuffle => root.playContext(collectionPage.info.ctx, shuffle, collectionPage.info.title)
            onLike: root.like(collectionPage.info.ctx, !collectionPage.info.liked)
            onPageMore: root.loadMore()
            onArtist: {
                const r = (collectionPage.info.rows || [])[0];
                if (r && r.ar)
                    root.push("artist", r.ar, { t: r.an });
            }
        }

        ArtistPage {
            id: artistPage
            objectName: "artistPage"
            anchors.fill: parent
            visible: root.front !== null && root.front.kind === "artist"
            s: root.s
            store: imageStore
            info: visible ? root.topData : null
            playingUri: root.playingUri
            onBack: root.back()
            onOpen: row => root.openRow(row)
            onMore: row => row === null ? root.pageSheet() : root.moreSheet(row)
            onPlay: shuffle => root.playContext(artistPage.info.uri, shuffle, artistPage.info.name)
            onFollow: root.like(artistPage.info.uri, !artistPage.info.followed)
        }
    }

    MiniPlayer {
        id: mini
        objectName: "miniPlayer"
        anchors.bottom: tabs.top
        anchors.bottomMargin: Math.round(12 * root.s)
        x: Math.round(16 * root.s)
        width: parent.width - 2 * x
        s: root.s
        store: imageStore
        player: root.player
        loaded: root.playerLoaded
        onOpened: {
            root.nowOpen = true;
            root.pollPlayer();
        }
        onDevices: root.askDevices()
        onLike: root.like(root.player.uri, !root.player.liked)
        onToggle: root.control(root.player.playing ? "pause" : "play", "")
    }

    TabBar {
        id: tabs
        objectName: "tabBar"
        anchors.bottom: parent.bottom
        width: parent.width
        s: root.s
        current: root.tab
        onPicked: t => root.setTab(t)
    }

    Rectangle {
        objectName: "notice"
        visible: root.notice !== ""
        z: 5
        anchors.bottom: mini.top
        anchors.bottomMargin: Math.round(24 * root.s)
        anchors.horizontalCenter: parent.horizontalCenter
        width: Math.min(parent.width - Math.round(80 * root.s), noticeText.implicitWidth + Math.round(64 * root.s))
        height: noticeText.implicitHeight + Math.round(36 * root.s)
        radius: Math.round(14 * root.s)
        color: "black"

        Text {
            id: noticeText
            anchors.centerIn: parent
            width: Math.min(implicitWidth, root.width - Math.round(140 * root.s))
            wrapMode: Text.Wrap
            textFormat: Text.PlainText
            text: root.notice
            color: "white"
            font.family: "Noto Sans"
            font.pixelSize: Math.round(28 * root.s)
        }
    }

    NowPlayingPage {
        id: nowPage
        objectName: "nowPlaying"
        z: 2
        anchors.fill: parent
        visible: root.nowOpen
        s: root.s
        store: imageStore
        player: root.player
        loaded: root.playerLoaded
        onClosed: root.nowOpen = false
        onMore: root.nowSheet()
        onLike: root.like(root.player.uri, !root.player.liked)
        onControl: (act, val) => root.control(act, val)
        onDevices: root.askDevices()
        onQueue: {
            root.queueOpen = true;
            if (root.player)
                root.queueReq = root.send({ op: "queue" });
        }
        onArtist: {
            if (root.player)
                root.push("artist", root.player.artistId, { t: root.player.artist.split(", ")[0] });
        }
        onAlbum: {
            if (root.player)
                root.push("album", root.player.albumId, { t: root.player.album });
        }
    }

    QueuePage {
        id: queuePage
        objectName: "queuePage"
        z: 3
        anchors.fill: parent
        visible: root.queueOpen
        s: root.s
        store: imageStore
        player: root.player
        rows: root.queueRows
        onClosed: root.queueOpen = false
        onMore: row => root.moreSheet(row)
    }

    Sheet {
        id: sheetView
        objectName: "sheet"
        z: 6
        anchors.fill: parent
        s: root.s
        store: imageStore
        model: root.sheet
        volume: root.player ? root.player.volume : -1
        onChosen: key => root.choose(key)
        onClosed: root.sheet = null
    }

    // Not signed in: how to pair, from the PC.
    Rectangle {
        objectName: "pairScreen"
        z: 8
        anchors.fill: parent
        visible: !root.paired
        color: "white"

        MouseArea {
            anchors.fill: parent
        }

        Column {
            x: Math.round(64 * root.s)
            y: Math.round(160 * root.s)
            width: parent.width - 2 * x
            spacing: Math.round(32 * root.s)

            Icon {
                width: Math.round(120 * root.s)
                height: width
                name: "note"
            }
            Text {
                width: parent.width
                wrapMode: Text.Wrap
                text: "Connecte la tablette à Spotify"
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(56 * root.s)
            }
            Text {
                width: parent.width
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
                lineHeight: 1.2
                text: "Sur le PC, dans le dossier remarkable-spotify, la tablette branchée en USB :\n\n1.  mise run pair\n     connexion à Spotify dans le navigateur du PC\n\n2.  mise run push-token\n     envoie le jeton à la tablette et l'efface du PC"
                font.family: "Noto Sans"
                font.pixelSize: Math.round(32 * root.s)
            }
            Row {
                spacing: Math.round(24 * root.s)

                Pill {
                    objectName: "retryButton"
                    s: root.s
                    selected: true
                    text: "Réessayer"
                    onClicked: root.hello()
                }
                Pill {
                    objectName: "pairClose"
                    s: root.s
                    text: "Fermer"
                    onClicked: root.close()
                }
            }
        }
    }

    // One-finger gestures over the whole app; controls underneath still
    // get their touches.
    SwipeArea {
        id: gestures
        z: 10
        anchors.fill: parent
        minTravel: Math.round(150 * root.s)
        edge: Math.round(120 * root.s)
        closeTravel: Math.round(375 * root.s)
        onSwipedLeft: root.swipe(1)
        onSwipedRight: root.swipe(-1)
        onDragged: distance => {
            if (root.sheet !== null || (root.nowOpen && !root.queueOpen)) {
                if (distance < 0)
                    root.back();
                return;
            }
            const page = root.queueOpen ? queuePage : root.currentPage();
            page.turn(distance > 0 ? 1 : -1);
        }
        onSwipedUpFromBottom: root.close()
    }

    // dir 1: the finger moved left (next), -1: right (previous or back).
    function swipe(dir) {
        if (sheet !== null || queueOpen || nowOpen) {
            if (dir < 0)
                back();
            return;
        }
        const page = currentPage();
        const p = page.mapFromItem(root, gestures.originX, gestures.originY);
        if (page.swipeH(p.x, p.y, dir))
            return;
        if (dir < 0)
            back();
    }
}
