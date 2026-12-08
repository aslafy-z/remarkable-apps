.pragma library

// Backend events shared by the tests and the screenshots.

function peers() {
    const out = [
        { id: "nBrume", name: "gateway", dns: "gateway.tail1.ts.net", ipv4: "100.64.0.97", ipv6: "fd7a:115c:a1e0::1", os: "linux", owner: "me@example.com", tags: [], online: true, seen: "Online", active: true, link: "Direct", rx: "3.0 MB", tx: "1.1 MB", exit: false, exitOption: true, shared: false, expiry: "", routes: ["192.0.2.0/24"], location: "" },
        { id: "nLaptop", name: "laptop", dns: "laptop.tail1.ts.net", ipv4: "100.64.0.3", ipv6: "", os: "linux", owner: "me@example.com", tags: [], online: true, seen: "Online", active: false, link: "Relay par", rx: "0 B", tx: "0 B", exit: false, exitOption: false, shared: false, expiry: "Key expires in 12 days", routes: [], location: "" },
        { id: "nParis", name: "paris-exit", dns: "paris-exit.tail1.ts.net", ipv4: "100.64.0.9", ipv6: "", os: "linux", owner: "", tags: ["tag:exit"], online: true, seen: "Online", active: false, link: "Direct", rx: "0 B", tx: "0 B", exit: false, exitOption: true, shared: false, expiry: "", routes: [], location: "Paris, France" }
    ];
    for (let i = 0; i < 20; i++)
        out.push({ id: "nOld" + i, name: "old-" + i, dns: "old-" + i + ".tail1.ts.net", ipv4: "100.64.1." + i, os: "windows", owner: "other@example.com", tags: [], online: false, seen: "Seen " + (i + 1) + " days ago", link: "", rx: "0 B", tx: "0 B", exitOption: false, routes: [] });
    return out;
}

function running(req) {
    return {
        ev: "status", req: req || 0, state: "Running", wantRunning: true, loggedIn: true, authURL: "", version: "1.104.5", userspace: true,
        self: { id: "nSelf", name: "remarkable", dns: "remarkable.tail1.ts.net", ipv4: "100.64.0.1", ipv6: "fd7a::1", os: "linux", online: true, seen: "Online" },
        tailnet: "me@example.com", account: "me@example.com", domain: "tail1.ts.net", health: [],
        exitNode: "", exitNodeName: "",
        prefs: { routeAll: false, ssh: false, lanAccess: false, shieldsUp: false, corpDNS: true, hostname: "" },
        peers: peers(),
        profiles: [
            { id: "p1", account: "me@example.com", tailnet: "tail1.ts.net", current: true },
            { id: "p2", account: "lab@example.com", tailnet: "lab.ts.net", current: false }
        ],
        time: "10:00"
    };
}

function loggedOut(req) {
    return {
        ev: "status", req: req || 0, state: "NeedsLogin", wantRunning: false, loggedIn: false, authURL: "", version: "1.104.5", userspace: true,
        self: null, tailnet: "", account: "", domain: "", health: [], exitNode: "", exitNodeName: "",
        prefs: { routeAll: false, ssh: false, lanAccess: false, shieldsUp: false, corpDNS: true, hostname: "" },
        peers: [], profiles: [], time: "10:00"
    };
}

function stopped(req) {
    const ev = running(req);
    ev.state = "Stopped";
    ev.wantRunning = false;
    return ev;
}
