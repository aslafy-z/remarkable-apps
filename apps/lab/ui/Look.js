.pragma library

// Sections of the rail and their tabs. The companion builds the rows; this
// file only names the screens and decides which status words are loud.

var sections = [
    { id: "home", label: "Home", tabs: [] },
    { id: "alerts", label: "Alerts", tabs: [["open", "Open"], ["unacked", "Unacked"], ["closed", "Closed"], ["oncall", "On call"]] },
    { id: "ntfy", label: "Inbox", tabs: [["all", "All"], ["urgent", "Urgent"], ["topics", "Topics"]] },
    { id: "status", label: "Status", tabs: [["monitors", "Monitors"], ["incidents", "Incidents"], ["maintenance", "Maintenance"]] },
    { id: "argocd", label: "ArgoCD", tabs: [["problems", "Problems"], ["all", "All"]] },
    { id: "services", label: "Services", tabs: [["all", "All"], ["unreachable", "Unreachable"]] },
    { id: "setup", label: "Setup", tabs: [] }
];

function section(id) {
    for (var i = 0; i < sections.length; i++)
        if (sections[i].id === id) return sections[i];
    return sections[0];
}

var loud = ["unacked", "urgent", "down", "degraded", "sync failed", "compare error", "error",
            "outofsync", "missing", "nobody", "investigating", "timeout", "no route", "no dns",
            "tls error", "not paired", "high"];

function isAlarming(label) {
    var s = String(label || "").toLowerCase();
    return loud.indexOf(s) >= 0 || /^http 5/.test(s);
}

function join(parts) {
    var out = [];
    for (var i = 0; i < parts.length; i++)
        if (parts[i] !== undefined && parts[i] !== null && parts[i] !== "") out.push(parts[i]);
    return out.join("  ·  ");
}

// matches is the name filter of the lists: every word must appear in the
// title or the second column.
function matches(row, query) {
    if (!query) return true;
    var hay = (String(row.title || "") + " " + String(row.sub || "")).toLowerCase();
    var words = query.toLowerCase().split(/\s+/);
    for (var i = 0; i < words.length; i++)
        if (words[i] !== "" && hay.indexOf(words[i]) < 0) return false;
    return true;
}
