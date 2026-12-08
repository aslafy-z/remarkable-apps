.pragma library

// Calendar arithmetic and French wording. Dates are JS Date objects at
// local midnight; the backend speaks "YYYY-MM-DD" in the same zone.

var dayShort = ["dim.", "lun.", "mar.", "mer.", "jeu.", "ven.", "sam."];
var dayLong = ["dimanche", "lundi", "mardi", "mercredi", "jeudi", "vendredi", "samedi"];
var monthLong = ["janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"];
var monthShort = ["janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."];

function pad(n) {
    return n < 10 ? "0" + n : "" + n;
}

function iso(d) {
    return d.getFullYear() + "-" + pad(d.getMonth() + 1) + "-" + pad(d.getDate());
}

function parse(s) {
    const p = s.split("-");
    return new Date(Number(p[0]), Number(p[1]) - 1, Number(p[2]));
}

function midnight(d) {
    return new Date(d.getFullYear(), d.getMonth(), d.getDate());
}

function addDays(d, n) {
    return new Date(d.getFullYear(), d.getMonth(), d.getDate() + n);
}

// Same day of the month n months later, clamped to the month's length.
function addMonths(d, n) {
    const last = new Date(d.getFullYear(), d.getMonth() + n + 1, 0).getDate();
    return new Date(d.getFullYear(), d.getMonth() + n, Math.min(d.getDate(), last));
}

// Monday of the week holding d.
function weekStart(d) {
    return addDays(d, -((d.getDay() + 6) % 7));
}

// First cell of a six-week month grid: the Monday on or before the 1st.
function monthGridStart(d) {
    return weekStart(new Date(d.getFullYear(), d.getMonth(), 1));
}

function sameDay(a, b) {
    return a.getFullYear() === b.getFullYear() && a.getMonth() === b.getMonth() && a.getDate() === b.getDate();
}

// ISO 8601 week number.
function weekNumber(d) {
    const t = new Date(d.getFullYear(), d.getMonth(), d.getDate() + 3 - (d.getDay() + 6) % 7);
    const firstThursday = new Date(t.getFullYear(), 0, 4);
    return 1 + Math.round(((t - firstThursday) / 86400000 - 3 + (firstThursday.getDay() + 6) % 7) / 7);
}

function capital(s) {
    return s.charAt(0).toUpperCase() + s.slice(1);
}

// "mercredi 2 décembre 2026"
function longDate(d, withYear) {
    return dayLong[d.getDay()] + " " + d.getDate() + " " + monthLong[d.getMonth()] + (withYear ? " " + d.getFullYear() : "");
}

// "mer. 2 déc."
function shortDate(d) {
    return dayShort[d.getDay()] + " " + d.getDate() + " " + monthShort[d.getMonth()];
}

// What the backend is asked for, per view: first day and number of days.
function period(view, cursor) {
    switch (view) {
    case "day":
        return { from: cursor, days: 1 };
    case "week":
        return { from: weekStart(cursor), days: 7 };
    case "month":
        return { from: monthGridStart(cursor), days: 42 };
    }
    return { from: cursor, days: 28 };
}

// The cursor one period later (step 1) or earlier (step -1).
function step(view, cursor, n) {
    switch (view) {
    case "day":
        return addDays(cursor, n);
    case "week":
        return addDays(cursor, 7 * n);
    case "month":
        return addMonths(cursor, n);
    }
    return addDays(cursor, 28 * n);
}

function title(view, cursor) {
    switch (view) {
    case "day":
        return capital(longDate(cursor, true));
    case "week": {
        const a = weekStart(cursor);
        const b = addDays(a, 6);
        const left = a.getMonth() === b.getMonth() ? String(a.getDate()) : a.getDate() + " " + monthShort[a.getMonth()];
        return "Semaine " + weekNumber(a) + " · " + left + " – " + b.getDate() + " " + monthShort[b.getMonth()] + " " + b.getFullYear();
    }
    case "month":
        return capital(monthLong[cursor.getMonth()]) + " " + cursor.getFullYear();
    }
    const end = addDays(cursor, 27);
    return "Du " + shortDate(cursor) + " au " + shortDate(end) + " " + end.getFullYear();
}

