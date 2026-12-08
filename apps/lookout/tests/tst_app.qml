import QtQuick 2.15
import QtTest 1.2

// Drives the frontend at the rM2 screen size against the AppLoad mock, with
// the test playing the backend.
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
        name: "Lookout"
        when: windowShown

        property var app: null

        function init() {
            loader.source = "../ui/main.qml";
            tryCompare(loader, "status", Loader.Ready);
            app = loader.item;
            closeSpy.target = app;
        }

        function cleanup() {
            closeSpy.clear();
            app = null;
            loader.source = "";
        }

        function sent() {
            return app.endpoint.sent;
        }

        function lastOp(op) {
            const list = sent();
            for (let i = list.length - 1; i >= 0; i--) {
                if (list[i].op === op)
                    return list[i];
            }
            return null;
        }

        function backend(event) {
            app.endpoint.messageReceived(1, JSON.stringify(event));
        }

        function answer(op, event) {
            const r = lastOp(op);
            verify(r !== null, "no " + op + " request");
            backend(Object.assign({ req: r.req }, event));
            wait(50);
        }

        function find(name) {
            const item = findChild(loader.item, name);
            verify(item !== null, "no item " + name);
            return item;
        }

        function tap(item) {
            waitForRendering(loader.item);
            mouseClick(item);
        }

        function homeEvent() {
            return { ev: "home", cluster: "homelab", talos: "1.14.7", kubernetes: "1.36.4", sites: 5,
                machines: { ready: 5, total: 6 }, pods: { ready: 10, total: 12 }, etcd: { ready: 1, total: 1 },
                alerts: 3, alertsKnown: true, upgrade: null, recent: [], integrations: [], notes: [], at: "14:06",
                attention: [{ kind: "deployment", ns: "media", name: "immich-ml", shape: "failing", title: "immich-ml",
                    detail: "CrashLoopBackOff · media", errorLine: "CUDA error", age: "18 min", talos: false }] };
        }

        function objectEvent() {
            return { ev: "object", kind: "deployment", kindApi: "Deployment", ns: "media", name: "immich-ml", shape: "failing",
                headline: "0 sur 1 prêt", reason: "CrashLoopBackOff", conditions: [], argo: null, neighbors: [],
                containers: [], revisions: [], diff: null, timeline: [], warnings: 2, facts: [], replicas: 1,
                desired: 1, ready: 0, logPod: "immich-ml-x", logContainer: "main", node: "", pinned: false,
                actions: ["restart", "scale"], at: "14:06" };
        }

        function test_asksHomeFirst() {
            compare(sent()[0].op, "home");
        }

        function test_railStaysOnTheRightEdge() {
            answer("home", homeEvent());
            const close = find("railClose");
            const back = find("railBack");
            const searchButton = find("homeSearch");
            const cx = close.mapToItem(null, 0, 0).x;
            verify(cx > 0.85 * screen.width, "rail at x " + cx);
            compare(back.mapToItem(null, 0, 0).x, cx);
            compare(searchButton.mapToItem(null, 0, 0).x, cx);
            verify(close.mapToItem(null, 0, 0).y > back.mapToItem(null, 0, 0).y, "Close is lowest");
        }

        function test_openAndBack() {
            answer("home", homeEvent());
            app.open("ObjectView", { kind: "deployment", ns: "media", name: "immich-ml" });
            const r = lastOp("object");
            compare(r.name, "immich-ml");
            compare(app.view, "ObjectView");
            tap(find("railBack"));
            compare(app.view, "Home");
        }

        function test_staleAnswerIsDropped() {
            app.open("ObjectView", { kind: "deployment", ns: "media", name: "a" });
            const first = lastOp("object");
            app.back();
            app.open("ObjectView", { kind: "deployment", ns: "media", name: "b" });
            backend(Object.assign({ req: first.req }, objectEvent()));
            wait(50);
            compare(app.store[app.key], undefined);
        }

        function test_writeNeedsHoldThenConfirmHold() {
            app.open("ObjectView", { kind: "deployment", ns: "media", name: "immich-ml" });
            answer("object", objectEvent());
            const before = sent().length;
            // A tap on a write button only says to hold it.
            tap(find("writeRestart"));
            compare(app.confirm, null);
            verify(app.notice !== "");
            // The long press opens the confirmation.
            mousePress(find("writeRestart"));
            wait(1100);
            mouseRelease(find("writeRestart"));
            verify(app.confirm !== null);
            compare(app.confirm.action, "restart");
            const hold = find("confirmHold");
            waitForRendering(loader.item);
            mousePress(hold);
            wait(900);
            mouseRelease(hold);
            wait(100);
            compare(lastOp("act"), null, "released early, nothing sent");
            verify(app.confirm !== null);
            mousePress(hold);
            tryVerify(() => lastOp("act") !== null, 4000);
            mouseRelease(hold);
            const act = lastOp("act");
            compare(act.action, "restart");
            compare(act.name, "immich-ml");
            compare(app.confirm, null);
            verify(sent().length > before);
        }

        function test_typedSearchRunsOnValider() {
            app.open("Search", {});
            tap(find("key-j"));
            tap(find("key-e"));
            tap(find("key-l"));
            compare(app.query, "jel");
            tap(find("searchGo"));
            compare(app.view, "Results");
            compare(lastOp("search").query, "jel");
        }

        function test_swipeUpFromBottomCloses() {
            answer("home", homeEvent());
            waitForRendering(loader.item);
            touchEvent(loader.item).press(0, loader.item, 600, 1850).commit();
            for (let y = 1800; y >= 1200; y -= 100)
                touchEvent(loader.item).move(0, loader.item, 600, y).commit();
            touchEvent(loader.item).release(0, loader.item, 600, 1200).commit();
            tryCompare(closeSpy, "count", 1);
        }

        function test_explainRunsOncePerObject() {
            app.open("Explain", { kind: "deployment", ns: "media", name: "immich-ml" });
            answer("explain", { ev: "explain", kind: "deployment", ns: "media", name: "immich-ml", title: "T", answer: "A",
                evidence: [], confidence: "haute", confidenceWhy: "", ways: [], sent: [], never: "", cost: "", model: "m" });
            const count = sent().filter(m => m.op === "explain").length;
            app.back();
            app.open("Explain", { kind: "deployment", ns: "media", name: "immich-ml" });
            compare(sent().filter(m => m.op === "explain").length, count);
        }

        function test_backendErrorIsShown() {
            backend({ req: lastOp("home").req, ev: "error", op: "home", message: "Cluster injoignable" });
            wait(50);
            compare(app.store["error:" + app.key], "Cluster injoignable");
        }
    }
}
