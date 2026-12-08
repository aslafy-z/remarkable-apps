.pragma library

// Every screen of the client as data: a loader turns one API answer into
// rows, and a row may carry a detail sheet with fields and actions. The QML
// side only knows how to draw rows, sheets and buttons.

var PAGE = 20;

// setPage changes how many rows a list page holds. A frontend calls it once
// at startup, before the first load.
function setPage(n) { PAGE = n; }

var sections = [
    { id: "home", label: "Home", tabs: [] },
    { id: "log", label: "Log", tabs: [["all", "All"], ["blocked", "Blocked"], ["allowed", "Allowed"]] },
    { id: "devices", label: "Devices", tabs: [["active", "Active"], ["named", "Named"], ["sites", "Sites"]] },
    { id: "rules", label: "Rules", tabs: [["quick", "Quick rules"], ["pauses", "Pauses"]] },
    { id: "system", label: "System", tabs: [["nodes", "Nodes"], ["lists", "Lists"], ["upstreams", "Upstreams"], ["account", "Account"]] }
];

// Site (group) names, learnt from the server, for the filters of the log.
var sites = [];

function filtersFor(section, tab) {
    if (section === "log" || (section === "devices" && tab === "active")) {
        var out = [["", "All sites"]];
        for (var i = 0; i < sites.length && i < 6; i++) out.push([sites[i], sites[i]]);
        return out;
    }
    return [];
}

// searchable tells which lists can be narrowed by typed text.
function searchable(section, tab) {
    return section === "log" || (section === "devices" && tab !== "sites");
}

// Lists that are worth refreshing on their own while they are shown.
function live(section, tab) {
    return section === "home" || section === "log" || (section === "devices" && tab === "active");
}

// ---- formatting

function pad2(n) { return (n < 10 ? "0" : "") + n; }

function num(n) {
    if (n === undefined || n === null || n === "") return "";
    n = Number(n);
    if (n >= 1e6) return (n / 1e6).toFixed(n >= 1e7 ? 0 : 1) + "M";
    if (n >= 1e4) return Math.round(n / 1e3) + "k";
    if (n >= 1e3) return (n / 1e3).toFixed(1) + "k";
    return String(Math.round(n * 100) / 100);
}

function pct(p) {
    if (p === undefined || p === null) return "";
    return (p >= 10 || p === 0 ? Math.round(p) : p.toFixed(1)) + " %";
}

function bytes(n) {
    if (n === undefined || n === null) return "";
    var units = ["B", "KB", "MB", "GB", "TB"], i = 0, v = n;
    while (v >= 1024 && i < units.length - 1) { v /= 1024; i++; }
    return (v >= 100 || i === 0 ? Math.round(v) : v.toFixed(1)) + " " + units[i];
}

function duration(s) {
    if (s === undefined || s === null || s < 0) return "";
    if (s < 60) return Math.round(s) + " s";
    if (s < 3600) return Math.round(s / 60) + " min";
    if (s < 86400) { var h = Math.floor(s / 3600), m = Math.round((s % 3600) / 60); return h + " h" + (m ? " " + pad2(m) : ""); }
    return Math.floor(s / 86400) + " d " + Math.floor((s % 86400) / 3600) + " h";
}

function clockOf(d) { return pad2(d.getHours()) + ":" + pad2(d.getMinutes()); }
function secondsOf(d) { return clockOf(d) + ":" + pad2(d.getSeconds()); }

// hms shows the time of day of a recent instant, the date of an older one.
function hms(iso) {
    if (!iso) return "";
    var d = new Date(iso);
    if (isNaN(d.getTime())) return "";
    if (Date.now() - d.getTime() > 20 * 3600 * 1000) return day(iso);
    return secondsOf(d);
}

function ago(iso) {
    if (!iso) return "";
    var s = (Date.now() - new Date(iso).getTime()) / 1000;
    if (isNaN(s)) return "";
    if (s < 0) return "in " + duration(-s);
    if (s < 60) return "now";
    return duration(s) + " ago";
}

