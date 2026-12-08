.pragma library

// Every screen of the client as data: a loader turns one API answer into
// rows, and a row may carry a detail sheet with fields and actions. The QML
// side only knows how to draw rows, sheets and buttons.

var PAGE = 10;

// setPage changes how many rows a list page holds. A frontend calls it once
// at startup, before the first load.
function setPage(n) { PAGE = n; }

var sections = [
    { id: "home", label: "Home", tabs: [] },
    { id: "activity", label: "Activity", tabs: [
        ["queue", "Queue"], ["history", "History"], ["events", "Events"],
        ["pending", "Pending"], ["transcodes", "Transcodes"]] },
    { id: "torrents", label: "Torrents", tabs: [
        ["all", "All"], ["downloading", "Downloading"], ["seeding", "Seeding"], ["paused", "Paused"]] },
    { id: "library", label: "Library", tabs: [
        ["movies", "Movies"], ["series", "Series"], ["music", "Music"], ["books", "Books"],
        ["recent", "Recent"], ["missing", "Missing"]] },
    { id: "requests", label: "Requests", tabs: [
        ["pending", "Pending"], ["approved", "Approved"], ["available", "Available"], ["denied", "Denied"]] },
    { id: "system", label: "System", tabs: [
        ["status", "Status"], ["jobs", "Jobs"], ["indexers", "Indexers"], ["clients", "Clients"],
        ["servers", "Servers"], ["settings", "Settings"], ["users", "Users"], ["stats", "Stats"]] }
];

var statusFilters = [["", "All"], ["wanted", "Wanted"], ["downloading", "Downloading"], ["available", "Available"]];

function filtersFor(section, tab) {
    if (section === "library" && (tab === "movies" || tab === "music" || tab === "books"))
        return statusFilters;
    return [];
}

// searchable tells which lists the server can search by title.
function searchable(section, tab) {
    return section === "library" && ["movies", "series", "music", "books"].indexOf(tab) >= 0;
}

// ---- formatting

function bytes(n) {
    if (n === undefined || n === null) return "";
    var units = ["B", "KB", "MB", "GB", "TB"], i = 0, v = n;
    while (v >= 1024 && i < units.length - 1) { v /= 1024; i++; }
    return (v >= 100 || i === 0 ? Math.round(v) : v.toFixed(1)) + " " + units[i];
}

function speed(n) { return n ? bytes(n) + "/s" : ""; }

// every turns a Go duration such as "24h0m0s" into "24h".
function every(interval) {
    return String(interval || "").replace(/([hm])0s$/, "$1").replace(/h0m$/, "h");
}

function duration(s) {
    if (s === undefined || s === null || s < 0) return "";
    if (s < 1) return Math.round(s * 1000) + " ms";
    if (s < 60) return Math.round(s) + " s";
    var minutes = Math.round(s / 60);
    if (minutes < 60) return minutes + " min";
    if (minutes < 1440) return Math.floor(minutes / 60) + " h" + (minutes % 60 ? " " + (minutes % 60) + " min" : "");
    var hours = Math.round(s / 3600);
    return Math.floor(hours / 24) + " d" + (hours % 24 ? " " + (hours % 24) + " h" : "");
}

function ago(iso) {
    if (!iso) return "";
    var t = Date.parse(iso);
    if (isNaN(t)) return "";
    var s = (Date.now() - t) / 1000;
    if (s < 0) return "in " + duration(-s);
    if (s < 90) return "just now";
    return duration(s) + " ago";
}

var months = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
var weekdays = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];

function day(iso) {
    if (!iso) return "";
    var d = new Date(iso);
    if (isNaN(d.getTime())) return String(iso);
    return weekdays[d.getDay()] + " " + d.getDate() + " " + months[d.getMonth()];
}

function stamp(iso) {
    if (!iso) return "";
    var d = new Date(iso);
    if (isNaN(d.getTime())) return String(iso);
    function two(n) { return n < 10 ? "0" + n : "" + n; }
    return d.getDate() + " " + months[d.getMonth()] + " " + d.getFullYear() + ", " + two(d.getHours()) + ":" + two(d.getMinutes());
}

function words(s) { return s ? String(s).replace(/_/g, " ") : ""; }

function join(parts) {
    var out = [];
    for (var i = 0; i < parts.length; i++)
        if (parts[i] !== undefined && parts[i] !== null && parts[i] !== "") out.push(parts[i]);
    return out.join("  ·  ");
}

