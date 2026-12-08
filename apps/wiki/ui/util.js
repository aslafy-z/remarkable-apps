.pragma library

// Formatting helpers for the French interface.

// 52341 -> "52 341", with no-break spaces.
function count(n) {
    const s = String(Math.round(n));
    let out = "";
    for (let i = 0; i < s.length; i++) {
        if (i > 0 && (s.length - i) % 3 === 0)
            out += " ";
        out += s[i];
    }
    return out;
}

// Bytes -> "1,4 Go", "237 Mo", "560 ko".
function size(bytes) {
    const units = [[1e9, "Go"], [1e6, "Mo"], [1e3, "ko"]];
    for (const [unit, name] of units) {
        if (bytes >= unit) {
            const v = bytes / unit;
            const text = v < 10 ? v.toFixed(1).replace(".", ",") : String(Math.round(v));
            return text + " " + name;
        }
    }
    return bytes + " o";
}

// ISO 639-3 code of a ZIM file -> two letters.
function language(code) {
    const known = { fra: "FR", eng: "EN", deu: "DE", spa: "ES", ita: "IT" };
    return known[code] || (code || "").toUpperCase();
}

const months = ["janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."];

function pad(n) {
    return n < 10 ? "0" + n : String(n);
}

// Unix seconds -> "aujourd'hui 14:32", "hier 09:10" or "3 déc. 09:10".
function when(unix, now) {
    const d = new Date(unix * 1000);
    const today = new Date(now.getFullYear(), now.getMonth(), now.getDate());
    const day = new Date(d.getFullYear(), d.getMonth(), d.getDate());
    const days = Math.round((today - day) / 86400000);
    const time = pad(d.getHours()) + ":" + pad(d.getMinutes());
    if (days === 0)
        return "aujourd'hui " + time;
    if (days === 1)
        return "hier " + time;
    return d.getDate() + " " + months[d.getMonth()] + (d.getFullYear() !== now.getFullYear() ? " " + d.getFullYear() : "") + " " + time;
}

// "14:32 · 78 %" for the status corner.
function status(now, battery) {
    const time = pad(now.getHours()) + ":" + pad(now.getMinutes());
    return battery >= 0 ? time + "\n" + battery + " %" : time;
}