var months = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

function day(iso) {
    var d = new Date(iso);
    if (isNaN(d.getTime())) return "";
    return d.getDate() + " " + months[d.getMonth()] + " " + clockOf(d);
}

function until(iso) {
    if (!iso) return "never";
    var d = new Date(iso);
    if (isNaN(d.getTime())) return iso;
    return clockOf(d) + " (" + ago(iso) + ")";
}

function words(s) { return s ? String(s).replace(/_/g, " ") : ""; }

function join(parts) {
    var out = [];
    for (var i = 0; i < parts.length; i++)
        if (parts[i] !== undefined && parts[i] !== null && parts[i] !== "") out.push(parts[i]);
    return out.join("  ·  ");
}

function plural(n, one, many) { return n + " " + (n === 1 ? one : (many || one + "s")); }

var alarming = ["blocked", "paused", "servfail", "down", "failing", "error", "stale", "block", "behind"];

function isAlarming(chip) { return alarming.indexOf(String(chip).toLowerCase()) >= 0; }

function act(label, method, path, opts) {
    var a = { label: label, method: method, path: path, body: null, confirm: false };
    if (opts) for (var k in opts) a[k] = opts[k];
    return a;
}

function enc(s) { return encodeURIComponent(s); }

// ---- quick actions

// ruleId names a quick rule after what it does, so that the same action on
// the same target replaces the earlier rule instead of piling up.
function ruleId(action, domain, scope) {
    var s = ("rm-" + action + "-" + domain + (scope ? "-" + scope : "")).toLowerCase().replace(/[^a-z0-9]+/g, "-");
    return s.replace(/-+$/, "").slice(0, 80);
}

// A rule for one device: by its configured name when it has one, else by
// its address. `minutes` 0 means no expiry.
function ruleFor(action, domain, who, minutes, label, confirm) {
    var body = { action: action, domain: domain, note: "from the reMarkable" };
    var scope = "";
    if (who.device) { body.devices = [who.device]; scope = who.device; }
    else if (who.group) { body.groups = [who.group]; scope = "site-" + who.group; }
    if (minutes) body.forMinutes = minutes;
    return act(label, "PUT", "/rules/" + ruleId(action, domain, scope), { body: body, confirm: !!confirm });
}

function pauseSite(group, minutes, label) {
    return act(label, "POST", "/blocking/pause", { body: { minutes: minutes, group: group } });
}

function resumeSite(group) {
    return act("Resume blocking", "POST", "/blocking/resume", { body: { group: group } });
}

// ---- loaders. Each calls done({rows, total}) or done({error}).
// `total` is only set when the server paged the answer.

function wrap(api, path, done, build) {
    api("GET", path, null, function (err, data) {
        if (err) { done({ error: err.message, rows: [] }); return; }
        try { done(build(data)); } catch (e) { done({ error: "Unexpected answer: " + e, rows: [] }); }
    });
}

// The log keeps the newest rows of the search: ten pages.
var LOG_ROWS = 200;

function statusChip(q) {
    if (q.status === "blocked") return "blocked";
    if (q.rcode && q.rcode !== "NOERROR") return q.rcode.toLowerCase();
    return q.status;
}

