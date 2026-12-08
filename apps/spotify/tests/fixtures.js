.pragma library

// Backend answers for the tests and the screenshots.

function player(playing) {
    return {
        playing: playing !== false,
        title: "Get Lucky (feat. Pharrell Williams and Nile Rodgers)",
        artist: "Daft Punk, Pharrell Williams, Nile Rodgers",
        artistId: "ar-dp",
        album: "Random Access Memories",
        albumId: "al-ram",
        uri: "spotify:track:t-lucky",
        cover: "",
        progress: 83,
        duration: 369,
        shuffle: false,
        repeat: "context",
        device: "Pixel 8",
        deviceType: "Smartphone",
        volume: 40,
        ctx: "spotify:album:al-ram"
    };
}

function track(i, ctx) {
    const names = ["Give Life Back to Music", "The Game of Love", "Giorgio by Moroder", "Within", "Instant Crush", "Lose Yourself to Dance", "Touch", "Get Lucky", "Beyond", "Motherboard", "Fragments of Time", "Doin' It Right", "Contact"];
    const t = names[i % names.length];
    return { k: "track", id: "t" + i, uri: "spotify:track:t" + i, t: t, s: "Daft Punk", a: (3 + i % 4) + ":" + (10 + i % 50), ctx: ctx || "", ar: "ar-dp", an: "Daft Punk", al: "al-ram", aln: "Random Access Memories" };
}

function queue(n) {
    const out = [];
    for (let i = 0; i < n; i++)
        out.push(track(i));
    return out;
}

function discover(running) {
    const names = [
        ["Justice", "proche de Daft Punk, Air", "electro"],
        ["Cassius", "proche de Daft Punk", "french house"],
        ["Breakbot", "proche de Daft Punk, Phoenix", "nu disco"],
        ["Kavinsky", "proche de Daft Punk, M83", "synthwave"],
        ["Sébastien Tellier", "proche de Air, Phoenix", "french pop"],
        ["Chromeo", "proche de Breakbot", "electrofunk"],
        ["Todd Edwards", "proche de Daft Punk", "uk garage"],
        ["Mr. Oizo", "proche de Justice, Daft Punk", "filter house"],
        ["Röyksopp", "proche de Air, M83, Moby", "electronica"],
        ["Bon Iver", "proche de Sufjan Stevens, The National", "indie folk"]
    ];
    const rows = [];
    for (let i = 0; i < 40; i++) {
        const n = names[i % names.length];
        rows.push({ k: "artist", id: "a" + i, uri: "spotify:artist:a" + i, t: n[0] + (i >= names.length ? " " + i : ""), s: n[1], a: n[2] });
    }
    return { ev: "discover", req: 0, rows: running ? rows.slice(0, 12) : rows, done: running ? 9 : 30, total: 30, running: !!running, at: running ? 0 : Math.floor(new Date(2026, 11, 2, 9, 41).getTime() / 1000) };
}

function playlists(req) {
    const rows = [
        { k: "playlist", id: "p1", uri: "spotify:playlist:p1", t: "Course du dimanche", s: "Zad", a: "48 titres" },
        { k: "playlist", id: "p2", uri: "spotify:playlist:p2", t: "Daily Mix 1", s: "Spotify", a: "50 titres", lk: true },
        { k: "playlist", id: "p3", uri: "spotify:playlist:p3", t: "Conférence, focus", s: "Zad", a: "112 titres" }
    ];
    for (let i = 4; i < 51; i++)
        rows.push({ k: "playlist", id: "p" + i, uri: "spotify:playlist:p" + i, t: "Playlist " + i, s: "Zad", a: i + " titres" });
    return { ev: "list", req: req, key: "lib:playlists", rows: rows, offset: 0, total: 73, next: 50 };
}

function morePlaylists(req) {
    const rows = [];
    for (let i = 51; i < 74; i++)
        rows.push({ k: "playlist", id: "p" + i, uri: "spotify:playlist:p" + i, t: "Playlist " + i, s: "Zad", a: i + " titres" });
    return { ev: "list", req: req, key: "lib:playlists", rows: rows, offset: 50, total: 73, next: -1 };
}

function album(req, id) {
    const rows = [];
    for (let i = 0; i < 13; i++)
        rows.push(track(i, "spotify:album:" + id));
    return { ev: "list", req: req, key: "album:" + id, title: "Random Access Memories", sub: "Daft Punk · 2013", ctx: "spotify:album:" + id, rows: rows, offset: 0, total: 13, next: -1 };
}

function artist(req, id) {
    const rows = [{ k: "head", t: "Albums et singles (6)" }];
    const albums = [["Random Access Memories", "2013"], ["Tron: Legacy", "2010"], ["Human After All", "2005"], ["Discovery", "2001"], ["Homework", "1997"], ["Alive 2007", "2007"]];
    for (const a of albums)
        rows.push({ k: "album", id: "al-" + a[1], uri: "spotify:album:al-" + a[1], t: a[0], s: "Daft Punk", a: a[1], ar: id, an: "Daft Punk" });
    return { ev: "list", req: req, key: "artist:" + id, title: "Daft Punk", sub: "french house, electro", ctx: "spotify:artist:" + id, rows: rows, offset: 0, total: 6, next: -1 };
}

function similar(req, id) {
    return { ev: "similar", req: req, key: "artist:" + id, rows: [{ k: "head", t: "Similaires" }, { k: "artist", id: "ju", uri: "spotify:artist:ju", t: "Justice", a: "electro" }, { k: "artist", id: "ca", uri: "spotify:artist:ca", t: "Cassius", a: "french house" }] };
}

function devices(req) {
    return { ev: "devices", req: req, list: [{ id: "d1", name: "Pixel 8", type: "Smartphone", active: true, vol: 40 }, { id: "d2", name: "Salon", type: "Speaker", active: false, vol: 25 }, { id: "d3", name: "PC bureau", type: "Computer", active: false, vol: -1 }] };
}
