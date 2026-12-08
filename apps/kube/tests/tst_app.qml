import QtQuick 2.15
import QtQuick.Window 2.15
import QtTest 1.2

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
        name: "Kube"
        when: windowShown

        property var app: null

        readonly property var pods: ({ group: "", version: "v1", resource: "pods", kind: "Pod", namespaced: true, common: true })
        readonly property var deployments: ({ group: "apps", version: "v1", resource: "deployments", kind: "Deployment", namespaced: true, common: true })
        readonly property var nodes: ({ group: "", version: "v1", resource: "nodes", kind: "Node", namespaced: false, common: true })
        readonly property var anvils: ({ group: "acme.test", version: "v1", resource: "anvils", kind: "Anvil", namespaced: true })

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

        function sent() {
            return app.endpoint.sent;
        }

        function lastSent() {
            return sent()[sent().length - 1];
        }

        // Last message sent with this op.
        function lastOp(op) {
            for (let i = sent().length - 1; i >= 0; i--) {
                if (sent()[i].op === op)
                    return sent()[i];
            }
            return null;
        }

        function count(op) {
            return sent().filter(m => m.op === op).length;
        }

        // Rows, columns and grids place their children on the next polish;
        // until then the children overlap and a tap hits the wrong one.
        function settle() {
            const win = screen.Window.window;
            if (isPolishScheduled(win))
                verify(waitForPolish(win), "the layout did not settle");
        }

        function onScreen(name) {
            // Settling first: a layout change can replace repeated items.
            settle();
            const item = findChild(app, name);
            verify(item, "no item named " + name);
            tryVerify(() => item.visible && item.width > 0 && item.height > 0, 1000, name + " is not on screen");
            return item;
        }

        function tap(name) {
            mouseClick(onScreen(name));
        }

        function hold(name) {
            const item = onScreen(name);
            mousePress(item);
            wait(1000);
            mouseRelease(item);
        }

        // Drags one finger from the middle of an item.
        function swipe(name, dx, dy) {
            const item = onScreen(name);
            mouseDrag(item, item.width / 2, item.height / 2, dx, dy, Qt.LeftButton, Qt.NoModifier, 20);
        }

        // Drags one finger between two points of the screen.
        function drag(x, y, dx, dy) {
            settle();
            mouseDrag(app, x, y, dx, dy, Qt.LeftButton, Qt.NoModifier, 20);
        }

        function shown(name) {
            settle();
            const item = findChild(app, name);
            return item !== null && item.visible;
        }

        // Centre of an item on the screen.
        function centre(name) {
            const item = onScreen(name);
            return item.mapToItem(app, item.width / 2, item.height / 2);
        }

        // Checks that controls form one column along the right edge, in the
        // given order from top to bottom.
        function verifyRail(names) {
            let previous = null;
            for (const name of names) {
                const c = centre(name);
                verify(c.x > 0.85 * app.width, name + " is at x=" + Math.round(c.x));
                if (previous !== null) {
                    verify(Math.abs(c.x - previous.x) < 4, name + " is not aligned with the button above");
                    verify(c.y > previous.y, name + " is not below the button before it");
                    verify(c.y - previous.y < 150, name + " is " + Math.round(c.y - previous.y) + " px below the previous button");
                }
                previous = c;
            }
        }

        function textOf(parentName, childName) {
            return findChild(onScreen(parentName), childName).text;
        }

        function row(ns, name, bad) {
            return { ns: ns, name: name, title: name, cells: ["1/1", "Running", "0", "5d"], bad: bad };
        }

        // Answers the startup request for the kubeconfig contexts.
        function boot(saved) {
            backend({ ev: "ready" });
            const ev = {
                ev: "contexts",
                req: lastSent().req,
                items: [{ name: "admin@homelab", cluster: "homelab" }, { name: "other", cluster: "lab2" }],
                current: "admin@homelab"
            };
            if (saved)
                ev.saved = saved;
            backend(ev);
        }

        function answerPulse() {
            backend({
                ev: "pulse",
                req: lastOp("pulse").req,
                time: "12:00:00",
                tiles: [
                    { key: "nodes", label: "Nodes", kind: nodes, total: 6, bad: 0 },
                    { key: "pods", label: "Pods", kind: pods, total: 290, bad: 2 },
                    { key: "deployments", label: "Deployments", kind: deployments, total: 156, bad: 0 },
                    { key: "jobs", label: "Jobs", kind: anvils, total: 0, bad: 0, error: "forbidden" }
                ],
                states: [{ status: "Running", count: 276 }, { status: "Completed", count: 12 }, { status: "Error", count: 2, bad: true }],
                warnings: [{ ns: "media", title: "pod/web-1", reason: "BackOff", message: "Back-off restarting failed container", age: "30s" }]
            });
        }

        // Brings the app to the home page with the cluster summary.
        function showHome(saved) {
            boot(saved);
            answerPulse();
        }

        function answerList(items, total, kindColumns) {
            backend({
                ev: "list",
                req: lastOp("list").req,
                columns: kindColumns || ["Ready", "Status", "Restarts", "Age"],
                items: items,
                offset: lastOp("list").offset,
                total: total,
                bad: 1,
                time: "12:00:00"
            });
        }

        // Brings the app to a loaded first page of pods of all namespaces.
        function showPods() {
            showHome();
            tap("tile-pods");
            answerList([row("media", "web-1", false), row("data", "db-0", true)], 40);
            onScreen("row1");
        }

        function overview(extra) {
            const ev = {
                ev: "overview",
                req: lastOp("get").req,
                title: "Pod db-0",
                facts: [{ k: "Namespace", v: "data" }, { k: "NodeName", v: "n1" }],
                labels: ["app=db"],
                conditions: [{ type: "Ready", status: "False", reason: "ContainersNotReady", message: "containers with unready status: [app]", bad: true }, { type: "PodScheduled", status: "True" }],
                events: [{ age: "5m", type: "Warning", reason: "BackOff", message: "Back-off restarting failed container", count: 40 }]
            };
            for (const key in extra)
                ev[key] = extra[key];
            backend(ev);
        }

        function podOverview() {
            overview({
                containers: [
                    { name: "app", image: "ghcr.io/acme/db:1", state: "CrashLoopBackOff", restarts: 12, last: "Terminated: OOMKilled, exit 137", bad: true },
                    { name: "sidecar", image: "envoy:1", state: "Running", restarts: 0, since: "2026-11-27 10:00 UTC" }
                ],
                containerNames: ["app", "sidecar"]
            });
        }

        // Opens the second pod of the list on its overview.
        function showPod() {
            showPods();
            tap("row1");
            podOverview();
        }

        // Opens an object of a remembered kind on its overview.
        function openDetail(kind, extra) {
            showHome({ ctx: "admin@homelab", ns: "media", kind: kind });
            tap("browseButton");
            answerList([row("media", "web", false)], 1);
            tap("row0");
            const ev = { title: kind.kind + " web", facts: [{ k: "Namespace", v: "media" }], conditions: [], events: [] };
            for (const key in extra)
                ev[key] = extra[key];
            overview(ev);
        }

        function longText(prefix) {
            const lines = [];
            for (let i = 0; i < 200; i++)
                lines.push(prefix + " " + i);
            return lines;
        }

        // Opens the YAML of the first pod as a 200-line document.
        function showYaml() {
            showPods();
            tap("row0");
            podOverview();
            tap("tabYaml");
            compare(lastOp("get").view, "yaml");
            backend({ ev: "doc", req: lastOp("get").req, seq: 0, last: true, lines: longText("line") });
        }

        function manyKinds() {
            const kinds = [];
            for (let i = 0; i < 80; i++)
                kinds.push({ group: "x.test", version: "v1", resource: "a" + i, kind: "A", namespaced: true });
            return kinds;
        }

        // ---- start and home ----

        function test_asksForContextsWhenTheBackendIsReady() {
            compare(sent().length, 0);
            backend({ ev: "ready" });
            compare(sent().length, 1);
            compare(lastSent().op, "contexts");
        }

        function test_asksAgainWhileTheBackendIsSilent() {
            tryVerify(() => sent().length >= 1, 4000);
            compare(lastSent().op, "contexts");
        }

        function test_startsOnTheClusterSummary() {
            boot();
            compare(app.view, "home");
            compare(lastSent().op, "pulse");
            compare(lastSent().ctx, "admin@homelab");
            compare(findChild(app, "homeStatus").text, "Loading…");
            answerPulse();
            compare(findChild(app, "homeStatus").text, "");
            compare(textOf("tile-pods", "tileTotal"), "290");
            compare(textOf("tile-pods", "tileBad"), "2 problems");
            compare(textOf("tile-nodes", "tileBad"), "all good");
            compare(textOf("tile-jobs", "tileTotal"), "–");
            compare(textOf("state-Error", "stateCount"), "2");
            compare(textOf("warning0", "warningTitle"), "pod/web-1");
        }

        function test_aTileOpensItsKindAcrossTheCluster() {
            showHome({ ctx: "admin@homelab", ns: "media", kind: deployments });
            tap("tile-nodes");
            compare(app.view, "list");
            const list = lastOp("list");
            compare(list.kind.resource, "nodes");
            compare(list.ns, "");
            compare(list.problems, false);
            compare(list.refresh, true);
            compare(list.count, findChild(app, "resourceList").perPage);
            verify(list.count >= 8);
        }

        function test_anUnhealthyPodStateOpensTheProblems() {
            showHome();
            tap("state-Error");
            compare(lastOp("list").kind.resource, "pods");
            compare(lastOp("list").problems, true);
        }

        function test_aWarningOpensTheEvents() {
            showHome();
            tap("warning0");
            compare(lastOp("list").kind.resource, "events");
            compare(lastOp("list").ns, "media");
        }

        function test_browseReopensTheRememberedView() {
            showHome({ ctx: "other", ns: "media", kind: deployments });
            compare(lastOp("pulse").ctx, "other");
            tap("browseButton");
            const list = lastOp("list");
            compare(list.ctx, "other");
            compare(list.ns, "media");
            compare(list.kind.resource, "deployments");
        }

        function test_ignoresARememberedContextThatIsGone() {
            showHome({ ctx: "deleted", ns: "media", kind: deployments });
            compare(lastOp("pulse").ctx, "admin@homelab");
            tap("browseButton");
            compare(lastOp("list").ns, "");
            compare(lastOp("list").kind.resource, "pods");
        }

        function test_homeReportsErrorsWithARetry() {
            boot();
            backend({ ev: "error", req: lastOp("pulse").req, message: "Cannot reach the cluster.", code: "network" });
            compare(findChild(app, "homeStatus").text, "Cannot reach the cluster.");
            const pulses = count("pulse");
            tap("homeRetry");
            compare(count("pulse"), pulses + 1);
        }

        function test_missingKubeconfigRetriesFromTheContexts() {
            backend({ ev: "ready" });
            backend({ ev: "error", req: lastSent().req, message: "No kubeconfig on the tablet.", code: "nokubeconfig" });
            compare(findChild(app, "homeStatus").text, "No kubeconfig on the tablet.");
            const contexts = count("contexts");
            tap("homeRefresh");
            compare(count("contexts"), contexts + 1);
            compare(lastSent().op, "contexts");
        }

        function test_homeButtonReturnsToTheSummary() {
            showPods();
            tap("homeButton");
            compare(app.view, "home");
            compare(lastSent().op, "pulse");
        }

        // ---- list ----

        function test_showsRows() {
            showPods();
            compare(findChild(app, "listStatus").text, "");
            compare(textOf("row0", "rowTitle"), "web-1");
            const detail = textOf("row1", "rowDetail");
            verify(detail.indexOf("data") === 0, detail);
            verify(detail.indexOf("Ready 1/1") > 0, detail);
            verify(detail.indexOf("Running") < 0, "the status is shown twice: " + detail);
            compare(textOf("row1", "rowStatus"), "Running");
            compare(textOf("row1", "rowAge"), "5d");
            verify(!findChild(onScreen("row0"), "badMark").visible);
            verify(findChild(onScreen("row1"), "badMark").visible);
            verify(!findChild(app, "previousPage").enabled);
            verify(findChild(app, "nextPage").enabled);
        }

        function test_dropsAnswersToRequestsItMovedOnFrom() {
            showPods();
            const stale = lastOp("list").req;
            tap("refreshButton");
            verify(lastOp("list").req !== stale);
            backend({ ev: "list", req: stale, columns: [], items: [row("x", "stale", false)], offset: 0, total: 1, bad: 0, time: "" });
            compare(findChild(app, "listStatus").text, "Loading…");
        }

        function test_turnsPagesFromTheBackendCache() {
            showPods();
            const perPage = findChild(app, "resourceList").perPage;
            tap("nextPage");
            compare(lastOp("list").offset, perPage);
            compare(lastOp("list").refresh, false);
        }

        function test_refreshAsksTheClusterAgain() {
            showPods();
            tap("refreshButton");
            compare(lastOp("list").refresh, true);
            compare(lastOp("list").offset, 0);
        }

        function test_problemsFilterRestartsAtTheFirstPage() {
            showPods();
            tap("nextPage");
            tap("problemsButton");
            compare(lastOp("list").problems, true);
            compare(lastOp("list").offset, 0);
            tap("problemsButton");
            compare(lastOp("list").problems, false);
        }

        function test_reportsListErrorsWithARetry() {
            showHome();
            tap("tile-pods");
            backend({ ev: "error", req: lastOp("list").req, message: "Cannot reach the cluster.", code: "network" });
            compare(findChild(app, "listStatus").text, "Cannot reach the cluster.");
            const lists = count("list");
            tap("retryButton");
            compare(count("list"), lists + 1);
        }

        function test_picksANamespace() {
            showPods();
            tap("nsButton");
            verify(shown("picker"));
            compare(lastSent().op, "namespaces");
            compare(lastSent().ctx, "admin@homelab");
            backend({ ev: "namespaces", req: lastSent().req, seq: 0, last: false, items: ["argo-system", "data"] });
            backend({ ev: "namespaces", req: lastSent().req, seq: 1, last: true, items: ["media"] });
            compare(textOf("pick0", "pickLabel"), "All namespaces");
            compare(textOf("pick3", "pickLabel"), "media");
            tap("pick3");
            verify(!shown("picker"));
            compare(lastOp("list").ns, "media");
            compare(lastOp("list").offset, 0);
            compare(lastOp("remember").ns, "media");
            compare(findChild(app, "nsButton").value, "media");
        }

        function test_cancellingAPickerChangesNothing() {
            showPods();
            const lists = count("list");
            tap("nsButton");
            tap("pickerCancel");
            verify(!shown("picker"));
            compare(count("list"), lists);
        }

        function test_picksAKindAndJumpsByLetter() {
            showPods();
            tap("kindButton");
            compare(lastSent().op, "kinds");
            const kinds = [pods, deployments, nodes];
            for (let i = 0; i < 60; i++)
                kinds.push({ group: "x.test", version: "v1", resource: "b" + String(i).padStart(2, "0"), kind: "B", namespaced: true });
            kinds.push(anvils);
            const zebras = { group: "zoo.test", version: "v1", resource: "zebras", kind: "Zebra", namespaced: true };
            kinds.push(zebras);
            backend({ ev: "kinds", req: lastSent().req, seq: 0, last: true, items: kinds });

            const picker = findChild(app, "picker");
            compare(picker.page, 0);
            tap("letterZ");
            compare(picker.page, picker.pageCount - 1);
            let target = null;
            for (let i = 0; i < picker.perPage; i++) {
                const cell = findChild(app, "pick" + i);
                if (cell && cell.visible && findChild(cell, "pickLabel").text === "zebras")
                    target = "pick" + i;
            }
            verify(target, "zebras is not on the page the letter jumped to");
            tap(target);
            compare(lastOp("list").kind.resource, "zebras");
            compare(lastOp("list").kind.group, "zoo.test");
            compare(lastOp("remember").kind.resource, "zebras");
            compare(lastOp("remember").recents[0].resource, "zebras");

            // The kind just used is offered first the next time.
            tap("kindButton");
            compare(textOf("pick0", "pickLabel"), "zebras");
        }

        function test_namespaceDoesNotApplyToClusterWideKinds() {
            showHome();
            tap("tile-nodes");
            verify(!findChild(app, "nsButton").enabled);
        }

        function test_switchingContextShowsAllNamespacesThere() {
            showHome({ ctx: "admin@homelab", ns: "media", kind: pods });
            tap("browseButton");
            tap("ctxButton");
            compare(textOf("pick1", "pickLabel"), "other");
            tap("pick1");
            compare(lastOp("list").ctx, "other");
            compare(lastOp("list").ns, "");
        }

        function test_filtersByNameWithTheOnScreenKeys() {
            showPods();
            tap("nextPage");
            tap("filterButton");
            verify(shown("keyboard"));
            tap("key-j");
            tap("key-e");
            tap("key-x");
            tap("keyBackspace");
            tap("key-l");
            compare(findChild(app, "filterText").text, "jel");
            const lists = count("list");
            tap("keyDone");
            verify(!shown("keyboard"));
            compare(count("list"), lists + 1);
            compare(lastOp("list").filter, "jel");
            compare(lastOp("list").offset, 0);
            compare(lastOp("list").refresh, false);

            tap("filterButton");
            tap("keyClear");
            tap("keyDone");
            compare(lastOp("list").filter, "");
        }

        function test_holdingARowOffersItsActions() {
            showPods();
            hold("row1");
            compare(app.view, "list");
            verify(shown("picker"));
            compare(lastOp("get"), null);
            const labels = [];
            for (let i = 0; i < 4; i++)
                labels.push(textOf("pick" + i, "pickLabel"));
            compare(labels, ["Open", "YAML", "Logs", "Delete"]);
            tap("pick2");
            compare(app.view, "detail");
            compare(lastOp("get").view, "logs");
            compare(lastOp("get").name, "db-0");
        }

        function test_deletingFromTheRowMenuAsksThenReloadsTheList() {
            showPods();
            hold("row1");
            tap("pick3");
            verify(shown("confirm"));
            compare(lastOp("act"), null);
            tap("confirmOk");
            compare(lastOp("act").action, "delete");
            compare(lastOp("act").name, "db-0");
            backend({ ev: "done", req: lastOp("act").req, message: "Deleted pod db-0" });
            compare(app.view, "list");
            compare(lastSent().op, "list");
            compare(lastSent().refresh, true);
            compare(findChild(app, "notice").text, "Deleted pod db-0");
        }

        // ---- detail ----

        function test_opensAnObjectOnItsOverview() {
            showPods();
            tap("row1");
            compare(app.view, "detail");
            const get = lastOp("get");
            compare(get.view, "overview");
            compare(get.ns, "data");
            compare(get.name, "db-0");
            compare(get.kind.resource, "pods");
            compare(findChild(app, "docStatus").text, "Loading…");
            podOverview();
            compare(findChild(app, "docStatus").text, "");
            compare(textOf("fact1", "factValue"), "n1");
            compare(textOf("container0", "containerName"), "app");
            compare(textOf("container0", "containerState"), "CrashLoopBackOff");
            verify(textOf("container0", "containerDetail").indexOf("12 restarts") >= 0);
            verify(findChild(onScreen("condition0"), "conditionBadge").label.indexOf("Ready") === 0);
            verify(textOf("event0", "eventMessage").indexOf("Back-off") >= 0);
        }

        function test_aContainerOpensItsLogs() {
            showPod();
            tap("container1");
            const get = lastOp("get");
            compare(get.view, "logs");
            compare(get.container, "sidecar");
        }

        function test_drillsFromAWorkloadToItsPodsAndBack() {
            openDetail(deployments, { replicas: 3, related: [{ label: "Pods", kind: pods, ns: "media", labels: "app=web" }] });
            tap("related0");
            compare(app.view, "list");
            const list = lastOp("list");
            compare(list.kind.resource, "pods");
            compare(list.ns, "media");
            compare(list.labels, "app=web");
            compare(list.refresh, true);
            answerList([row("media", "web-abc", false)], 1);
            verify(findChild(app, "notice").text.indexOf("Deployment web") >= 0, findChild(app, "notice").text);

            // A pod of the workload, then all the way back.
            tap("row0");
            compare(lastOp("get").name, "web-abc");
            podOverview();
            tap("backButton");
            compare(app.view, "list");
            compare(lastOp("list").labels, "app=web");
            tap("trailBack");
            compare(app.view, "detail");
            compare(lastOp("get").name, "web");
            compare(lastOp("get").kind.resource, "deployments");
            overview({ title: "Deployment web" });
            tap("backButton");
            compare(app.view, "list");
            compare(lastOp("list").kind.resource, "deployments");
            compare(lastOp("list").labels, "");
            verify(!shown("trailBack"));
        }

        function test_choosingANamespaceLeavesTheDrillDown() {
            openDetail(deployments, { related: [{ label: "Pods", kind: pods, ns: "media", labels: "app=web" }] });
            tap("related0");
            tap("nsButton");
            backend({ ev: "namespaces", req: lastSent().req, seq: 0, last: true, items: ["media"] });
            tap("pick0");
            compare(lastOp("list").labels, "");
            verify(!shown("trailBack"));
        }

        function test_pagesThroughALongDocument() {
            showYaml();
            const detail = findChild(app, "detail");
            verify(detail.linesPerPage < 200);
            compare(detail.firstLine, 0);
            tap("docNext");
            compare(detail.firstLine, detail.linesPerPage);
            compare(findChild(app, "docText").text.split("\n")[0], "line " + detail.linesPerPage);
            tap("docLast");
            compare(detail.firstLine, 200 - detail.linesPerPage);
            verify(!findChild(app, "docNext").enabled);
            tap("docPrevious");
            compare(detail.firstLine, 200 - 2 * detail.linesPerPage);
            tap("docFirst");
            compare(detail.firstLine, 0);
        }

        function test_documentsAreWrappedToTheTextWidth() {
            showYaml();
            verify(lastOp("get").cols >= 40, "cols = " + lastOp("get").cols);
        }

        function test_logsOpenOnTheirLastLines() {
            showPod();
            tap("tabLogs");
            const get = lastOp("get");
            compare(get.view, "logs");
            compare(get.container, "");
            compare(get.previous, false);
            backend({ ev: "doc", req: get.req, seq: 0, last: true, lines: longText("log"), containers: ["app", "sidecar"], container: "app" });
            const detail = findChild(app, "detail");
            compare(detail.firstLine, 200 - detail.linesPerPage);
            compare(findChild(app, "docText").text.split("\n").pop(), "log 199");
            compare(findChild(app, "containerButton").value, "app");

            tap("previousButton");
            compare(lastOp("get").previous, true);
            compare(lastOp("get").container, "app");

            tap("containerButton");
            tap("pick1");
            compare(lastOp("get").container, "sidecar");
        }

        function test_followingALogReloadsItAndStaysAtTheEnd() {
            showPod();
            app.followInterval = 150;
            tap("tabLogs");
            backend({ ev: "doc", req: lastOp("get").req, seq: 0, last: true, lines: longText("log"), containers: ["app"], container: "app" });
            const gets = count("get");
            tap("followButton");
            tryVerify(() => count("get") > gets, 2000);
            compare(lastOp("get").view, "logs");
            // The text stays on screen while the new tail loads.
            compare(findChild(app, "docStatus").text, "");
            const longer = longText("log").concat(["log 200", "log 201"]);
            backend({ ev: "doc", req: lastOp("get").req, seq: 0, last: true, lines: longer, containers: ["app"], container: "app" });
            compare(findChild(app, "docText").text.split("\n").pop(), "log 201");
        }

        function test_onlyPodsHaveALogsTab() {
            openDetail(deployments, { replicas: 3 });
            verify(!shown("tabLogs"));
        }

        function test_backReturnsToTheList() {
            showPod();
            tap("backButton");
            compare(app.view, "list");
            compare(lastSent().op, "list");
            compare(lastSent().refresh, false);
        }

        function test_deletingAPodNeedsAConfirmation() {
            showPod();
            tap("deleteButton");
            verify(shown("confirm"));
            compare(lastOp("act"), null);
            tap("confirmCancel");
            verify(!shown("confirm"));
            compare(lastOp("act"), null);

            tap("deleteButton");
            tap("confirmOk");
            const act = lastOp("act");
            compare(act.action, "delete");
            compare(act.ns, "data");
            compare(act.name, "db-0");
            compare(act.kind.resource, "pods");

            backend({ ev: "done", req: act.req, message: "Deleted pod db-0" });
            verify(!shown("confirm"));
            compare(app.view, "list");
            compare(lastSent().op, "list");
            compare(findChild(app, "notice").text, "Deleted pod db-0");
        }

        function test_aFailedActionStaysInTheDialog() {
            showPod();
            tap("deleteButton");
            tap("confirmOk");
            backend({ ev: "error", req: lastOp("act").req, message: "pods is forbidden (HTTP 403)" });
            verify(shown("confirm"));
            compare(findChild(app, "confirmError").text, "pods is forbidden (HTTP 403)");
        }

        function test_restartsADeployment() {
            openDetail(deployments, { replicas: 3 });
            verify(!shown("deleteButton"));
            tap("restartButton");
            tap("confirmOk");
            const act = lastOp("act");
            compare(act.action, "restart");
            compare(act.name, "web");
            backend({ ev: "done", req: act.req, message: "Restarted deployment web" });
            compare(app.view, "detail");
            compare(lastSent().op, "get");
            compare(lastSent().view, "overview");
        }

        function test_scalesFromTheCurrentReplicaCount() {
            openDetail(deployments, { replicas: 3 });
            tap("scaleButton");
            compare(findChild(app, "scaleValue").text, "3");
            tap("scalePlus");
            tap("scalePlus");
            tap("scaleMinus");
            compare(findChild(app, "scaleValue").text, "4");
            tap("confirmOk");
            compare(lastOp("act").action, "scale");
            compare(lastOp("act").replicas, 4);
        }

        function test_scaleStopsAtZero() {
            openDetail(deployments, { replicas: 1 });
            tap("scaleButton");
            tap("scaleMinus");
            tap("scaleMinus");
            compare(findChild(app, "scaleValue").text, "0");
        }

        function test_otherKindsHaveNoActions() {
            openDetail(anvils);
            verify(!shown("deleteButton"));
            verify(!shown("restartButton"));
            verify(!shown("scaleButton"));
        }

        // ---- layout: one column of controls along the right edge ----

        function test_homeControlsFormOneColumn() {
            showHome();
            verifyRail(["homeCtx", "alertsButton", "browseButton", "homeRefresh", "homeClose"]);
        }

        function test_listControlsFormOneColumn() {
            showPods();
            verifyRail(["homeButton", "ctxButton", "nsButton", "kindButton", "filterButton", "problemsButton",
                "autoButton", "refreshButton", "previousPage", "nextPage", "closeButton"]);
        }

        function test_detailControlsFormOneColumn() {
            showPod();
            verifyRail(["deleteButton", "tabInfo", "tabYaml", "tabLogs", "docRefresh", "docFirst", "docPrevious",
                "docNext", "docLast", "backButton", "detailClose"]);
            tap("tabLogs");
            verifyRail(["containerButton", "previousButton", "followButton", "tabInfo"]);
        }

        function test_pickerControlsFormOneColumn() {
            showPods();
            tap("kindButton");
            backend({ ev: "kinds", req: lastSent().req, seq: 0, last: true, items: manyKinds() });
            verifyRail(["pickerPrevious", "pickerNext", "pickerCancel"]);
            verify(centre("letterA").y > 0.75 * app.height);
        }

        function test_confirmationButtonsFormOneColumn() {
            openDetail(deployments, { replicas: 3 });
            tap("scaleButton");
            verifyRail(["scalePlus", "scaleMinus", "confirmOk", "confirmCancel"]);
        }

        // ---- gestures ----

        function test_swipingLeftAndRightTurnsListPages() {
            showPods();
            const perPage = findChild(app, "resourceList").perPage;
            swipe("row1", -400, 10);
            compare(app.view, "list");
            compare(lastOp("list").offset, perPage);
            compare(lastOp("list").refresh, false);
            answerList([row("media", "web-9", false)], 40);
            swipe("row0", 400, -10);
            compare(lastOp("list").offset, 0);
        }

        function test_swipingPastTheFirstPageDoesNothing() {
            showPods();
            const messages = sent().length;
            swipe("row0", 400, 0);
            compare(sent().length, messages);
            compare(app.view, "list");
        }

        function test_aSmallMoveDoesNotTapWhatIsUnderIt() {
            showPods();
            swipe("row0", 30, 90);
            compare(app.view, "list");
            compare(lastOp("get"), null);
        }

        function test_draggingUpAndDownTurnsListPages() {
            showPods();
            const perPage = findChild(app, "resourceList").perPage;
            drag(500, 1200, 20, -400);
            compare(lastOp("list").offset, perPage);
            answerList([row("media", "web-9", false)], 40);
            drag(500, 600, -20, 400);
            compare(lastOp("list").offset, 0);
            compare(app.view, "list");
        }

        function test_draggingScrollsADocumentByTheDistance() {
            showYaml();
            const detail = findChild(app, "detail");
            swipe("docText", 0, -10 * detail.lineHeight);
            compare(detail.firstLine, 10);
            compare(findChild(app, "docText").text.split("\n")[0], "line 10");
            swipe("docText", 0, 4 * detail.lineHeight);
            compare(detail.firstLine, 6);
            swipe("docText", 0, 20 * detail.lineHeight);
            compare(detail.firstLine, 0);
            swipe("docText", -400, 0);
            compare(detail.firstLine, detail.linesPerPage);
            compare(app.view, "detail");
        }

        function test_draggingScrollsAnOverviewTallerThanTheScreen() {
            showPods();
            tap("row1");
            const events = [];
            for (let i = 0; i < 40; i++)
                events.push({ age: i + "m", type: "Normal", reason: "Pulled", message: "event " + i });
            overview({ events: events });
            const pane = findChild(app, "overview");
            settle();
            verify(pane.maxScroll > 0);
            compare(pane.scroll, 0);
            drag(500, 1200, 0, -300);
            compare(pane.scroll, 300);
            drag(500, 600, 0, 900);
            compare(pane.scroll, 0);
            tap("docLast");
            compare(pane.scroll, pane.maxScroll);
            tap("docFirst");
            compare(pane.scroll, 0);
        }

        function test_aShortOverviewDoesNotScroll() {
            showPod();
            const pane = findChild(app, "overview");
            drag(500, 1200, 0, -300);
            compare(pane.scroll, 0);
            verify(!findChild(app, "docNext").enabled);
        }

        function test_swipingUpFromTheVeryBottomCloses() {
            showPods();
            closeSpy.target = app;
            drag(600, app.height - 20, 15, -0.25 * app.height);
            compare(closeSpy.count, 1);
        }

        function test_theClosingSwipeWorksOverADocument() {
            showYaml();
            closeSpy.target = app;
            drag(600, app.height - 20, 0, -0.25 * app.height);
            compare(closeSpy.count, 1);
            compare(findChild(app, "detail").firstLine, 0);
        }

        function test_aShortSwipeFromTheBottomDoesNotClose() {
            showPods();
            closeSpy.target = app;
            drag(600, app.height - 20, 0, -150);
            compare(closeSpy.count, 0);
        }

        function test_draggingUpFromTheMiddleDoesNotClose() {
            showPods();
            closeSpy.target = app;
            drag(600, app.height / 2, 0, -0.4 * app.height);
            compare(closeSpy.count, 0);
        }

        function test_aSwipeFromTheTopEdgeIsLeftToAppLoad() {
            showPods();
            tap("nextPage");
            answerList([row("media", "web-9", false)], 40);
            const messages = sent().length;
            drag(600, 20, 0, 500);
            compare(sent().length, messages);
        }

        function test_swipingAndDraggingTurnPickerPages() {
            showPods();
            tap("kindButton");
            backend({ ev: "kinds", req: lastSent().req, seq: 0, last: true, items: manyKinds() });
            const picker = findChild(app, "picker");
            swipe("pick2", -400, 0);
            compare(picker.page, 1);
            verify(shown("picker"));
            compare(app.kind.resource, "pods");
            swipe("pick2", 400, 0);
            compare(picker.page, 0);
            swipe("pick2", 0, -400);
            compare(picker.page, 1);
        }

        // ---- alerts ----

        function alert(id, severity, name, state, where, extra) {
            const a = { id: id, name: name, severity: severity, state: state, where: where, since: "2026-12-02 08:00 UTC", age: "2h", summary: name + " summary", labels: ["namespace=media"], targets: [] };
            for (const key in extra)
                a[key] = extra[key];
            return a;
        }

        function showAlerts(items, silences) {
            showHome();
            backend({ ev: "pulse", req: lastOp("pulse").req, time: "12:00:00", tiles: [{ key: "nodes", label: "Nodes", kind: nodes, total: 6, bad: 0 }], states: [], warnings: [], alerts: { firing: 3, critical: 1, pending: 1, silenced: 1 } });
            tap("alertBanner");
            compare(app.view, "alerts");
            const req = lastOp("alerts").req;
            backend({ ev: "alerts", req: req, seq: 0, last: false, items: items.slice(0, 2) });
            backend({ ev: "alerts", req: req, seq: 1, last: true, items: items.slice(2), silences: silences || [], summary: { firing: 3, critical: 1, pending: 1, silenced: 1 }, source: "monitoring/vmalertmanager", time: "12:01:00" });
        }

        function sampleAlerts() {
            return [
                alert("a1", "critical", "KubePodCrashLooping", "firing", "media/web-1", {
                    description: "Pod media/web-1 is crash looping.",
                    runbook: "https://runbooks/crash",
                    targets: [
                        { label: "Pod web-1", kind: pods, ns: "media", name: "web-1" },
                        { label: "Node n1", kind: nodes, name: "n1" }
                    ]
                }),
                alert("a2", "warning", "KubeJobFailed", "firing", "media/sync-1"),
                alert("a3", "warning", "KubeJobFailed", "silenced", "media/sync-2", { silencedBy: ["s1"] }),
                alert("a4", "info", "CPUThrottlingHigh", "pending", "media/plex-0")
            ];
        }

        function test_homeCountsTheFiringAlerts() {
            showHome();
            verify(!shown("alertBanner"));
            backend({ ev: "pulse", req: lastOp("pulse").req, time: "12:00:00", tiles: [{ key: "nodes", label: "Nodes", kind: nodes, total: 6, bad: 0 }], states: [], warnings: [], alerts: { firing: 21, critical: 2, pending: 1, silenced: 13 } });
            compare(textOf("alertBanner", "alertCount"), "21 alerts firing");
            compare(textOf("alertBanner", "alertBreakdown"), "2 critical · 1 pending · 13 silenced or inhibited");
            compare(findChild(app, "alertsButton").value, "21 firing");
        }

        function test_homeSaysWhyAlertsAreMissing() {
            showHome();
            backend({ ev: "pulse", req: lastOp("pulse").req, time: "12:00:00", tiles: [{ key: "nodes", label: "Nodes", kind: nodes, total: 6, bad: 0 }], states: [], warnings: [], alerts: { firing: 0, critical: 0, pending: 0, silenced: 0, error: "no Alertmanager" } });
            compare(textOf("alertBanner", "alertBreakdown"), "no Alertmanager");
        }

        function test_alertsAreGroupedBySeverityThenName() {
            showAlerts(sampleAlerts());
            compare(lastOp("alerts").ctx, "admin@homelab");
            compare(findChild(app, "alertsTitle").text, "3 firing · 1 pending");
            compare(textOf("alertGroup0", "groupName"), "KubePodCrashLooping");
            compare(textOf("alertRow1", "alertTitle"), "media/web-1");
            compare(textOf("alertGroup2", "groupName"), "KubeJobFailed");
            compare(textOf("alertRow3", "alertTitle"), "media/sync-1");
            compare(textOf("alertRow4", "alertState"), undefined);
            compare(findChild(onScreen("alertRow4"), "alertState").label, "silenced");
            compare(textOf("alertGroup5", "groupName"), "CPUThrottlingHigh");
            compare(findChild(app, "alertsNote").text, "monitoring/vmalertmanager");
        }

        function test_anAlertShowsItsAnnotationsAndLabels() {
            showAlerts(sampleAlerts());
            tap("alertRow1");
            compare(findChild(app, "alertsTitle").text, "KubePodCrashLooping");
            compare(findChild(app, "alertDescription").text, "Pod media/web-1 is crash looping.");
            const values = [];
            for (let i = 0; i < 6; i++) {
                const f = findChild(app, "alertFact" + i);
                if (f)
                    values.push(findChild(f, "alertFactValue").text);
            }
            verify(values.indexOf("https://runbooks/crash") >= 0, values);
            verify(values.indexOf("2026-12-02 08:00 UTC (2h)") >= 0, values);
            verify(shown("alertsBack"));
            tap("alertsBack");
            verify(shown("alertRow1"));
        }

        function sampleBrief() {
            return {
                state: "ready", time: "10:12", signals: 4, budget: "IA : 1 appel, 1 020 / 90 000 jetons aujourd'hui",
                incidents: [
                    { title: "Nœud lyra tombé", steps: ["Node lyra : NotReady", "2 Pod Pending (osd-1…)"], cause: "lyra injoignable (probable)", open: { app: "kube", kind: "Node", name: "lyra" } },
                    { title: "Moniteur en panne", steps: ["Monitor Automation : down"], open: { app: "lab", kind: "Monitor", name: "Automation" } }
                ]
            };
        }

        function test_theBriefingIsHiddenWithoutTheKey() {
            showHome();
            verify(!shown("brief"));
            backend({ ev: "brief", brief: { state: "off", incidents: [] }, targets: [] });
            verify(!shown("brief"));
        }

        function test_anIncidentOpensItsObjectAndBackReturnsHome() {
            showHome();
            backend({ ev: "brief", brief: sampleBrief(), targets: [{ label: "Node lyra", kind: nodes, name: "lyra" }, null] });
            compare(textOf("incident0", "incidentTitle"), "Nœud lyra tombé");
            compare(textOf("incident0", "incidentSteps"), "Node lyra : NotReady  →  2 Pod Pending (osd-1…)");
            compare(textOf("incident0", "incidentCause"), "Cause : lyra injoignable (probable)");
            compare(textOf("incident1", "incidentOpen"), "dans Lab");
            const before = sent().length;
            tap("incident1");
            compare(app.view, "home");
            compare(sent().length, before);
            tap("incident0");
            compare(app.view, "detail");
            const get = lastOp("get");
            compare(get.kind.resource, "nodes");
            compare(get.name, "lyra");
            tap("backButton");
            compare(app.view, "home");
            compare(app.trail.length, 0);
            verify(shown("brief"));
        }

        function test_aRowShowsWhyItIsUnhealthy() {
            showHome();
            tap("tile-pods");
            const bad = row("data", "db-0", true);
            bad.diag = "OOMKilled 3×, dernier à 10:12, limite 256Mi";
            answerList([row("media", "web-1", false), bad], 2);
            compare(textOf("row1", "rowDetail"), "data · OOMKilled 3×, dernier à 10:12, limite 256Mi");
            compare(textOf("row0", "rowDetail"), "media · Ready 1/1 · Restarts 0");
        }

        function test_anAlertOpensItsPodAndBackReturnsToTheAlert() {
            showAlerts(sampleAlerts());
            tap("alertRow1");
            verifyRail(["alertTarget0", "alertTarget1", "alertsRefresh", "alertsPrevious", "alertsNext", "alertsBack", "alertsClose"]);
            tap("alertTarget0");
            compare(app.view, "detail");
            const get = lastOp("get");
            compare(get.kind.resource, "pods");
            compare(get.ns, "media");
            compare(get.name, "web-1");
            podOverview();
            tap("backButton");
            compare(app.view, "alerts");
            compare(findChild(app, "alertsTitle").text, "KubePodCrashLooping");
            compare(app.trail.length, 0);
            tap("alertTarget1");
            compare(lastOp("get").kind.resource, "nodes");
            compare(lastOp("get").ns, "");
        }

        function test_silencesAreListedReadOnly() {
            showAlerts(sampleAlerts(), [{ id: "s1", state: "active", matchers: ["alertname=KubeJobFailed", "job_name=~sync-.*"], createdBy: "zad", comment: "known", starts: "2026-12-02 00:00 UTC", ends: "2026-12-03 00:00 UTC", endsIn: "11h" }]);
            const messages = sent().length;
            tap("silencesButton");
            compare(textOf("alertRow0", "alertTitle"), "alertname=KubeJobFailed, job_name=~sync-.*");
            compare(textOf("alertRow0", "alertDetail"), "ends in 11h · zad · known");
            tap("alertRow0");
            verify(!shown("alertTarget0"));
            compare(sent().length, messages);
            tap("alertsBack");
            tap("silencesButton");
            compare(textOf("alertGroup0", "groupName"), "KubePodCrashLooping");
        }

        function test_alertPagesTurnAndRepeatTheGroupHeader() {
            const items = [];
            for (let i = 0; i < 40; i++)
                items.push(alert("j" + i, "warning", "KubeJobFailed", "firing", "media/job-" + i));
            showAlerts(items);
            const view = findChild(app, "alerts");
            verify(view.pages.length >= 3);
            swipe("alertRow3", -400, 0);
            compare(view.page, 1);
            compare(textOf("alertGroup0", "groupName"), "KubeJobFailed");
            swipe("alertRow3", 400, 0);
            compare(view.page, 0);
            tap("alertsNext");
            compare(view.page, 1);
        }

        function test_rowsOfAGroupShowTheLabelsThatTellThemApart() {
            const pg = d => alert("pg" + d, "warning", "CephPGImbalance", "inhibited", "rook-ceph/rook-ceph-exporter-vega-dd49", {
                summary: "PGs are not balanced",
                labels: ["ceph_daemon=osd." + d, "hostname=vega", "namespace=rook-ceph", "pod=rook-ceph-exporter-vega-dd49"]
            });
            showAlerts([pg(21), pg(22), alert("x", "warning", "Other", "firing", "media/web", { labels: ["namespace=media"] })]);
            compare(textOf("alertRow1", "alertDetail"), "ceph_daemon=osd.21 · PGs are not balanced");
            compare(textOf("alertRow2", "alertDetail"), "ceph_daemon=osd.22 · PGs are not balanced");
            compare(textOf("alertRow4", "alertDetail"), "Other summary");
        }

        function test_alertErrorsOfferARetry() {
            showHome();
            tap("alertsButton");
            backend({ ev: "error", req: lastOp("alerts").req, message: "no Alertmanager service found in the cluster" });
            compare(findChild(app, "alertsStatus").text, "no Alertmanager service found in the cluster");
            const asked = count("alerts");
            tap("alertsRetry");
            compare(count("alerts"), asked + 1);
        }

        function test_alertControlsFormOneColumn() {
            showAlerts(sampleAlerts());
            verifyRail(["alertsHome", "silencesButton", "alertsRefresh", "alertsPrevious", "alertsNext", "alertsClose"]);
        }

        // ---- the rest ----

        function test_autoRefreshReloadsTheListQuietly() {
            showPods();
            app.autoInterval = 200;
            const lists = count("list");
            tap("autoButton");
            tryVerify(() => count("list") > lists, 2000);
            compare(lastOp("list").refresh, true);
            compare(findChild(app, "listStatus").text, "");
        }

        function test_headersSayWhenDataWasSyncedAndWhenOffline() {
            boot();
            answerPulse();
            compare(findChild(app, "homeSync").text, "Cluster overview · synced 12:00:00");
            backend({ ev: "pulse", req: lastOp("pulse").req, time: "06:21", offline: true, tiles: [{ key: "nodes", label: "Nodes", kind: nodes, total: 6, bad: 0 }], states: [], warnings: [] });
            compare(findChild(app, "homeSync").text, "Offline · synced 06:21");
            verify(findChild(app, "homeSync").font.bold);
            tap("tile-nodes");
            backend({ ev: "list", req: lastOp("list").req, columns: ["Status"], items: [row("", "n1", false)], offset: 0, total: 1, bad: 0, time: "Dec 1 22:10", offline: true });
            compare(findChild(app, "listSync").text, "offline · synced Dec 1 22:10");
            tap("homeButton");
            answerPulse();
            tap("alertsButton");
            backend({ ev: "alerts", req: lastOp("alerts").req, seq: 0, last: true, items: [], silences: [], summary: { firing: 0, critical: 0, pending: 0, silenced: 0 }, time: "06:21", offline: true });
            verify(findChild(app, "alertsSubtitle").text.indexOf("offline · synced 06:21") >= 0);
        }

        function test_closingLeavesTheBackendAlone() {
            showHome();
            closeSpy.target = app;
            tap("homeClose");
            compare(closeSpy.count, 1);
            drag(600, app.height - 30, 0, -0.4 * app.height);
            compare(closeSpy.count, 2);
            compare(app.endpoint.terminations, 0);
        }

        function test_everyViewHasACloseButton() {
            showHome();
            closeSpy.target = app;
            tap("homeClose");
            compare(closeSpy.count, 1);
            tap("tile-pods");
            answerList([row("media", "web-1", false)], 1);
            tap("closeButton");
            compare(closeSpy.count, 2);
            tap("row0");
            podOverview();
            tap("detailClose");
            compare(closeSpy.count, 3);
        }
    }
}