function plural(n, one, many) { return n + " " + (n === 1 ? one : (many || one + "s")); }

function looksLikeTime(s) { return typeof s === "string" && /^\d{4}-\d\d-\d\dT\d\d:\d\d/.test(s); }

function scalar(v) {
    if (v === true) return "yes";
    if (v === false) return "no";
    if (looksLikeTime(v)) return stamp(v);
    return String(v);
}

// kv flattens an object into [label, value] pairs, two levels deep.
function kv(obj, prefix, skip) {
    var out = [];
    if (!obj) return out;
    for (var key in obj) {
        if (skip && skip.indexOf(key) >= 0) continue;
        var v = obj[key], label = (prefix ? prefix + " " : "") + words(key);
        if (v === null || v === undefined || v === "") continue;
        if (Array.isArray(v)) {
            if (!v.length) continue;
            if (typeof v[0] === "object") out.push([label, plural(v.length, "entry", "entries")]);
            else out.push([label, v.join(", ")]);
        } else if (typeof v === "object") {
            if (prefix) continue;
            out = out.concat(kv(v, words(key)));
        } else {
            out.push([label, scalar(v)]);
        }
    }
    return out;
}

var alarming = ["missing", "failed", "error", "stalled", "held", "denied", "rejected", "needs approval", "offline",
                "download failed", "import failed", "transcode failed", "transcode rejected",
                "import held for review", "drift confirmed", "locked"];

function isAlarming(chip) { return alarming.indexOf(chip) >= 0; }

function subject(e) {
    var name = "";
    if (e.movie) name = e.movie.title;
    else if (e.series) name = e.series.title;
    else if (e.album) name = e.album.title;
    else if (e.artist) name = e.artist.name;
    else if (e.book) name = e.book.title;
    else if (e.book_series) name = e.book_series.title;
    if (e.episode) {
        var ep = e.episode, s = ep.season_number !== undefined ? ep.season_number : ep.season;
        var n = ep.number !== undefined ? ep.number : ep.episode;
        if (s !== undefined && n !== undefined) name += "  S" + (s < 10 ? "0" : "") + s + "E" + (n < 10 ? "0" : "") + n;
        else if (ep.title) name += "  " + ep.title;
    }
    if (e.album && e.artist) name = e.artist.name + "  ·  " + e.album.title;
    return name;
}

function act(label, method, path, opts) {
    var a = { label: label, method: method, path: path, body: null, confirm: false };
    if (opts) for (var k in opts) a[k] = opts[k];
    return a;
}

// ---- loaders. Each calls done({rows, total}) or done({error}).
// `total` is only set when the server paged the answer.

function wrap(api, path, done, build) {
    api("GET", path, null, function (err, data) {
        if (err) { done({ error: err.message, rows: [] }); return; }
        try { done(build(data)); } catch (e) { done({ error: "Unexpected answer: " + e, rows: [] }); }
    });
}

function paged(path, opts, extra) {
    var q = "page=" + opts.page + "&limit=" + PAGE + "&with_total=true";
    if (opts.filter) q += "&status=" + opts.filter;
    if (opts.query) q += "&query=" + encodeURIComponent(opts.query);
    if (extra) q += "&" + extra;
    return path + "?" + q;
}

function queueRow(q) {
    var name = subject(q) || q.title;
    return {
        title: name, chip: q.status,
        sub: join([q.quality, q.indexer, bytes(q.size), q.failure_reason]),
        right: join([speed(q.download_speed), q.eta ? duration(q.eta) + " left" : ""]),
        progress: q.status === "downloading" || q.status === "stalled" || q.status === "paused" ? (q.progress || 0) / 100 : -1,
        detail: {
            title: name, chip: q.status, text: q.title !== name ? q.title : "",
            fields: kv(q, "", ["id", "title", "movie", "episode", "album", "track", "artist", "book", "hold_reasons", "size", "progress", "download_speed", "eta"])
                .concat([["size", bytes(q.size)], ["progress", Math.round(q.progress || 0) + " %"]])
                .concat((q.hold_reasons || []).map(function (h) { return ["held", h.message || h.reason || h.code || JSON.stringify(h)]; })),
            actions: [
                q.status === "paused" ? act("Resume", "POST", "/activity/queue/" + q.id + "/resume")
                                      : act("Pause", "POST", "/activity/queue/" + q.id + "/pause"),
                act("Cancel download", "DELETE", "/activity/queue/" + q.id, { confirm: true })
            ]
        }
    };
}

