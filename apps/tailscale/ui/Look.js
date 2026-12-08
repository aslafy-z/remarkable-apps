.pragma library

// Wording shared by the home page, the lists and the details.

// What the screen says about tailscaled's BackendState.
function stateLabel(st) {
    if (!st || st.state === undefined)
        return "Waiting for tailscaled…";
    if (!st.loggedIn || st.state === "NeedsLogin")
        return "Signed out";
    switch (st.state) {
    case "Running": return "Connected";
    case "Starting": return "Connecting…";
    case "Stopped": return "Disconnected";
    case "NeedsMachineAuth": return "Waiting for approval";
    case "NoState": return "Starting…";
    }
    return st.state;
}

function isUp(st) {
    return st.state === "Running" || st.state === "Starting";
}

// The second line of a device row.
function peerMeta(p) {
    const parts = [];
    if (p.ipv4)
        parts.push(p.ipv4);
    if (p.os)
        parts.push(p.os);
    parts.push(p.seen);
    if (p.online && p.link)
        parts.push(p.link);
    if (p.tags && p.tags.length > 0)
        parts.push(p.tags.join(" "));
    else if (p.owner)
        parts.push(p.owner);
    return parts.join(" · ");
}

// Label/value pairs of the device page, empty values left out.
function peerFacts(p) {
    const rows = [
        ["Status", p.seen],
        ["Connection", p.online ? p.link : ""],
        ["IPv4", p.ipv4],
        ["IPv6", p.ipv6],
        ["DNS name", p.dns],
        ["OS", p.os],
        ["Owner", p.owner],
        ["Tags", (p.tags || []).join(", ")],
        ["Subnet routes", (p.routes || []).join(", ")],
        ["Exit node", p.exit ? "In use" : (p.exitOption ? "Available" : "")],
        ["Location", p.location],
        ["Shared in", p.shared ? "Yes" : ""],
        ["Received", p.online ? p.rx : ""],
        ["Sent", p.online ? p.tx : ""],
        ["Key", p.expiry]
    ];
    return rows.filter(r => r[1] !== undefined && r[1] !== "").map(r => ({ label: r[0], value: r[1] }));
}