function queryRow(q) {
    var who = q.clientName || q.client;
    var acts = [];
    // Rules name the device by address: a name the router gives an
    // address is refused by the server.
    var forDevice = { device: q.client };
    if (q.status === "blocked") {
        acts.push(ruleFor("allow", q.name, forDevice, 60, "Allow device 1 h"));
        if (q.group) acts.push(ruleFor("allow", q.name, { group: q.group }, 0, "Allow " + q.group, true));
        acts.push(ruleFor("allow", q.name, {}, 0, "Allow everywhere", true));
    } else {
        acts.push(ruleFor("block", q.name, forDevice, 0, "Block device", true));
        acts.push(ruleFor("block", q.name, {}, 0, "Block everywhere", true));
    }
    acts.push({ label: "Device", drill: deviceDrill(q.client, q.clientName, q.group) });
    return {
        title: q.name,
        chip: statusChip(q),
        sub: join([who, q.group, q.qtype]),
        right: join([hms(q.time), q.totalMs !== undefined ? num(q.totalMs) + " ms" : ""]),
        detail: {
            title: q.name, chip: statusChip(q),
            text: q.status === "blocked" ? "Blocked by " + join([q.list ? "list " + q.list : "", q.rule]) + "." : "",
            fields: [["client", q.client], ["device", q.clientName], ["site", q.group], ["type", q.qtype],
                     ["status", q.status], ["answer", q.rcode + (q.answers !== undefined ? ", " + plural(q.answers, "record") : "")],
                     ["list", q.list], ["rule", q.rule], ["upstream", q.upstream], ["protocol", q.proto],
                     ["took", q.totalMs !== undefined ? q.totalMs + " ms" : ""], ["node", q.node], ["when", day(q.time)]],
            more: { path: "/explain?name=" + enc(q.name) + "&client=" + enc(q.client) + (q.qtype ? "&qtype=" + q.qtype : ""),
                    build: function (e) { return [["why now", e.summary || e.outcome]]; } },
            actions: acts
        }
    };
}

function deviceDrill(ip, name, group) {
    return { kind: "device", ip: ip, name: name || "", group: group || "", title: name || ip };
}

function logPath(opts, status, statusNot) {
    var q = ["limit=" + LOG_ROWS];
    if (status) q.push("status=" + status);
    if (statusNot) q.push("statusNot=true");
    if (opts.filter) q.push("group=" + enc(opts.filter));
    if (opts.query) q.push("name=" + enc(opts.query));
    if (opts.client) q.push("client=" + enc(opts.client));
    return "/queries?" + q.join("&");
}

function logRows(d) {
    var rows = (d.items || []).map(queryRow);
    return { rows: rows, note: rows.length >= LOG_ROWS ? "newest " + LOG_ROWS : "" };
}

function clientRow(c, named) {
    var ip = c.key;
    var name = c.name || "";
    var groups = c.groups || [];
    var group = groups.length ? groups[0] : "";
    var acts = [{ label: "Queries", drill: { kind: "queries", client: ip, title: "Queries of " + (name || ip) } },
                { label: "Blocked", drill: { kind: "queries", client: ip, status: "blocked", title: "Blocked for " + (name || ip) } }];
    if (group) {
        acts.push(pauseSite(group, 15, "Pause " + group + " 15 min"));
        acts.push(resumeSite(group));
    }
    return {
        title: name || ip,
        sub: join([name ? ip : "", groups.join(", ")]),
        chip: "",
        right: c.count !== undefined ? num(c.count) + " q" : "",
        detail: deviceDetail(ip, name, groups, c.count, acts)
    };
}

function deviceDetail(ip, name, groups, count, acts) {
    return {
        title: name || ip, chip: "",
        text: "",
        fields: [["address", ip], ["name", name], ["site", groups.join(", ")], ["queries, 1 h", count !== undefined ? num(count) : ""]],
        more: { multi: [
            { path: "/clients/" + enc(ip) + "/identity", build: function (i) {
                var r = i.recognition || {};
                return [["identified by", words(r.identifiedBy)], ["looks like", i.available && i.class !== "unknown" ? words(i.class) + " (" + i.level + ")" : ""]];
            } },
            { path: "/stats/top?kind=domains&limit=8&client=" + enc(ip), build: function (t) {
                return [["top domains", (t.items || []).map(function (x) { return x.key + " " + num(x.count); }).join(", ") || "none this hour"]];
            } },
            // The top of blocked names has no per-device form: count the
            // device's latest blocked queries instead.
            { path: "/queries?limit=300&status=blocked&from=-24h&client=" + enc(ip), build: function (d) {
                var seen = {}, keys = [];
                (d.items || []).forEach(function (q) {
                    if (!seen[q.name]) { seen[q.name] = 0; keys.push(q.name); }
                    seen[q.name]++;
                });
                keys.sort(function (a, b) { return seen[b] - seen[a]; });
                return [["blocked, 24 h", keys.slice(0, 8).map(function (k) { return k + " " + seen[k]; }).join(", ") || "nothing"]];
            } }
        ] },
        actions: acts
    };
}