function torrentRow(t) {
    var h = encodeURIComponent(t.hash);
    return {
        title: t.name, chip: t.status,
        sub: join([bytes(t.size), "ratio " + (t.ratio || 0).toFixed(2), plural(t.seeds || 0, "seed"), plural(t.peer_count || 0, "peer")]),
        right: join([t.download_speed ? "down " + speed(t.download_speed) : "", t.upload_speed ? "up " + speed(t.upload_speed) : ""]),
        progress: t.progress < 1 ? t.progress : -1,
        detail: {
            title: t.name, chip: t.status, text: t.release_title && t.release_title !== t.name ? t.release_title : "",
            fields: [["progress", Math.round((t.progress || 0) * 100) + " %"], ["size", bytes(t.size)],
                     ["uploaded", bytes(t.uploaded)], ["ratio", (t.ratio || 0).toFixed(2)],
                     ["down", speed(t.download_speed) || "0"], ["up", speed(t.upload_speed) || "0"],
                     ["eta", duration(t.eta)], ["seeds", t.seeds], ["peers", t.peer_count + " connected, " + t.known_peers + " known"],
                     ["indexer", t.indexer], ["tracked", t.tracked ? "yes" : "no"], ["added", stamp(t.added_at)],
                     ["save path", t.save_path], ["hash", t.hash]],
            actions: [
                t.status === "paused" ? act("Resume", "POST", "/torrents/" + h + "/resume")
                                      : act("Pause", "POST", "/torrents/" + h + "/pause"),
                act("Remove", "DELETE", "/torrents/" + h, { confirm: true }),
                act("Remove with files", "DELETE", "/torrents/" + h + "?delete_files=true", { confirm: true })
            ]
        }
    };
}

function pad2(n) { return (n < 10 ? "0" : "") + n; }

// loadDrill lists what sits under one row: the episodes of a series, with a
// heading row per season.
function loadDrill(drill, api, done) {
    if (drill.kind !== "episodes") { done({ rows: [], error: "Unknown list " + drill.kind }); return; }
    wrap(api, "/series/" + drill.id, done, function (show) {
        var rows = [];
        (show.seasons || []).forEach(function (se) {
            rows.push({ title: se.number === 0 ? "Specials" : "Season " + se.number, chip: se.monitored ? "" : "unmonitored",
                        sub: join([se.available + " of " + se.total + " available", se.missing ? se.missing + " missing" : "",
                                   se.unaired ? se.unaired + " unaired" : ""]),
                        progress: se.total ? se.available / se.total : -1, detail: null });
            (se.episodes || []).forEach(function (e) {
                var code = "S" + pad2(se.number) + "E" + pad2(e.number);
                var state = e.missing_from_disk ? "missing" : e.status;
                var aired = e.air_date ? day(e.air_date) + " " + new Date(e.air_date).getFullYear() : "no air date";
                rows.push({
                    title: code + "  " + (e.title || ""), chip: state,
                    sub: join([aired, e.quality, e.size ? bytes(e.size) : "", e.release_group]),
                    right: e.monitored ? "" : "unmonitored",
                    detail: {
                        title: show.title + "  " + code, chip: state,
                        text: (e.title ? e.title + ". " : "") + (e.overview || ""),
                        fields: [["aired", aired], ["size", e.size ? bytes(e.size) : ""]]
                            .concat(kv(e, "", ["id", "number", "title", "overview", "air_date", "size", "status", "media_info"]))
                            .concat(kv(e.media_info, "media")),
                        actions: [act(e.monitored ? "Stop monitoring" : "Monitor", "PATCH",
                                      "/series/" + drill.id + "/episodes/" + e.id, { body: { monitored: !e.monitored } })]
                    }
                });
            });
        });
        return { rows: rows };
    });
}