// "09:30–10:30", "jusqu'à 08:00", "dès 23:00", "journée".
function span(it) {
    if (it.ad)
        return "journée";
    if (it.s && it.e)
        return it.s === it.e ? it.s : it.s + "–" + it.e;
    if (it.s)
        return "dès " + it.s;
    if (it.e)
        return "→ " + it.e;
    return "journée";
}

// Short form for narrow cells: start time only, "9h30", "14h".
function startLabel(it) {
    if (it.ad)
        return "";
    if (!it.s)
        return "→";
    const h = Number(it.s.slice(0, 2));
    const m = it.s.slice(3);
    return h + "h" + (m === "00" ? "" : m);
}

// Columns for the timed events of one day: overlapping events sit side
// by side. Returns [{it, col, cols, top, bottom}] with minutes; short
// events get at least minMinutes of height.
function layoutDay(items, minMinutes) {
    const timed = items.filter(it => !it.ad).slice().sort((a, b) => a.sm - b.sm || b.em - a.em);
    const out = [];
    let cluster = [];
    let colsEnd = [];
    let clusterEnd = -1;
    function flush() {
        for (const c of cluster)
            c.cols = colsEnd.length;
        cluster = [];
        colsEnd = [];
    }
    for (const it of timed) {
        const top = it.sm;
        const bottom = Math.max(it.em, it.sm + minMinutes);
        if (cluster.length > 0 && top >= clusterEnd) {
            flush();
            clusterEnd = -1;
        }
        let col = colsEnd.findIndex(end => end <= top);
        if (col < 0) {
            col = colsEnd.length;
            colsEnd.push(bottom);
        } else {
            colsEnd[col] = bottom;
        }
        const placed = { it: it, col: col, cols: 1, top: top, bottom: bottom };
        cluster.push(placed);
        out.push(placed);
        clusterEnd = Math.max(clusterEnd, bottom);
    }
    flush();
    return out;
}

// Hours shown by the day grid: from the first event's hour to the last
// event's end, at least ten hours (8:00 to 18:00 on an empty day).
function hourRange(items) {
    let first = 24;
    let last = 0;
    for (const it of items) {
        if (it.ad)
            continue;
        first = Math.min(first, Math.floor(it.sm / 60));
        last = Math.max(last, Math.ceil(it.em / 60));
    }
    if (first > last)
        return { first: 8, last: 18 };
    last = Math.max(last, first + 10);
    if (last > 24) {
        first = Math.max(0, first - (last - 24));
        last = 24;
    }
    return { first: first, last: last };
}

// Rows of the list view: a header per day that has events, then its
// events. Days without events are left out.
function listRows(days) {
    const rows = [];
    for (const d of days || []) {
        if (d.i.length === 0 && !d.more)
            continue;
        rows.push({ head: true, d: d.d });
        for (const it of d.i)
            rows.push({ head: false, d: d.d, it: it });
        if (d.more)
            rows.push({ head: false, d: d.d, more: d.more });
    }
    return rows;
}

// Pages of list rows: n rows each, and never a day header alone at the
// bottom of a page.
function paginate(rows, n) {
    const pages = [];
    let i = 0;
    while (i < rows.length) {
        let end = Math.min(rows.length, i + n);
        if (end < rows.length && end - i > 1 && rows[end - 1].head)
            end -= 1;
        pages.push(rows.slice(i, end));
        i = end;
    }
    return pages.length > 0 ? pages : [[]];
}

// When a calendar was last downloaded: "05:12" today, else "2 déc. 05:12".
// Absolute, so the screen does not redraw each minute.
function at(unix, now) {
    if (!unix)
        return "jamais";
    const d = new Date(unix * 1000);
    const hm = pad(d.getHours()) + ":" + pad(d.getMinutes());
    if (sameDay(d, now))
        return hm;
    return d.getDate() + " " + monthShort[d.getMonth()] + " " + hm;
}
