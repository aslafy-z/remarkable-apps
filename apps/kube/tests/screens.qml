import QtQuick 2.15
import QtQuick.Window 2.15

// Renders each view at the tablet's resolution with sample data and saves a
// screenshot of it, to check the layout without the tablet.
// Usage: qml -I tests/mock tests/screens.qml -- <output directory>
Window {
    id: win

    width: 1404
    height: 1872
    visible: true

    property int step: 0
    readonly property string out: Qt.application.arguments[Qt.application.arguments.length - 1]
    readonly property var names: ["home", "list", "menu", "picker-kind", "keyboard", "overview-pod", "logs", "overview-deployment", "confirm-scale", "drill-down", "alerts", "alert", "silences"]

    Loader {
        id: loader
        anchors.fill: parent
        source: "../ui/main.qml"
    }

    readonly property var app: loader.item
    readonly property var deployments: ({ group: "apps", version: "v1", resource: "deployments", kind: "Deployment", namespaced: true, common: true })

    function backend(event) {
        app.endpoint.messageReceived(1, JSON.stringify(event));
    }

    function last() {
        return app.endpoint.sent[app.endpoint.sent.length - 1];
    }

    function pods(count, broken) {
        const names = ["jellyfin-7c9f8d6b5-x2kqp", "prowlarr-0", "argocd-application-controller-0", "cilium-operator-6f5b8c7d9-abcde",
            "rook-ceph-osd-3-5d8f7c6b9-zzzzz", "envoy-public-gateway-system-public-gateway-95fb8ae4-q6nsq", "oauth2-proxy-comfyui-6d76fd8b54-hnnzz"];
        const spaces = ["media", "media", "argo-system", "kube-system", "rook-ceph", "envoy-gateway-system", "ai"];
        const rows = [];
        for (let i = 0; i < count; i++) {
            const bad = broken || i === 3;
            rows.push({
                ns: spaces[i % spaces.length],
                name: names[i % names.length],
                title: names[i % names.length],
                cells: bad ? ["0/1", "CrashLoopBackOff", "41 (3m ago)", "5d"] : ["1/1", "Running", "0", (i + 1) + "d"],
                bad: bad,
                diag: bad ? "CrashLoopBackOff, exit 1, 41 redémarrages, dernière ligne de log : level=fatal msg=\"leader election lost\"" : ""
            });
        }
        return rows;
    }

    function kinds() {
        const out = ["pods", "deployments", "statefulsets", "daemonsets", "jobs", "cronjobs", "services", "nodes"].map(
            r => ({ group: r === "pods" || r === "services" || r === "nodes" ? "" : "apps", version: "v1", resource: r, kind: r, namespaced: true, common: true }));
        const words = ["alertmanagers", "applications", "buckets", "certificates", "ciliumnetworkpolicies", "clusters", "databases",
            "gateways", "httproutes", "ingresses", "kustomizations", "leases", "machines", "networkpolicies", "objects",
            "poolers", "queues", "releases", "scheduledbackups", "tunnels", "users", "volumesnapshots", "workloads", "xexposedservices"];
        for (const w of words)
            out.push({ group: "example.io", version: "v1", resource: w, kind: w, namespaced: true });
        return out;
    }

    function prepare() {
        const columns = ["Ready", "Status", "Restarts", "Age"];
        switch (names[step]) {
        case "home":
            backend({ ev: "ready" });
            backend({ ev: "contexts", req: last().req, items: [{ name: "admin@homelab", cluster: "homelab" }], current: "admin@homelab" });
            backend({
                ev: "pulse", req: last().req, time: "02:44:36",
                tiles: [
                    { key: "nodes", label: "Nodes", kind: { group: "", version: "v1", resource: "nodes", kind: "Node", namespaced: false }, total: 6, bad: 0 },
                    { key: "pods", label: "Pods", kind: app.podsKind, total: 290, bad: 2 },
                    { key: "deployments", label: "Deployments", kind: deployments, total: 156, bad: 0 },
                    { key: "statefulsets", label: "StatefulSets", kind: deployments, total: 20, bad: 0 },
                    { key: "daemonsets", label: "DaemonSets", kind: deployments, total: 11, bad: 0 },
                    { key: "jobs", label: "Jobs", kind: deployments, total: 37, bad: 19 }
                ],
                states: [{ status: "Running", count: 276 }, { status: "Completed", count: 12 }, { status: "Error", count: 2, bad: true }],
                warnings: [
                    { ns: "media", title: "pod/jellyfin-7c9f8d6b5-x2kqp", reason: "Unhealthy", message: "Readiness probe failed: HTTP probe failed with statuscode: 503", age: "2m" },
                    { ns: "kube-system", title: "pod/cilium-operator-6f5b8c7d9-abcde", reason: "BackOff", message: "Back-off restarting failed container cilium-operator", age: "14m" },
                    { ns: "immich", title: "job/immich-stack-29850620", reason: "BackoffLimitExceeded", message: "Job has reached the specified backoff limit", age: "3h" }
                ],
                alerts: { firing: 21, critical: 0, pending: 1, silenced: 13 },
                brief: {
                    state: "ready", time: "10:12", signals: 23,
                    budget: "IA : 2 appels, 4 180 / 90 000 jetons aujourd'hui",
                    incidents: [
                        { title: "Nœud lyra tombé, stockage Ceph dégradé",
                          steps: ["Node lyra : NotReady, depuis 2 déc. 14:57", "5 Pod Pending (rook-ceph-osd-1…), depuis 2 déc. 15:02", "Alert CephOSDDown : critical", "Application rook-ceph-cluster : degraded"],
                          cause: "lyra injoignable : ses OSD ne peuvent pas être replanifiés ailleurs (probable)",
                          open: { app: "kube", kind: "Node", name: "lyra" } },
                        { title: "Volumes du monitoring non attachés",
                          steps: ["4 Pod ContainerCreating (loki-write-1…), depuis 2 déc. 16:33", "Application victoria-metrics : progressing"],
                          cause: "attachement RBD en échec tant que Ceph est dégradé (probable)",
                          open: { app: "kube", kind: "Pod", ns: "monitoring", name: "loki-write-1" } },
                        { title: "Moniteurs Kener en panne",
                          steps: ["Monitor Automation : down, depuis 28 nov. 09:00"],
                          cause: "n8n ne répond plus depuis le redémarrage du nœud (probable)",
                          open: { app: "lab", kind: "Monitor", name: "Automation" } }
                    ]
                },
                targets: [
                    { label: "Node lyra", kind: { group: "", version: "v1", resource: "nodes", kind: "Node", namespaced: false }, name: "lyra" },
                    { label: "Pod loki-write-1", kind: app.podsKind, ns: "monitoring", name: "loki-write-1" },
                    null
                ]
            });
            break;
        case "list":
            app.openKind(app.podsKind, "", false);
            backend({ ev: "list", req: last().req, columns: columns, items: pods(last().count, false), offset: 0, total: 289, bad: 2, time: "02:44:36" });
            break;
        case "menu":
            app.openMenu(app.rows[3]);
            break;
        case "picker-kind":
            app.closePicker();
            app.openPicker("kind");
            backend({ ev: "kinds", req: last().req, seq: 0, last: true, items: kinds() });
            break;
        case "keyboard":
            app.closePicker();
            app.filterDraft = "jelly";
            app.filterOpen = true;
            break;
        case "overview-pod":
            app.filterOpen = false;
            app.openDetail({ ns: "kube-system", name: "cilium-operator-6f5b8c7d9-abcde" }, "info");
            backend({
                ev: "overview", req: last().req, title: "Pod cilium-operator-6f5b8c7d9-abcde",
                diag: "CrashLoopBackOff, exit 1, 41 redémarrages, dernière ligne de log : level=fatal msg=\"leader election lost\"",
                facts: [{ k: "Namespace", v: "kube-system" }, { k: "Created", v: "2026-11-27 10:00 UTC (5d)" }, { k: "Owner", v: "ReplicaSet/cilium-operator-6f5b8c7d9" }, { k: "NodeName", v: "atlas" }, { k: "PodIP", v: "10.244.3.17" }, { k: "Phase", v: "Running" }],
                labels: ["app.kubernetes.io/name=cilium-operator", "io.cilium/app=operator", "pod-template-hash=6f5b8c7d9"],
                containers: [
                    { name: "cilium-operator", image: "quay.io/cilium/operator-generic:v1.18.4@sha256:0123456789abcdef0123456789abcdef", state: "CrashLoopBackOff", restarts: 41, last: "Terminated: Error, exit 1, 2026-12-02 02:41 UTC", bad: true },
                    { name: "config", image: "quay.io/cilium/cilium:v1.18.4", state: "Completed", restarts: 0, init: true }
                ],
                containerNames: ["cilium-operator", "config"],
                conditions: [
                    { type: "PodScheduled", status: "True" }, { type: "Initialized", status: "True" },
                    { type: "ContainersReady", status: "False", reason: "ContainersNotReady", message: "containers with unready status: [cilium-operator]", bad: true },
                    { type: "Ready", status: "False", reason: "ContainersNotReady", message: "containers with unready status: [cilium-operator]", bad: true }
                ],
                events: [
                    { age: "3m", type: "Warning", reason: "BackOff", message: "Back-off restarting failed container cilium-operator in pod cilium-operator-6f5b8c7d9-abcde_kube-system", count: 212 },
                    { age: "8m", type: "Normal", reason: "Pulled", message: "Container image already present on machine", count: 42 }
                ]
            });
            break;
        case "logs": {
            app.selectTab("logs");
            const lines = [];
            const width = last().cols;
            for (let i = 0; i < 120; i++)
                lines.push(("level=info msg=\"Leader election lost, retrying\" attempt=" + i + " subsys=cilium-operator-generic " + "x".repeat(200)).slice(0, width));
            backend({ ev: "doc", req: last().req, seq: 0, last: true, lines: lines, containers: ["cilium-operator", "config"], container: "cilium-operator" });
            break;
        }
        case "overview-deployment":
            app.kind = deployments;
            app.openDetail({ ns: "media", name: "jellyfin" }, "info");
            backend({
                ev: "overview", req: last().req, title: "Deployment jellyfin", replicas: 1,
                facts: [{ k: "Namespace", v: "media" }, { k: "Created", v: "2026-03-01 10:00 UTC (276d)" }],
                labels: ["app.kubernetes.io/name=jellyfin"],
                spec: [{ k: "ProgressDeadlineSeconds", v: "600" }, { k: "Replicas", v: "1" }, { k: "RevisionHistoryLimit", v: "3" }],
                status: [{ k: "AvailableReplicas", v: "1" }, { k: "ReadyReplicas", v: "1" }, { k: "Replicas", v: "1" }],
                conditions: [{ type: "Available", status: "True", reason: "MinimumReplicasAvailable" }, { type: "Progressing", status: "True", reason: "NewReplicaSetAvailable" }],
                events: [],
                related: [{ label: "Pods", kind: app.podsKind, ns: "media", labels: "app.kubernetes.io/name=jellyfin" }]
            });
            break;
        case "confirm-scale":
            app.ask("scale");
            break;
        case "drill-down":
            app.closeConfirm();
            app.openRelated(app.related[0]);
            backend({ ev: "list", req: last().req, columns: columns, items: pods(1, false), offset: 0, total: 1, bad: 0, time: "02:45:10" });
            break;
        case "alerts": {
            app.closeConfirm();
            app.openAlerts();
            const jobs = [];
            for (let i = 0; i < 16; i++)
                jobs.push({ id: "j" + i, name: "KubeJobFailed", severity: "warning", state: i < 13 ? "firing" : "silenced", where: "media/bookorbit-config-sync-2987" + (1000 + i), age: "41h", summary: "Job failed to complete.", labels: [], targets: [] });
            const items = [
                { id: "c1", name: "LokiRequestLatency", severity: "critical", state: "firing", where: "monitoring", age: "12m", summary: "loki-write is experiencing 2.1s 99th percentile latency", labels: [], targets: [] },
                { id: "c2", name: "CephHealthWarning", severity: "warning", state: "firing", where: "rook-ceph/rook-ceph-mgr-b-777f5fdc5-fm92x", age: "2d", summary: "Ceph is in the WARNING state", labels: [], targets: [] }
            ].concat(jobs).concat([
                { id: "p1", name: "CPUThrottlingHigh", severity: "info", state: "pending", where: "media/plex-0", age: "2m", summary: "Processes experience elevated CPU throttling.", labels: [], targets: [] },
                { id: "w", name: "Watchdog", severity: "none", state: "firing", where: "", age: "8d", summary: "An alert that should always be firing", labels: [], targets: [] }
            ]);
            backend({ ev: "alerts", req: last().req, seq: 0, last: true, items: items, silences: [{ id: "8b1c", state: "active", matchers: ["alertname=CephPGImbalance"], createdBy: "alex", comment: "PG autoscaler rebalancing", starts: "2026-12-01 09:00 UTC", ends: "2026-12-08 09:00 UTC", endsIn: "6d" }], summary: { firing: 21, critical: 1, pending: 1, silenced: 13 }, source: "monitoring/vmalertmanager-vm-stack-victoria-metrics-k8s-stack, monitoring/vmalert-vm-stack-victoria-metrics-k8s-stack", time: "05:07:54" });
            break;
        }
        case "alert":
            app.alertItems = app.alertItems.slice();
            findChild(app, "alerts").open({
                id: "a", name: "KubeJobFailed", severity: "warning", state: "firing", since: "2026-11-30 12:00 UTC", age: "41h", where: "media/bookorbit-config-sync-29871983",
                summary: "Job failed to complete.", description: "Job media/bookorbit-config-sync-29871983 failed to complete. Removing failed job after investigation should clear this alert.",
                runbook: "https://runbooks.prometheus-operator.dev/runbooks/kubernetes/kubejobfailed",
                labels: ["alertgroup=kubernetes-apps", "condition=true", "container=kube-state-metrics", "job=kube-state-metrics", "job_name=bookorbit-config-sync-29871983", "namespace=media", "pod=vm-stack-kube-state-metrics-7b6c6dc4d7-6dvnj", "service=vm-stack-kube-state-metrics"],
                targets: [{ label: "Job bookorbit-config-sync-29871983", kind: { group: "batch", version: "v1", resource: "jobs", kind: "Job", namespaced: true }, ns: "media", name: "bookorbit-config-sync-29871983" }, { label: "Namespace media", kind: { group: "", version: "v1", resource: "namespaces", kind: "Namespace", namespaced: false }, name: "media" }]
            });
            break;
        case "silences":
            findChild(app, "alerts").closeItem();
            findChild(app, "alerts").setMode("silences");
            break;
        }
    }

    function findChild(item, name) {
        if (item.objectName === name)
            return item;
        for (let i = 0; i < item.children.length; i++) {
            const found = findChild(item.children[i], name);
            if (found)
                return found;
        }
        return null;
    }

    function shoot() {
        if (step >= names.length) {
            Qt.quit();
            return;
        }
        prepare();
        settle.restart();
    }

    Timer {
        id: settle
        interval: 300
        onTriggered: loader.item.grabToImage(function (result) {
            result.saveToFile(win.out + "/" + win.names[win.step] + ".png");
            win.step += 1;
            win.shoot();
        })
    }

    Timer {
        interval: 500
        running: true
        onTriggered: win.shoot()
    }
}
