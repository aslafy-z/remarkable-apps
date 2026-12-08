// Seeded pseudo-random numbers (mulberry32), so that a seed always yields
// the same puzzle: the daily puzzle and the tests rely on it.

export function make(seed) {
    let a = seed >>> 0;
    return function () {
        a = (a + 0x6D2B79F5) >>> 0;
        let t = a;
        t = Math.imul(t ^ (t >>> 15), t | 1);
        t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
        return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
    };
}

export function int(rnd, n) {
    return Math.floor(rnd() * n);
}

export function shuffle(rnd, list) {
    for (let i = list.length - 1; i > 0; i--) {
        const j = Math.floor(rnd() * (i + 1));
        const t = list[i];
        list[i] = list[j];
        list[j] = t;
    }
    return list;
}

// Seed derived from a text, used for the daily puzzle ("2026-12-04/sudoku").
export function hash(text) {
    let h = 2166136261;
    for (let i = 0; i < text.length; i++) {
        h ^= text.charCodeAt(i);
        h = Math.imul(h, 16777619);
    }
    return h >>> 0;
}