function siteRow(g, pauses) {
    var paused = g.pausedUntilUnixSeconds ? new Date(g.pausedUntilUnixSeconds * 1000).toISOString() : "";
    var share = g.queries24h ? g.blocked24h * 100 / g.queries24h : 0;
    var acts = [{ label: "Devices", drill: { kind: "clients", group: g.name, title: "Devices of " + g.name } },
                { label: "Queries", drill: { kind: "queries", group: g.name, title: "Queries of " + g.name } }];
    if (paused) acts.push(resumeSite(g.name));
    acts.push(pauseSite(g.name, 15, "Pause 15 min"));
    acts.push(pauseSite(g.name, 60, "Pause 1 h"));
    return {
        title: g.name,
        chip: paused ? "paused" : "",
        sub: join([plural(g.devicesThisHour || 0, "device") + " this hour", g.lists ? g.lists.join(", ") : "every list", words(g.blockMode)]),
        right: join([num(g.queries24h || 0) + " q", pct(share) + " blocked"]),
        detail: {
            title: g.name, chip: paused ? "paused" : "",
            text: paused ? "Blocking paused until " + until(paused) + "." : "",
            fields: [["queries, 24 h", num(g.queries24h || 0)], ["blocked, 24 h", num(g.blocked24h || 0) + " (" + pct(share) + ")"],
                     ["devices, 1 h", g.devicesThisHour], ["networks", (g.networks || []).join(", ")],
                     ["lists", g.lists ? g.lists.join(", ") : "every list"], ["block mode", words(g.blockMode)],
                     ["services", (g.blockedServices || []).join(", ")], ["schedules", (g.schedules || []).join(", ")],
                     ["safe search", g.safeSearch ? "on" : ""], ["priority", g.priority]],
            actions: acts
        }
    };
}

function ruleRow(r) {
    var who = (r.devices || []).concat((r.groups || []).map(function (g) { return "site " + g; }));
    var fromApi = r.source === "api";
    return {
        title: r.domain,
        chip: r.action,
        sub: join([who.length ? who.join(", ") : "everyone", r.note]),
        right: r.expires ? duration(r.expiresInSeconds) + " left" : "",
        detail: {
            title: r.domain, chip: r.action,
            text: fromApi ? "" : "Defined in the configuration files: it can only be changed there.",
            fields: [["applies to", who.length ? who.join(", ") : "everyone"], ["expires", r.expires ? until(r.expires) : "never"],
                     ["note", r.note], ["created by", r.createdBy], ["created", day(r.created)], ["id", r.id], ["source", r.source]],
            actions: fromApi ? [act("Remove", "DELETE", "/rules/" + enc(r.id), { confirm: true })] : []
        }
    };
}

