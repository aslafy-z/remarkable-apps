.pragma library

// Game rules, independent of the UI so that they can be tested alone.
.import "Words.js" as Words

var LENGTH = 5;
var TRIES = 6;

// Letter marks, for tiles and keys.
var NONE = 0;     // not tried yet
var ABSENT = 1;   // not in the word
var PRESENT = 2;  // in the word, elsewhere
var CORRECT = 3;  // in the word, at this place

// First day of the daily word, local time.
var EPOCH = new Date(2026, 0, 1);

var LANGS = {
    fr: {
        key: "fr", name: "Français",
        answers: Words.FR_ANSWERS, guesses: Words.FR_GUESSES,
        rows: ["AZERTYUIOP", "QSDFGHJKLM", "WXCVBN"]
    },
    en: {
        key: "en", name: "English",
        answers: Words.EN_ANSWERS, guesses: Words.EN_GUESSES,
        rows: ["QWERTYUIOP", "ASDFGHJKL", "ZXCVBNM"]
    }
};

function lang(key) {
    return LANGS[key] || LANGS.fr;
}

function count(list) {
    return list.length / LENGTH;
}

function wordAt(list, i) {
    return list.substr(i * LENGTH, LENGTH);
}

// Binary search in a sorted run of 5-letter words.
function inList(list, word) {
    var lo = 0, hi = count(list) - 1;
    while (lo <= hi) {
        var mid = (lo + hi) >> 1, w = wordAt(list, mid);
        if (w === word)
            return true;
        if (w < word)
            lo = mid + 1;
        else
            hi = mid - 1;
    }
    return false;
}

function isWord(l, word) {
    return inList(l.guesses, word);
}

// Days since EPOCH for a local date.
function dayNumber(date) {
    var d = new Date(date.getFullYear(), date.getMonth(), date.getDate());
    return Math.round((d - EPOCH) / 86400000);
}

// The answers are stored in a fixed shuffled order; the daily word walks it.
function dailyWord(l, day) {
    var n = count(l.answers);
    return wordAt(l.answers, ((day % n) + n) % n);
}

function randomWord(l, rand) {
    rand = rand || Math.random;
    return wordAt(l.answers, Math.floor(rand() * count(l.answers)));
}

// Marks for one guess, with repeated letters handled as the game does:
// exact places first, then each remaining letter of the answer can mark
// one other tile as present.
function score(guess, answer) {
    var marks = [], left = {}, i, c;
    for (i = 0; i < LENGTH; i++) {
        if (guess[i] === answer[i]) {
            marks.push(CORRECT);
        } else {
            marks.push(ABSENT);
            c = answer[i];
            left[c] = (left[c] || 0) + 1;
        }
    }
    for (i = 0; i < LENGTH; i++) {
        c = guess[i];
        if (marks[i] === ABSENT && left[c]) {
            marks[i] = PRESENT;
            left[c]--;
        }
    }
    return marks;
}

// Best mark seen for each letter, for the keyboard.
function keyMarks(guesses, answer) {
    var out = {};
    for (var g = 0; g < guesses.length; g++) {
        var m = score(guesses[g], answer);
        for (var i = 0; i < LENGTH; i++) {
            var c = guesses[g][i];
            if (!out[c] || out[c] < m[i])
                out[c] = m[i];
        }
    }
    return out;
}

function won(guesses, answer) {
    return guesses.length > 0 && guesses[guesses.length - 1] === answer;
}

function over(guesses, answer) {
    return won(guesses, answer) || guesses.length >= TRIES;
}

// Statistics of one language: games played and won, current and best
// streak of daily wins, and how many games were won in 1 to 6 tries.
function emptyStats() {
    return { played: 0, won: 0, streak: 0, best: 0, lastDay: -9999, dist: [0, 0, 0, 0, 0, 0] };
}

// Returns a new stats object after a finished game. Only daily games count
// for the streak; it breaks on a lost day or a skipped day.
function record(stats, guesses, answer, day) {
    var s = JSON.parse(JSON.stringify(stats || emptyStats()));
    var ok = won(guesses, answer);
    s.played++;
    if (ok) {
        s.won++;
        s.dist[guesses.length - 1]++;
    }
    if (day !== undefined && day !== null) {
        if (ok)
            s.streak = s.lastDay === day - 1 ? s.streak + 1 : 1;
        else
            s.streak = 0;
        s.lastDay = day;
        if (s.streak > s.best)
            s.best = s.streak;
    }
    return s;
}

// A daily streak that skipped yesterday is broken.
function currentStreak(stats, today) {
    if (!stats || stats.lastDay < today - 1)
        return 0;
    return stats.streak;
}