function load(section, tab, opts, api, done) {
    if (opts.drill) { loadDrill(opts.drill, api, done); return; }
    var key = section + "/" + tab;
    switch (key) {
    case "activity/queue":
        return wrap(api, "/activity/queue", done, function (d) { return { rows: (d.items || []).map(queueRow) }; });

    case "activity/history":
        return wrap(api, "/activity/history?limit=100", done, function (d) {
            return { rows: (d.items || []).map(function (h) {
                var name = subject(h) || h.title;
                return {
                    title: name, chip: h.status, sub: join([h.quality, h.indexer, bytes(h.size), h.failure_reason]),
                    right: ago(h.imported_at || h.updated_at),
                    detail: {
                        title: name, chip: h.status, text: h.title !== name ? h.title : "",
                        fields: kv(h, "", ["id", "title", "movie", "episode", "album", "track", "artist", "book", "size"]).concat([["size", bytes(h.size)]]),
                        actions: h.status === "failed" ? [act("Retry import", "POST", "/activity/history/" + h.id + "/retry")] : []
                    }
                };
            }) };
        });

    case "activity/events":
        return wrap(api, "/activity?limit=100", done, function (d) {
            return { rows: (d.events || []).map(function (e) {
                var name = subject(e) || words(e.type);
                return { title: name, chip: words(e.type), sub: join(kv(e.payload).slice(0, 3).map(function (p) { return p[0] + " " + p[1]; })),
                         right: ago(e.created_at),
                         detail: { title: name, chip: words(e.type), fields: [["when", stamp(e.created_at)]].concat(kv(e.payload)), actions: [] } };
            }) };
        });

    case "activity/pending":
        return wrap(api, "/activity/pending?page=1&limit=100", done, function (d) {
            return { rows: (d.items || []).map(function (p) {
                return { title: p.title, chip: "pending", sub: join([p.quality, p.reason]),
                         detail: { title: p.title, chip: "pending",
                                   fields: kv(p, "", ["id", "title"]),
                                   actions: [act("Import", "POST", "/activity/pending/" + p.id + "/import", { confirm: true }),
                                             act("Ignore", "POST", "/activity/pending/" + p.id + "/ignore", { confirm: true })] } };
            }) };
        });

    case "activity/transcodes":
        return wrap(api, "/transcoding/queue", done, function (d) {
            return { rows: (d || []).map(function (j) {
                var name = j.media_title || j.file_path;
                var acts = [];
                if (j.status === "queued" || j.status === "running") acts.push(act("Cancel", "POST", "/transcoding/jobs/" + j.id + "/cancel", { confirm: true }));
                if (j.status === "failed" || j.status === "rejected" || j.status === "canceled") acts.push(act("Retry", "POST", "/transcoding/jobs/" + j.id + "/retry"));
                return { title: name, chip: j.status,
                         sub: join([bytes(j.size_before), j.size_after ? "now " + bytes(j.size_after) : "", j.error]),
                         right: j.status === "running" ? duration(j.eta_seconds) + " left" : ago(j.finished_at || j.created_at),
                         progress: j.status === "running" ? (j.percent || 0) / 100 : -1,
                         detail: { title: name, chip: j.status, fields: kv(j, "", ["id", "media_title"]), actions: acts } };
            }) };
        });

    case "torrents/all": case "torrents/downloading": case "torrents/seeding": case "torrents/paused":
        return wrap(api, "/torrents", done, function (d) {
            var items = (d.items || []).filter(function (t) {
                if (tab === "all") return true;
                if (tab === "downloading") return ["downloading", "fetching", "stalled", "checking"].indexOf(t.status) >= 0;
                if (tab === "seeding") return t.status === "seeding" || t.status === "completed";
                return t.status === tab;
            });
            var note = (d.pending_removals || []).length ? plural(d.pending_removals.length, "data removal") + " still owed" : "";
            return { rows: items.map(torrentRow), note: note };
        });

    case "library/movies":
        return wrap(api, paged("/movies", opts), done, function (d) {
            return { total: d.total, rows: (d.items || []).map(function (m) {
                var title = m.title + (m.year ? "  (" + m.year + ")" : "");
                return { title: title, chip: m.status,
                         sub: join([m.quality_profile, m.runtime ? m.runtime + " min" : "", (m.genres || []).slice(0, 3).join(", "), m.monitored ? "" : "unmonitored"]),
                         right: m.rating ? m.rating.toFixed(1) : "",
                         detail: { title: title, chip: m.status, text: m.overview,
                                   fields: kv(m, "", ["id", "title", "year", "overview", "status", "media_files", "cast", "crew", "file_summary"])
                                       .concat(kv(m.file_summary, "file")),
                                   actions: [act("Search now", "POST", "/movies/" + m.id + "/search-now"),
                                             act("Refresh metadata", "POST", "/movies/" + m.id + "/refresh-metadata")] } };
            }) };
        });

    case "library/series":
        return wrap(api, paged("/series", opts), done, function (d) {
            return { total: d.total, rows: (d.items || []).map(function (s) {
                var title = s.title + (s.year ? "  (" + s.year + ")" : "");
                var state = s.downloading_episodes ? "downloading" : s.wanted_episodes ? s.wanted_episodes + " missing" : "complete";
                return { title: title, chip: state,
                         sub: join([s.have_episodes + " of " + s.total_episodes + " episodes", plural(s.total_seasons || 0, "season"), s.network, s.series_status]),
                         progress: s.total_episodes ? s.have_episodes / s.total_episodes : -1,
                         detail: { title: title, chip: state, text: s.overview,
                                   fields: kv(s, "", ["id", "title", "year", "overview", "seasons", "cast", "crew", "last_added"]),
                                   actions: [{ label: "Episodes", drill: { kind: "episodes", id: s.id, title: title } },
                                             act("Refresh metadata", "POST", "/series/" + s.id + "/refresh-metadata")],
                                   more: { path: "/series/" + s.id, build: function (full) {
                                       return (full.seasons || []).map(function (se) {
                                           return [se.number === 0 ? "specials" : "season " + se.number,
                                                   se.available + " of " + se.total + (se.missing ? ", " + se.missing + " missing" : "") + (se.unaired ? ", " + se.unaired + " unaired" : "") + (se.monitored ? "" : ", unmonitored")];
                                       });
                                   } } } };
            }) };
        });

    case "library/music":
        return wrap(api, paged("/music/artists", opts, "sort=name"), done, function (d) {
            return { total: d.total, rows: (d.items || []).map(function (a) {
                return { title: a.name, chip: a.hydrating ? "hydrating" : a.status,
                         sub: join([plural(a.album_count || 0, "album"), plural(a.tracks_have || 0, "track"), bytes(a.size), a.genre]),
                         detail: { title: a.name, chip: a.status, text: a.overview,
                                   fields: kv(a, "", ["id", "name", "overview", "albums", "size", "status"]).concat([["size", bytes(a.size)]]),
                                   actions: [act("Search now", "POST", "/music/artists/" + a.id + "/search-now"),
                                             act("Refresh metadata", "POST", "/music/artists/" + a.id + "/refresh-metadata")] } };
            }) };
        });

    case "library/books":
        return wrap(api, paged("/books", opts), done, function (d) {
            return { total: d.total, rows: (d.items || []).map(function (b) {
                var base = b.type === "series" ? "/books/series/" + b.id : "/books/" + b.id;
                return { title: b.title, chip: b.status,
                         sub: join([b.author, b.kind, b.year, b.type === "series" ? b.volumes_have + " of " + b.volumes_out + " volumes" : ""]),
                         progress: b.status === "downloading" && b.progress !== undefined ? b.progress / 100 : -1,
                         detail: { title: b.title, chip: b.status,
                                   fields: kv(b, "", ["id", "cover_id", "cover_ids", "title", "status", "formats"])
                                       .concat((b.formats || []).map(function (f) { return [f.format || "format", f.state || f.status || ""]; })),
                                   actions: [act("Search now", "POST", base + "/search-now"),
                                             act("Refresh metadata", "POST", base + "/refresh-metadata")] } };
            }) };
        });

    case "library/recent":
        return wrap(api, "/library/recent?limit=50", done, function (d) {
            return { rows: (d.items || []).map(function (r) {
                var title = r.artist_name ? r.artist_name + "  ·  " + r.title : r.title + (r.year ? "  (" + r.year + ")" : "");
                return { title: title, chip: r.kind, sub: join([r.resolution, r.author, r.format, r.release_type, r.tracks ? plural(r.tracks, "track") : ""]),
                         right: ago(r.at), detail: null };
            }) };
        });

    case "library/missing":
        return wrap(api, "/library/missing-files?page=" + opts.page + "&limit=" + PAGE, done, function (d) {
            return { total: d.total, rows: (d.items || []).map(function (f) {
                return { title: f.title, chip: f.root, sub: f.path, right: ago(f.missing_since),
                         detail: { title: f.title, chip: "missing", fields: kv(f, "", ["id", "title", "size"]).concat([["size", bytes(f.size)]]), actions: [] } };
            }) };
        });

    case "requests/pending": case "requests/approved": case "requests/available": case "requests/denied":
        return wrap(api, "/requests?status=" + tab + "&page=" + opts.page + "&limit=" + PAGE, done, function (d) {
            return { total: d.total, rows: (d.items || []).map(function (r) {
                var who = r.requester ? (r.requester.display_name || r.requester.email) : "";
                var acts = [];
                if (r.status === "pending") {
                    acts.push(act("Approve", "POST", "/requests/" + r.id + "/approve", { body: {} }));
                    acts.push(act("Deny", "POST", "/requests/" + r.id + "/deny", { body: {}, confirm: true }));
                } else if (r.status === "denied") {
                    acts.push(act("Reopen", "POST", "/requests/" + r.id + "/reopen"));
                }
                return { title: r.artist_name && r.media_type === "album" ? r.artist_name + "  ·  " + r.title : r.title,
                         chip: words(r.media_type), sub: join(["by " + who, r.reason]), right: ago(r.created_at),
                         detail: { title: r.title, chip: r.status,
                                   fields: [["type", words(r.media_type)], ["requested by", who], ["requested", stamp(r.created_at)],
                                            ["updated", stamp(r.updated_at)], ["quality profile", r.quality_profile], ["reason", r.reason],
                                            ["decided by", r.approved_by ? (r.approved_by.display_name || r.approved_by.email) : ""]],
                                   actions: acts } };
            }) };
        });

    case "system/status":
        return wrap(api, "/system/info", done, function (i) {
            function usage(label, path, u) {
                if (!u) return null;
                return { title: label, sub: join([path, u.used + " of " + u.total + " used", u.free + " free"]), right: u.pct + " %",
                         chip: u.kind === "ok" ? "" : (u.kind === "err" ? "error" : "low"), progress: u.pct / 100, detail: null };
            }
            var rows = [
                { title: "Streamline " + i.version, sub: join([i.commit ? i.commit.slice(0, 8) : "", i.built_at, i.go_version, i.go_os_arch]),
                  chip: i.read_only ? "read-only config" : "", detail: { title: "Environment", fields: kv(i, "", ["library_offline"]), actions: [] } },
                usage("Data volume", i.data_dir, i.data_usage),
                usage("Movie library", i.library_dir, i.library_usage),
                usage("Series library", i.series_dir, i.series_usage),
                { title: "Database", sub: i.db_path, right: i.db_size, detail: null },
                { title: "Access", sub: join([i.public_url, "auth " + i.auth_mode, i.torrent_listen_port ? "torrent port " + i.torrent_listen_port : ""]), detail: null }
            ];
            (i.library_offline || []).forEach(function (o) {
                rows.push({ title: "Library root offline: " + o.root, chip: "offline", sub: join([o.path, words(o.reason), o.tracked + " tracked files"]), detail: null });
            });
            rows.push({ title: "This tablet", sub: "Signed in with an API key kept on the tablet",
                        detail: { title: "This tablet", text: "Signing out forgets the key on the tablet. Delete the key on your Streamline account page to revoke it on the server as well.",
                                  fields: [], actions: [{ label: "Sign out", local: "unpair", confirm: true }] } });
            if (i.https_warn) rows.push({ title: "Served without HTTPS", chip: "error", sub: "Sessions travel in clear text.", detail: null });
            if (i.ffmpeg_warn) rows.push({ title: "ffmpeg is missing", chip: "error", sub: "Probing and transcoding are unavailable.", detail: null });
            if (i.hardcover_auth_warn) rows.push({ title: "Hardcover refused the key", chip: "error", sub: "Book metadata is unavailable.", detail: null });
            return { rows: rows.filter(function (r) { return r !== null; }) };
        });

    case "system/jobs":
        return wrap(api, "/schedules", done, function (d) {
            return { rows: (d.items || []).map(function (j) {
                var n = encodeURIComponent(j.name);
                var chip = j.running ? "running" : j.paused ? "paused" : j.status;
                return { title: j.name, chip: chip,
                         sub: join(["every " + every(j.interval), j.last_finished_at ? "ran " + ago(j.last_finished_at) : "never ran",
                                    j.next_run_at && !j.paused ? "next " + ago(j.next_run_at) : "", j.last_error]),
                         right: j.last_duration_ms ? duration(j.last_duration_ms / 1000) : "",
                         progress: j.running && j.progress && j.progress.total ? j.progress.done / j.progress.total : -1,
                         detail: { title: j.name, chip: chip, fields: kv(j, "", ["name", "progress"]),
                                   actions: [act("Run now", "POST", "/schedules/" + n + "/run"),
                                             j.paused ? act("Resume", "POST", "/schedules/" + n + "/resume") : act("Pause", "POST", "/schedules/" + n + "/pause")] } };
            }) };
        });

    case "system/indexers":
        return wrap(api, "/indexers", done, function (d) {
            return { rows: (d || []).map(function (x) {
                var s = x.session || {};
                var chip = !x.enabled ? "disabled" : s.last_error ? "error" : s.captcha ? "captcha" : "enabled";
                return { title: x.name, chip: chip, sub: join([x.protocol, x.site || x.host, "priority " + x.priority, x.private ? "private" : "", s.last_error]),
                         detail: { title: x.name, chip: chip, fields: kv(x, "", ["name", "settings"]),
                                   actions: [act("Test connection", "POST", "/indexers/" + encodeURIComponent(x.name) + "/test")] } };
            }) };
        });

    case "system/clients":
        return wrap(api, "/download-clients", done, function (d) {
            return { rows: (d || []).map(function (c) {
                var chip = !c.enabled ? "disabled" : c.client_type === "builtin" ? (c.running ? "running" : "stopped") : "enabled";
                return { title: c.name, chip: chip,
                         sub: join([c.client_type, c.host ? c.host + (c.port ? ":" + c.port : "") : "", c.port_bound ? "port " + c.port_bound : "", "priority " + c.priority]),
                         detail: { title: c.name, chip: chip, fields: kv(c, "", ["name"]),
                                   actions: [act("Test connection", "POST", "/download-clients/" + encodeURIComponent(c.name) + "/test")] } };
            }) };
        });

    case "system/servers":
        return wrap(api, "/media-servers", done, function (d) {
            return { rows: (d.items || []).map(function (m) {
                var chip = m.enabled ? "enabled" : "disabled";
                return { title: m.name, chip: chip, sub: join([m.server_type, m.host]),
                         detail: { title: m.name, chip: chip, fields: kv(m, "", ["name", "path_mappings"]),
                                   actions: [act("Test connection", "POST", "/media-servers/" + encodeURIComponent(m.name) + "/test")] } };
            }) };
        });

    case "system/settings":
        var pages = [["Library", "/config/library", "Naming, import mode, paths, tags"],
                     ["Downloads", "/config/download", "Selective files, free-space check, path mappings"],
                     ["Metadata", "/config/metadata", "Language, providers, keys"],
                     ["Transcoding", "/config/transcoding", "Hardware, concurrency, verification"],
                     ["System", "/config/system", "Logging, telemetry, retention"],
                     ["Authentication", "/config/auth", "Registration, sessions, lockout"],
                     ["Sign-in providers", "/config/oidc", "OIDC providers"],
                     ["Quality profiles", "/quality-profiles", "Video profiles and their rules"],
                     ["Extensions", "/extensions", "WebAssembly modules and their grants"]];
        return done({ rows: pages.map(function (p) {
            return { title: p[0], sub: p[2], detail: { title: p[0], fields: [], actions: [],
                     more: { path: p[1], build: function (data) {
                         var list = Array.isArray(data) ? data
                                  : data && Array.isArray(data.items) ? data.items
                                  : data && Array.isArray(data.providers) ? data.providers : null;
                         if (!list) return kv(data);
                         var out = [];
                         list.forEach(function (item) { out = out.concat(kv(item, item.name || "")); });
                         return out.length ? out : [["", "Nothing configured."]];
                     } } } };
        }) });

    case "system/users":
        return wrap(api, "/users?limit=100", done, function (d) {
            return { rows: (d.items || []).map(function (u) {
                var locked = u.locked_until && Date.parse(u.locked_until) > Date.now();
                return { title: u.display_name || u.email, chip: locked ? "locked" : words(u.role),
                         sub: join([u.email, u.auth_method, "since " + day(u.created_at)]),
                         detail: { title: u.display_name || u.email, chip: words(u.role), fields: kv(u, "", ["id", "send"]), actions: [] } };
            }) };
        });

    case "system/stats":
        return wrap(api, "/stats?range=30d", done, function (s) {
            var rows = [], lib = s.library || {}, p = s.pipeline || {}, u = s.users || {};
            (lib.media || []).forEach(function (m) {
                rows.push({ title: words(m.kind).charAt(0).toUpperCase() + words(m.kind).slice(1),
                            sub: join([plural(m.titles, "title"), plural(m.files, "file"), m.wanted + " wanted"]), right: bytes(m.bytes), detail: null });
            });
            var f = p.funnel || {};
            rows.push({ title: "Pipeline, last 30 days", sub: join([f.searched + " searched", f.grabbed + " grabbed", f.downloaded + " downloaded", f.imported + " imported"]),
                        right: p.held ? p.held + " held" : "", detail: null });
            rows.push({ title: "Grab to import", sub: join(["median " + duration(p.grab_to_import_p50_s), "90th percentile " + duration(p.grab_to_import_p90_s)]), detail: null });
            (p.failures || []).forEach(function (x) {
                rows.push({ title: "Failures: " + words(x.reason), sub: "last " + ago(x.last_at), right: String(x.count), detail: null });
            });
            (p.indexers || []).forEach(function (x) {
                rows.push({ title: "Indexer " + x.name, sub: join([x.grabs + " grabs", x.imported + " imported", x.failed + " failed"]), detail: null });
            });
            if (p.transcode) rows.push({ title: "Transcoding", sub: join([p.transcode.succeeded + " done", p.transcode.failed + " failed", p.transcode.rejected + " rejected"]),
                                         right: bytes(p.transcode.saved_bytes) + " saved", detail: null });
            rows.push({ title: "People", sub: join([u.total + " accounts", u.active + " active", u.requests ? u.requests.total + " requests" : ""]), detail: null });
            (lib.largest || []).slice(0, 5).forEach(function (x) {
                rows.push({ title: "Large: " + x.title, sub: x.quality, right: bytes(x.bytes), detail: null });
            });
            return { rows: rows };
        });
    }
    done({ rows: [], error: "Unknown screen " + key });
}