function nodeRow(n) {
    var state = !n.up ? "down" : !n.ready ? "starting" : n.configLag ? "behind" : "ok";
    return {
        title: n.nodeId + (n.thisNode ? "  (answering)" : ""),
        chip: state,
        sub: join([n.role, n.site, n.kubeNode, n.version]),
        right: join([num(n.qps) + " q/s", n.servfailPercent ? pct(n.servfailPercent) + " fail" : ""]),
        detail: {
            title: n.nodeId, chip: state,
            fields: [["role", n.role], ["site", n.site], ["version", n.version], ["queries/s", num(n.qps)],
                     ["servfail", pct(n.servfailPercent)], ["upstream p90", n.upstreamP90Ms ? num(n.upstreamP90Ms) + " ms" : ""],
                     ["uptime", duration(n.uptimeSeconds)], ["link", join([n.link, n.rttMs !== null && n.rttMs !== undefined ? n.rttMs + " ms" : ""])],
                     ["config", "v" + n.configSeq + (n.configLag ? ", " + n.configLag + " behind" : "")],
                     ["kube node", n.kubeNode], ["pod", n.pod], ["config source", n.configSource],
                     ["host load", n.host && n.host.latest ? n.host.latest.load1 : ""],
                     ["host memory", n.host && n.host.latest ? pct(n.host.latest.memUsedPercent) : ""]],
            actions: []
        }
    };
}

function loadDrill(drill, opts, api, done) {
    if (drill.kind === "queries") {
        var o = { filter: drill.group || "", query: opts.query, client: drill.client };
        if (opts.filter) o.filter = opts.filter;
        return wrap(api, logPath(o, drill.status || "", false), done, logRows);
    }
    if (drill.kind === "clients") {
        return wrap(api, "/stats/top?kind=clients&hour=rolling&limit=200&group=" + enc(drill.group), done, function (d) {
            return { rows: (d.items || []).map(function (c) { return clientRow(c); }) };
        });
    }
    if (drill.kind === "device") {
        // A device opened from a log row: its detail first, then its queries.
        return wrap(api, "/stats/top?kind=clients&hour=rolling&limit=500", done, function (d) {
            var found = null;
            (d.items || []).forEach(function (c) { if (c.key === drill.ip) found = c; });
            var row = clientRow(found || { key: drill.ip, name: drill.name, groups: drill.group ? [drill.group] : [] });
            row.chip = "device";
            return { rows: [row], open: 0 };
        });
    }
    done({ rows: [], error: "Unknown list " + drill.kind });
}

function matches(text, query) { return !query || String(text).toLowerCase().indexOf(query.toLowerCase()) >= 0; }

