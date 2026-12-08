.pragma library

// Shared by every Touch surface. On the tablet one finger tap can reach two
// surfaces: the rail rebuilds under the finger and the new item takes the
// same touch as a second tap. A tap that follows an accepted one within
// this window is dropped.
var WINDOW_MS = 300;
var last = 0;

function accept() {
    var now = Date.now();
    if (now - last < WINDOW_MS) return false;
    last = now;
    return true;
}

function reset() { last = 0; }