// loadHome gathers the dashboard. `update` runs after each answer with the
// object filled so far.
function loadHome(api, update) {
    var home = { info: null, stats: null, queue: null, counts: null, upcoming: null, recent: null, errors: [] };
    function part(name, path, pick) {
        api("GET", path, null, function (err, data) {
            if (err) home.errors.push(name + ": " + err.message);
            else home[name] = pick ? pick(data) : data;
            update(home);
        });
    }
    // From the start of the day, so that the companion's offline copy of
    // this call matches all day long.
    var from = new Date();
    from.setHours(0, 0, 0, 0);
    var to = new Date(from.getTime() + 15 * 86400000);
    part("info", "/system/info");
    part("stats", "/stats?range=7d");
    part("queue", "/activity/queue", function (d) { return d.items || []; });
    part("counts", "/requests/counts");
    part("recent", "/library/recent?limit=6", function (d) { return d.items || []; });
    part("upcoming", "/calendar/upcoming?from=" + encodeURIComponent(from.toISOString()) + "&to=" + encodeURIComponent(to.toISOString()), function (d) {
        var list = [];
        (d.movies || []).forEach(function (m) { list.push({ at: m.digital_release_date, title: m.title, sub: m.release_type || "movie" }); });
        (d.episodes || []).forEach(function (e) {
            list.push({ at: e.air_date, title: e.series_title, sub: "S" + (e.season < 10 ? "0" : "") + e.season + "E" + (e.episode < 10 ? "0" : "") + e.episode });
        });
        (d.albums || []).forEach(function (a) { list.push({ at: a.release_date, title: a.artist_name + "  ·  " + a.title, sub: a.type }); });
        (d.books || []).forEach(function (b) { list.push({ at: b.release_date, title: b.title, sub: b.author }); });
        list.sort(function (a, b) { return a.at < b.at ? -1 : a.at > b.at ? 1 : 0; });
        return list;
    });
}

function recentLine(r) {
    return r.artist_name ? r.artist_name + "  ·  " + r.title : r.title + (r.year ? "  (" + r.year + ")" : "");
}