function load(section, tab, opts, api, done) {
    if (opts.drill) { loadDrill(opts.drill, opts, api, done); return; }
    switch (section + "/" + tab) {
    case "log/all":
        return wrap(api, logPath(opts, "", false), done, logRows);
    case "log/blocked":
        return wrap(api, logPath(opts, "blocked", false), done, logRows);
    case "log/allowed":
        return wrap(api, logPath(opts, "blocked", true), done, logRows);

    case "devices/active":
        return wrap(api, "/stats/top?kind=clients&hour=rolling&limit=200" + (opts.filter ? "&group=" + enc(opts.filter) : ""), done, function (d) {
            return { rows: (d.items || []).filter(function (c) { return matches((c.name || "") + " " + c.key, opts.query); })
                                         .map(function (c) { return clientRow(c); }),
                     note: "last hour" };
        });
    case "devices/named":
        return wrap(api, "/clients", done, function (d) {
            return { rows: (d.items || []).filter(function (c) { return matches(c.name + " " + (c.match || []).join(" "), opts.query); }).map(function (c) {
                var ip = "";
                (c.match || []).forEach(function (m) { if (!ip && /^[0-9.]+$|^[0-9a-f:]+$/i.test(m) && m.indexOf("/") < 0) ip = m; });
                var groups = c.effectiveGroups || c.groups || [];
                var row = clientRow({ key: ip || (c.match || [""])[0], name: c.name, groups: groups });
                row.sub = join([(c.match || []).join(", "), groups.join(", ")]);
                row.chip = c.source === "file" ? "" : words(c.source);
                row.detail.fields = row.detail.fields.concat([["matched by", (c.match || []).join(", ")], ["groups from", words(c.groupsFrom)], ["source", c.source]]);
                return row;
            }) };
        });
    case "devices/sites":
        return wrap(api, "/groups", done, function (d) {
            sites = (d.items || []).map(function (g) { return g.name; });
            return { rows: (d.items || []).map(function (g) { return siteRow(g); }) };
        });

    case "rules/quick":
        return wrap(api, "/rules", done, function (d) {
            return { rows: (d.items || []).map(ruleRow) };
        });
    case "rules/pauses":
        return wrap(api, "/blocking", done, function (d) {
            var rows = [];
            (d.items || []).forEach(function (n) {
                (n.pauses || []).forEach(function (p) {
                    var who = p.group ? "site " + p.group : "everyone";
                    rows.push({ title: who, chip: "paused", sub: join([n.node ? "node " + n.node : "", "until " + until(p.until)]),
                                right: duration(p.secondsLeft) + " left",
                                detail: { title: "Blocking paused for " + who, chip: "paused",
                                          fields: [["until", until(p.until)], ["left", duration(p.secondsLeft)], ["node", n.node || "every node"]],
                                          actions: [act("Resume now", "POST", "/blocking/resume", { body: p.group ? { group: p.group } : {} })] } });
                });
            });
            return { rows: rows, note: rows.length ? "" : "blocking is on everywhere" };
        });

    case "system/nodes":
        return wrap(api, "/cluster", done, function (d) {
            if (!d.enabled) {
                var h = d.host && d.host.latest ? d.host.latest : {};
                return { rows: [{ title: "Standalone node", chip: d.healthy ? "ok" : "error", sub: join([h.os, h.arch]),
                                  right: h.load1 !== undefined ? "load " + h.load1 : "",
                                  detail: { title: "Standalone node", chip: d.healthy ? "ok" : "error",
                                            fields: [["os", h.os], ["kernel", h.kernel], ["cpus", h.cpus], ["load", h.load1],
                                                     ["memory", pct(h.memUsedPercent)], ["disk", pct(h.diskUsedPercent)],
                                                     ["query log", bytes(h.qlogBytes)], ["temperature", h.temperatureC ? h.temperatureC + " °C" : ""]],
                                            actions: [] } }] };
            }
            var rows = (d.nodes || []).map(nodeRow);
            (d.checks || []).forEach(function (c) {
                if (c.ok === false || c.status === "fail" || c.state === "fail")
                    rows.push({ title: c.name || c.id || "check", chip: "failing", sub: c.fix || c.detail || "",
                                detail: { title: c.name || c.id || "check", chip: "failing", text: c.fix || c.detail || "", fields: [], actions: [] } });
            });
            return { rows: rows, note: d.healthy ? "healthy" : "unhealthy" };
        });
    case "system/lists":
        return wrap(api, "/lists", done, function (d) {
            return { rows: (d.items || []).map(function (l) {
                var state = !l.enabled ? "off" : l.state;
                return { title: l.name, chip: state, sub: join([l.kind, l.mode, l.source, plural(l.entries || 0, "entry", "entries")]),
                         right: l.hits !== undefined ? num(l.hits) + " hits" : "",
                         detail: { title: l.name, chip: state,
                                   fields: [["kind", l.kind], ["mode", l.mode], ["source", l.source], ["url", l.url], ["entries", num(l.entries)],
                                            ["unique", num(l.unique)], ["hits", num(l.hits)], ["size", bytes(l.bytes)],
                                            ["checked", l.lastCheckedUnixSeconds ? day(new Date(l.lastCheckedUnixSeconds * 1000).toISOString()) : ""],
                                            ["changed", l.lastChangedUnixSeconds ? day(new Date(l.lastChangedUnixSeconds * 1000).toISOString()) : ""],
                                            ["error", l.error]],
                                   actions: [] } };
            }) };
        });
    case "system/upstreams":
        return wrap(api, "/upstreams", done, function (d) {
            return { rows: (d.items || []).map(function (s) {
                var state = s.healthy === false ? "failing" : s.state || (s.healthy ? "ok" : "");
                var fields = [];
                for (var k in s) {
                    var v = s[k];
                    if (v === null || typeof v === "object") continue;
                    fields.push([words(k), String(v)]);
                }
                return { title: s.name || s.address || s.url, chip: state, sub: join([s.address || s.url, s.protocol]),
                         right: s.p90Ms !== undefined ? num(s.p90Ms) + " ms" : "",
                         detail: { title: s.name || s.address, chip: state, fields: fields, actions: [] } };
            }), note: (d.items || []).length ? "" : "none configured" };
        });
    case "system/account":
        return wrap(api, "/auth/me", done, function (m) {
            return { rows: [{ title: m.username, chip: m.role, sub: "signed in with " + m.via,
                              detail: { title: m.username, chip: m.role,
                                        text: m.role === "viewer" ? "This token reads only: pausing and rules are refused." : "",
                                        fields: [["role", m.role], ["via", m.via], ["two-factor", m.totpEnabled ? "on" : "off"]],
                                        actions: [act("Sign out of this tablet", "", "", { local: "unpair", confirm: true })] } }] };
        });
    }
    done({ rows: [], error: "Unknown screen " + section + "/" + tab });
}

