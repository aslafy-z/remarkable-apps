import QtQuick 2.15
import QtQuick.Window 2.15
import "ui"
import "ui/Physics.js" as P

// PC harness: plays the game with the autopilot, checks the ball never leaves
// the table, exercises the input zones and saves screenshots.
// Usage: QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software qml test.qml -- <out dir>
Window {
    id: win
    width: 1404
    height: 1872
    visible: true
    property string out: Qt.application.arguments[Qt.application.arguments.length - 1]
    property int failures: 0
    property var queue: []

    Main { id: app; running: false; settingsFile: win.out + "/settings.ini" }

    function check(ok, what) {
        if (!ok) {
            failures++;
            console.log("FAIL " + what);
        } else {
            console.log("ok   " + what);
        }
    }

    function px(lx, ly) {
        return Qt.point(lx * app.s, ly * app.s);
    }

    function simulate(seconds) {
        var b = app.st.ball, escaped = 0, drains = 0, bumps = 0, maxY = 0;
        for (var i = 0; i < seconds * 60; i++) {
            var before = app.st.balls;
            app.advance(1 / 60 / app.speed);
            if (app.st.balls !== before || app.over)
                drains++;
            b = app.st.ball;
            if (b.x < 40 - P.R || b.x > 960 + P.R || b.y < -P.R)
                escaped++;
            if (app.over)
                break;
        }
        return { escaped: escaped, drains: drains };
    }

    function runChecks() {
        // Input zones through the same entry point the handlers use.
        app.input("pen", true, px(200, 1300), "stylet");
        check(app.st.flips[0].up && !app.st.flips[1].up, "pen left lifts left flipper only");
        app.input("pen", true, px(700, 1300), "stylet");
        check(!app.st.flips[0].up && app.st.flips[1].up, "pen moved right switches flipper");
        app.input("pen", false, px(700, 1300), "stylet");
        check(!app.st.flips[1].up, "pen lifted drops flipper");
        app.input("pen", true, px(460, 1300), "stylet");
        check(app.st.flips[0].up && app.st.flips[1].up, "pen centre lifts both");
        app.input("pen", false, px(460, 1300), "stylet");

        // Plunger: drag down then lift.
        app.input("pen", true, px(920, 1200), "stylet");
        app.input("pen", true, px(920, 1420), "stylet");
        check(app.pull > 0.9, "plunger pull follows the pen (" + app.pull.toFixed(2) + ")");
        app.input("pen", false, px(920, 1420), "stylet");
        check(app.st.ball.vy < -2500, "release launches the ball (vy " + app.st.ball.vy.toFixed(0) + ")");
        var minY = 9999;
        for (var i = 0; i < 90; i++) {
            app.advance(1 / 60 / app.speed);
            minY = Math.min(minY, app.st.ball.y);
        }
        check(minY < 400, "full launch reaches the top (min y " + minY.toFixed(0) + ")");
    }

    function steps() {
        return [
            function() { app.newGame(); return "start"; },
            function() { runChecks(); return "launched"; },
            function() {
                app.newGame();
                app.autoplay = true;
                var r = simulate(20);
                check(r.escaped === 0, "ball stays on the table over 20 s (" + r.escaped + " escapes)");
                console.log("score after 20 s autoplay: " + app.score + ", balls " + app.balls);
                return "play";
            },
            function() {
                var before = app.score;
                var r = simulate(300);
                check(r.escaped === 0, "ball stays on the table over 5 min of autoplay");
                check(app.score > before, "autoplay keeps scoring (" + app.score + ")");
                app.autoplay = false;
                app.st.flips[0].up = false;
                app.st.flips[1].up = false;
                for (var i = 0; i < 20 && !app.over; i++) {
                    P.launch(app.st, Math.random());
                    r = simulate(30);
                    check(r.escaped === 0, "ball stays on the table without flippers");
                }
                check(app.over, "game ends after three drains without flippers");
                return "over";
            },
            function() { app.newGame(); app.paused = true; return "pause"; }
        ];
    }

    property int idx: 0
    Timer {
        id: timer
        interval: 300
        running: true
        onTriggered: {
            var list = win.steps();
            if (win.idx >= list.length) {
                console.log(win.failures === 0 ? "ALL CHECKS PASSED" : win.failures + " CHECK(S) FAILED");
                Qt.exit(win.failures === 0 ? 0 : 1);
                return;
            }
            var name = list[win.idx]();
            win.idx++;
            app.grabToImage(function(result) {
                result.saveToFile(win.out + "/" + name + ".png");
                timer.restart();
            });
        }
    }
}
