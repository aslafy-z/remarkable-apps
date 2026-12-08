.pragma library

// Backend answers for the tests and the screenshots. Covers are made up:
// "https://i.scdn.co/image/coverN" maps to build/fixtures/coverN-*.png.

function img(n) {
    return "https://i.scdn.co/image/cover" + n;
}

function player(playing) {
    return {
        playing: playing !== false,
        title: "Get Lucky (feat. Pharrell Williams and Nile Rodgers)",
        artist: "Daft Punk, Pharrell Williams, Nile Rodgers",
        artistId: "ar-dp",
        album: "Random Access Memories",
        albumId: "al-ram",
        uri: "spotify:track:t7",
        cover: img(1),
        img: img(1),
        progress: 83,
        duration: 369,
        shuffle: false,
        repeat: "context",
        device: "Pixel 8",
        deviceType: "Smartphone",
        volume: 40,
        ctx: "spotify:album:al-ram",
        ctxName: "Random Access Memories",
        liked: true
    };
}

const titles = ["Give Life Back to Music", "The Game of Love", "Giorgio by Moroder", "Within", "Instant Crush", "Lose Yourself to Dance", "Touch", "Get Lucky", "Beyond", "Motherboard", "Fragments of Time", "Doin' It Right", "Contact"];

function track(i, ctx) {
    return { k: "track", id: "t" + i, uri: "spotify:track:t" + i, t: titles[i % titles.length], s: i % 4 === 1 ? "Daft Punk, Julian Casablancas" : "Daft Punk", a: (3 + i % 4) + ":" + (10 + i % 50), ctx: ctx || "", ar: "ar-dp", an: "Daft Punk", al: "al-ram", aln: "Random Access Memories", img: img(1 + i % 6), n: i + 1, ex: i % 5 === 3 };
}

function tracks(n, ctx) {
    const out = [];
    for (let i = 0; i < n; i++)
        out.push(track(i, ctx));
    return out;
}

function artist(i, near) {
    const names = ["Justice", "Cassius", "Breakbot", "Kavinsky", "Sébastien Tellier", "Chromeo", "Todd Edwards", "Mr. Oizo", "Röyksopp", "Air", "Phoenix", "M83"];
    return { k: "artist", id: "a" + i, uri: "spotify:artist:a" + i, t: names[i % names.length], s: near ? "proche de Daft Punk, Air" : "Artiste", img: img(1 + i % 6) };
}

function album(i) {
    const names = [["Random Access Memories", "2013"], ["Discovery", "2001"], ["Homework", "1997"], ["Human After All", "2005"], ["Moon Safari", "1998"], ["Cross", "2007"], ["Wolfgang Amadeus Phoenix", "2009"], ["Hurry Up, We're Dreaming", "2011"]];
    const a = names[i % names.length];
    return { k: "album", id: "al" + i, uri: "spotify:album:al" + i, t: a[0], s: "Daft Punk", a: a[1], ar: "ar-dp", an: "Daft Punk", img: img(1 + i % 6) };
}

function playlist(i) {
    const names = ["Course du dimanche", "Daily Mix 1", "Conférence, focus", "Découvertes de la semaine", "Soirée", "Calme", "Train de nuit", "Années 2000"];
    return { k: "playlist", id: "p" + i, uri: "spotify:playlist:p" + i, t: names[i % names.length], s: i % 3 === 1 ? "sam" : "Alex", a: (10 + i * 7) + " titres", lk: i % 3 === 1, img: img(1 + (i + 2) % 6) };
}

function list(fn, n) {
    const out = [];
    for (let i = 0; i < n; i++)
        out.push(fn(i));
    return out;
}

function home(req) {
    const recent = [album(0), playlist(0), { k: "liked", uri: "spotify:user:u1:collection", t: "Titres likés", s: "Playlist" }, artist(9), album(4), playlist(3), album(1), playlist(5)];
    return {
        ev: "home", req: req,
        shortcuts: recent,
        shelves: [
            { key: "recent", title: "Écoutés récemment", rows: recent },
            { key: "discover", title: "Découvertes pour toi", rows: list(i => artist(i, true), 12) },
            { key: "top", title: "Tes artistes préférés", rows: list(i => artist(i + 3), 8) },
            { key: "playlists", title: "Tes playlists", rows: list(playlist, 8) },
            { key: "albums", title: "Tes albums", rows: list(album, 8) }
        ]
    };
}

function search(req, q) {
    return { ev: "search", req: req, q: q, artists: list(artist, 3), tracks: tracks(5), albums: list(album, 3), playlists: list(playlist, 2) };
}

function albumPage(req, id) {
    return { ev: "list", req: req, key: "album:" + id, title: "Random Access Memories", sub: "Daft Punk · 2013", ctx: "spotify:album:" + id, uri: "spotify:album:" + id, img: img(1), meta: "Album · 2013 · 13 titres, 74 min", liked: true, rows: tracks(13, "spotify:album:" + id), offset: 0, total: 13, next: -1 };
}

function playlistPage(req, id, locked) {
    const ctx = "spotify:playlist:" + id;
    return { ev: "list", req: req, key: "playlist:" + id, title: locked ? "Daily Mix 1" : "Course du dimanche", sub: locked ? "sam" : "Alex", ctx: ctx, uri: ctx, img: img(3), meta: locked ? "" : "120 titres", rows: locked ? [] : tracks(50, ctx), offset: 0, total: locked ? 0 : 120, next: locked ? -1 : 50, note: locked ? "Spotify ne donne les titres que des playlists que tu as créées ou où tu collabores. « Lire » fonctionne quand même." : "" };
}

function artistPage(req, id) {
    return {
        ev: "artist", req: req, key: "artist:" + id, id: id, name: "Daft Punk", uri: "spotify:artist:" + id, img: img(2), followed: true,
        albums: list(album, 6).map(a => Object.assign({}, a, { s: a.a + " · Album" })),
        singles: list(i => album(i + 4), 4).map(a => Object.assign({}, a, { s: a.a + " · Single" })),
        latest: Object.assign(album(0), { s: "2023 · Album" }),
        latestRows: tracks(8, "spotify:album:al0")
    };
}

function similar(req, id) {
    return { ev: "similar", req: req, key: "artist:" + id, rows: list(i => artist(i + 1), 8) };
}

function devices(req) {
    return { ev: "devices", req: req, list: [{ id: "d1", name: "Pixel 8", type: "Smartphone", active: true, vol: 40 }, { id: "d2", name: "Salon", type: "Speaker", active: false, vol: 25 }, { id: "d3", name: "PC bureau", type: "Computer", active: false, vol: -1 }] };
}