// ---- home

function loadHome(api, update) {
    var home = { info: null, hour: null, day: null, week: null, series: null, groups: null, cluster: null,
                 domains: null, blocked: null, clients: null, blocking: null, errors: [] };
    function part(name, path, pick) {
        api("GET", path, null, function (err, data) {
            if (err) home.errors.push(name + ": " + err.message);
            else {
                try { home[name] = pick ? pick(data) : data; } catch (e) { home.errors.push(name + ": " + e); }
            }
            update(home);
        });
    }
    part("info", "/system/info");
    part("hour", "/stats/summary?from=-1h");
    part("day", "/stats/summary?from=-24h");
    part("week", "/stats/summary?from=-7d");
    part("series", "/stats/timeseries?from=-24h&step=hour", function (d) { return d.items || []; });
    part("groups", "/groups", function (d) {
        sites = (d.items || []).map(function (g) { return g.name; });
        return d.items || [];
    });
    part("cluster", "/cluster");
    part("blocking", "/blocking", function (d) {
        var out = [];
        (d.items || []).forEach(function (n) { (n.pauses || []).forEach(function (p) { out.push(p); }); });
        return out;
    });
    part("domains", "/stats/top?kind=domains&limit=6&from=-24h", function (d) { return d.items || []; });
    part("blocked", "/stats/top?kind=blocked&limit=6&from=-24h", function (d) { return d.items || []; });
    part("clients", "/stats/top?kind=clients&hour=rolling&limit=6", function (d) { return d.items || []; });
}

// Hourly bars of the last day: [{t, total, blocked}], oldest first, with the
// empty hours filled in. The hourly rollup lags behind the clock, so the
// current hour comes from the last 60 minutes' summary when it is missing.
function hourly(series, lastHour) {
    var now = Math.floor(Date.now() / 3600000) * 3600, byHour = {};
    (series || []).forEach(function (b) {
        var h = Math.floor(b.startUnixSeconds / 3600) * 3600;
        var e = byHour[h] || { total: 0, blocked: 0 };
        e.total += b.total || 0;
        e.blocked += (b.byStatus && b.byStatus.blocked) || 0;
        byHour[h] = e;
    });
    var out = [];
    for (var i = 23; i >= 0; i--) {
        var t = now - i * 3600, e = byHour[t] || { total: 0, blocked: 0 };
        out.push({ t: t, total: e.total, blocked: e.blocked });
    }
    // The last 60 minutes overlap the previous hour's bucket: only what
    // exceeds that bucket can belong to the current hour.
    if (lastHour && out[23].total === 0) {
        out[23].total = Math.max(0, (lastHour.queries || 0) - out[22].total);
        out[23].blocked = Math.max(0, (lastHour.blocked || 0) - out[22].blocked);
    }
    return out;
}
