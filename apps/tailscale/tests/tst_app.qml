import QtQuick 2.15
import QtQuick.Window 2.15
import QtTest 1.2
import "fixtures.js" as F

// Drives the frontend at the rM2 screen size against the AppLoad mock in
// tests/mock, with the test playing the backend.
Item {
    id: screen

    width: 1404
    height: 1872

    Loader {
        id: loader
        anchors.fill: parent
    }

    SignalSpy {
        id: closeSpy
        signalName: "close"
    }

    TestCase {
        name: "Tailscale"
        when: windowShown

        property var app: null

        function init() {
            loader.source = "../ui/main.qml";
            tryCompare(loader, "status", Loader.Ready);
            app = loader.item;
        }

        function cleanup() {
            closeSpy.target = null;
            closeSpy.clear();
            app = null;
            loader.source = "";
        }

        function backend(event) {
            app.endpoint.messageReceived(1, JSON.stringify(event));
        }

        function lastOp(op) {
            const sent = app.endpoint.sent;
            for (let i = sent.length - 1; i >= 0; i--) {
                if (sent[i].op === op)
                    return sent[i];
            }
            return null;
        }

        function settle() {
            const win = screen.Window.window;
            if (isPolishScheduled(win))
                verify(waitForPolish(win), "the layout did not settle");
        }

        function button(name) {
            settle();
            const b = findChild(app, name);
            verify(b !== null, name + " exists");
            return b;
        }

        function tap(item) {
            settle();
            verify(item.visible, item.objectName + " visible");
            verify(item.enabled, item.objectName + " enabled");
            mouseClick(item);
        }

        function start(ev) {
            backend({ ev: "ready" });
            const req = lastOp("status").req;
            ev.req = req;
            backend(ev);
        }

        function test_readyAsksStatus() {
            backend({ ev: "ready" });
            verify(lastOp("status") !== null);
        }

        function test_watchdogResendsUntilBackendAnswers() {
            wait(2300);
            verify(lastOp("status") !== null, "watchdog asked for status");
        }

        function test_runningHome() {
            start(F.running());
            compare(findChild(app, "stateText").text, "Connected");
            compare(button("primaryButton").text, "Disconnect");
            verify(findChild(app, "userspaceNote").visible);
            tap(button("primaryButton"));
            compare(lastOp("down").op, "down");
            verify(app.busy);
            backend(F.stopped(lastOp("down").req));
            verify(!app.busy);
            compare(findChild(app, "stateText").text, "Disconnected");
            compare(button("primaryButton").text, "Connect");
            tap(button("primaryButton"));
            verify(lastOp("up") !== null);
        }

        function test_staleStatusIgnored() {
            start(F.running());
            app.refresh();
            const newer = lastOp("status").req;
            backend(F.stopped(newer));
            backend(F.running(newer - 1));
            compare(app.st.state, "Stopped");
            // A pushed snapshot always applies.
            backend(F.running(0));
            compare(app.st.state, "Running");
        }

        function test_loginFlow() {
            start(F.loggedOut());
            compare(findChild(app, "stateText").text, "Signed out");
            compare(button("primaryButton").text, "Sign in");
            verify(!button("devicesButton").enabled);
            tap(button("primaryButton"));
            compare(app.view, "login");
            const req = lastOp("login").req;
            backend({ ev: "login", req: req, state: "url", url: "https://login.tailscale.com/a/abc" });
            verify(findChild(app, "loginQR").visible);
            compare(findChild(app, "loginURL").text, "https://login.tailscale.com/a/abc");
            compare(button("loginButton").text, "New link");
            backend({ ev: "login", req: req, state: "done" });
            compare(app.view, "home");
            compare(app.notice, "Signed in.");
        }

        function test_loginErrorShown() {
            start(F.loggedOut());
            tap(button("primaryButton"));
            const req = lastOp("login").req;
            backend({ ev: "error", req: req, op: "login", message: "tailscaled is not running on the tablet." });
            compare(findChild(app, "loginError").text, "tailscaled is not running on the tablet.");
            compare(button("loginButton").text, "Sign in");
        }

        function test_devicesPagingAndDetail() {
            start(F.running());
            tap(button("devicesButton"));
            compare(app.view, "peers");
            verify(app.pageCount > 1);
            const first = findChild(app, "row-0");
            compare(first.peer.name, "gateway");
            tap(button("nextPage"));
            compare(app.page, 1);
            tap(button("filterButton"));
            compare(app.page, 0);
            compare(app.peerList.length, 3);
            tap(findChild(app, "row-0"));
            compare(app.view, "peer");
            compare(app.peer.name, "gateway");
            tap(button("useExitButton"));
            compare(lastOp("exitnode").id, "nBrume");
            tap(button("backButton"));
            compare(app.view, "peers");
            tap(button("backButton"));
            compare(app.view, "home");
        }

        function test_exitNodeChoice() {
            start(F.running());
            tap(button("exitButton"));
            compare(app.view, "exit");
            compare(app.exitList.length, 3);
            verify(findChild(app, "row-0").marked, "None is marked");
            tap(findChild(app, "row-2"));
            compare(lastOp("exitnode").id, "nParis");
            const ev = F.running(lastOp("exitnode").req);
            ev.exitNode = "nParis";
            ev.exitNodeName = "paris-exit";
            backend(ev);
            verify(findChild(app, "row-2").marked);
            tap(button("suggestButton"));
            const sreq = lastOp("suggest").req;
            backend({ ev: "done", req: sreq, op: "suggest", message: "nBrume" });
            compare(lastOp("exitnode").id, "nBrume");
            verify(app.busy, "exit node change in flight");
        }

        function test_settingsToggleAndError() {
            start(F.running());
            tap(button("settingsButton"));
            compare(app.view, "settings");
            tap(button("pref-ssh"));
            const req = lastOp("pref").req;
            compare(lastOp("pref").key, "ssh");
            compare(lastOp("pref").value, true);
            verify(button("pref-ssh").busy);
            backend({ ev: "error", req: req, op: "pref", message: "SSH is not supported here" });
            verify(!app.busy);
            compare(app.notice, "SSH is not supported here");
        }

        function test_signOutConfirmed() {
            start(F.running());
            tap(button("settingsButton"));
            tap(button("signOutButton"));
            compare(app.sheetKind, "signout");
            verify(lastOp("logout") === null);
            tap(button("option-yes"));
            verify(lastOp("logout") !== null);
            compare(app.view, "home");
        }

        function test_switchProfile() {
            start(F.running());
            tap(button("settingsButton"));
            tap(findChild(app, "profile-1"));
            compare(app.sheetKind, "profile");
            tap(button("option-yes"));
            compare(lastOp("profile").id, "p2");
        }

        function swipe(x, y, dx, dy) {
            mousePress(app, x, y);
            mouseMove(app, x + dx / 2, y + dy / 2);
            mouseMove(app, x + dx, y + dy);
            mouseRelease(app, x + dx, y + dy);
        }

        function test_closeButtonCloses() {
            start(F.running());
            closeSpy.target = app;
            tap(button("closeButton"));
            compare(closeSpy.count, 1);
            compare(app.endpoint.terminated, 0);
        }

        function test_edgeSwipeCloses() {
            start(F.running());
            closeSpy.target = app;
            settle();
            swipe(600, 1860, 0, -560);
            compare(closeSpy.count, 1);
            // The same movement started higher up does not close.
            swipe(600, 1200, 0, -560);
            compare(closeSpy.count, 1);
            compare(app.endpoint.terminated, 0);
        }

        function test_headerSynced() {
            const ev = F.running();
            ev.syncedAt = new Date(2026, 11, 2, 9, 41).getTime() / 1000;
            ev.offline = false;
            start(ev);
            compare(findChild(app, "homeBar").aside, "synchro 09:41");
        }

        function test_headerOffline() {
            const ev = F.running();
            ev.syncedAt = new Date(2026, 11, 2, 7, 5).getTime() / 1000;
            ev.offline = true;
            start(ev);
            compare(findChild(app, "homeBar").aside, "hors ligne · 07:05");
            compare(findChild(app, "stateText").text, "Connected");
        }
    }
}
