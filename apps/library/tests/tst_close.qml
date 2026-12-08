import QtQuick 2.15
import QtTest 1.2
import "../ui" as App

// Close and the bottom-edge swipe close the window and nothing else: the
// companion keeps running (a backend that exits crashed xochitl).
Item {
    id: scene
    width: 1404
    height: 1872

    App.Main {
        id: app
        // Nothing listens there: the app stays on its starting screen.
        base: "http://127.0.0.1:9"
    }

    SignalSpy { id: closed; target: app; signalName: "close" }

    TestCase {
        name: "Close"
        when: windowShown

        function swipe(x, y, dx, dy) {
            mousePress(scene, x, y);
            mouseMove(scene, x + dx / 2, y + dy / 2);
            mouseMove(scene, x + dx, y + dy);
            mouseRelease(scene, x + dx, y + dy);
        }

        function test_close_button_closes() {
            closed.clear();
            // Close sits at the top of the right rail.
            mouseClick(scene, 1282, 143);
            compare(closed.count, 1);
        }

        function test_bottom_swipe_closes() {
            closed.clear();
            swipe(600, 1860, 0, -400);
            compare(closed.count, 1);
        }

        function test_sync_line() {
            compare(app.syncLine({ synced: 0 }), "");
            var t = new Date(2026, 11, 2, 6, 5).getTime() / 1000;
            compare(app.syncLine({ synced: t, offline: false }), "synchro 06:05");
            compare(app.syncLine({ synced: t, offline: true }), "hors ligne · 06:05");
        }
    }
}
