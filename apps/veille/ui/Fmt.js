.pragma library

// Formatting helpers shared by the views.

var sectionNames = {
    infra: "Infra · SRE · K8s",
    linux: "Linux · systèmes",
    secu: "Sécurité",
    dev: "Dev · langages",
    ia: "IA",
    hard: "Électronique · hardware",
    sci: "Sciences",
    oss: "Open source",
    saved: "À lire"
};

var sectionShort = {
    infra: "Infra", linux: "Linux", secu: "Sécu", dev: "Dev", ia: "IA", hard: "Élec", sci: "Sciences", oss: "OSS"
};

var sectionOrder = ["infra", "linux", "secu", "dev", "ia", "hard", "sci", "oss"];

var days = ["dim.", "lun.", "mar.", "mer.", "jeu.", "ven.", "sam."];
var months = ["janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."];

function pad(n) {
    return n < 10 ? "0" + n : "" + n;
}

function hhmm(unix) {
    if (!unix)
        return "--:--";
    var d = new Date(unix * 1000);
    return pad(d.getHours()) + ":" + pad(d.getMinutes());
}

function dateLong(d) {
    return days[d.getDay()] + " " + d.getDate() + " " + months[d.getMonth()];
}

// "aujourd'hui", "hier", or the short weekday and date.
function day(unix, nowMs) {
    if (!unix)
        return "";
    var d = new Date(unix * 1000);
    var now = new Date(nowMs);
    var start = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime();
    if (d.getTime() >= start)
        return "";
    if (d.getTime() >= start - 86400000)
        return "hier";
    if (d.getTime() >= start - 6 * 86400000)
        return days[d.getDay()];
    return d.getDate() + " " + months[d.getMonth()];
}

// Sync state for headers: "synchro 07:02" or "hors ligne · 07:02".
function syncLabel(syncing, offline, lastSync) {
    if (syncing)
        return "synchro…";
    if (offline)
        return "hors ligne · " + hhmm(lastSync);
    return lastSync ? "synchro " + hhmm(lastSync) : "jamais synchronisé";
}

// Badge line of a row, as styled text: bold above the thresholds.
function badges(row) {
    var parts = [];
    function part(label, value, strong) {
        var t = label + " " + value;
        parts.push(strong ? "<b>" + t + "</b>" : t);
    }
    if (row.hn)
        part("HN", row.hn, row.hn >= 300);
    if (row.lob)
        part("Lob", row.lob, row.lob >= 50);
    if (row.gh)
        part("GH", row.gh, row.gh >= 1000);
    if (row.pp)
        part("HF", row.pp, row.pp >= 40);
    if (row.n >= 2)
        part(row.n + "", "src", row.n >= 3);
    return parts.join(" · ");
}

function megabytes(bytes) {
    return Math.round(bytes / 1048576) + " Mo";
}
