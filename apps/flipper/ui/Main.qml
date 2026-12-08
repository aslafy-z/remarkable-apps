import QtQuick 2.15
import Qt.labs.settings 1.0
import "Physics.js" as P

// Pinball played with the stylus: press on the left of the table for the left
// flipper, on the right for the right one, in the middle for both. Drag down
// in the plunger lane and lift the pen to launch.
Rectangle {
    id: root
    anchors.fill: parent
    color: "white"

    signal close

    property string settingsFile: "/home/root/.config/flipper.ini"
    property bool running: true   // the PC harness drives advance() itself
    property bool autoplay: false
    property bool paused: false
    property bool over: false

    property real u: width / 1404
    property real railW: 236 * u
    property real s: Math.min((width - railW - 8 * u) / P.W, height / P.H)
    property real boardX: (width - railW - P.W * s) / 2
    property real boardY: (height - P.H * s) / 2

    property var speeds: [0.35, 0.5, 0.75, 1.0]
    property var speedNames: ["Très lente", "Lente", "Moyenne", "Normale"]
    property real speed: speeds[store.speedIdx]

    property var st: P.newGame()
    property real bx: P.START.x
    property real by: P.START.y
    property real a0: P.FL.rest
    property real a1: Math.PI - P.FL.rest
    property int score: 0
    property int balls: 3
    property int mult: 1
    property var lit: [false, false, false]
    property var flash: [0, 0, 0]
    property bool inLane: true
    property real pull: 0
    property string device: "aucune"

    property var sources: ({})
    property real lastMs: 0

    function unloading() {
        saveBest();
    }

    function saveBest() {
        if (score > store.best)
            store.best = score;
    }

    function newGame() {
        saveBest();
        st = P.newGame();
        sources = {};
        over = false;
        paused = false;
        pull = 0;
        sync([]);
    }

    function sync(ev) {
        bx = st.ball.x;
        by = st.ball.y;
        a0 = st.flips[0].a;
        a1 = st.flips[1].a;
        score = st.score;
        balls = st.balls;
        mult = st.mult;
        inLane = P.ballInLane(st);
        var f = flash.slice(), l = st.lit.slice();
        for (var i = 0; i < 3; i++)
            f[i] = Math.max(0, f[i] - 1);
        for (i = 0; i < ev.length; i++) {
            if (ev[i].indexOf("bumper") === 0)
                f[parseInt(ev[i].charAt(6))] = 4;
        }
        flash = f;
        lit = l;
        if (st.over && !over) {
            over = true;
            saveBest();
        }
    }

    function autoFlip() {
        var b = st.ball;
        st.flips[0].up = b.y > 1320 && b.y < 1470 && b.x > 250 && b.x < 470 && b.vy > 20;
        st.flips[1].up = b.y > 1320 && b.y < 1470 && b.x > 450 && b.x < 670 && b.vy > 20;
        if (P.ballInLane(st) && Math.abs(b.vy) < 1)
            P.launch(st, 0.6 + 0.4 * Math.random());
    }

    // Advances the game by dt real seconds.
    function advance(dt) {
        if (paused || over)
            return;
        if (autoplay)
            autoFlip();
        var t = Math.min(dt, 0.05) * speed;
        sync(P.step(st, t, Math.max(2, Math.ceil(t / 0.002))));
    }

    function zoneFor(lx) {
        return lx < 400 ? "L" : (lx > 520 ? "R" : "B");
    }

    function applyFlippers() {
        if (autoplay)
            return;
        var l = false, r = false, p = 0;
        for (var k in sources) {
            var z = sources[k].zone;
            l = l || z === "L" || z === "B";
            r = r || z === "R" || z === "B";
            if (z === "plunger")
                p = Math.max(p, sources[k].pull);
        }
        st.flips[0].up = l;
        st.flips[1].up = r;
        pull = p;
    }

    // One pointer source (pen, mouse, finger) pressed, moved or lifted at pos,
    // in board pixels.
    property point penPos: Qt.point(-1, -1)
    property bool penDown: false

    function nonZero(p) {
        return p.x !== 0 || p.y !== 0;
    }

    // Latest known pen position in board pixels, from whichever source has one.
    function penAt(pos, scenePos, via) {
        var p = nonZero(pos) ? pos : (nonZero(scenePos) ? board.mapFromItem(null, scenePos.x, scenePos.y) : null);
        if (!p)
            return;
        penPos = p;
        if (penDown)
            input("pen", true, p, "stylet (" + via + ")");
    }

    function penPress(down) {
        penDown = down;
        if (penPos.x >= 0)
            input("pen", down, penPos, "stylet");
    }

    function input(src, pressed, pos, label) {
        // Handlers on the tablet report 0,0 before the real position.
        if (pressed && !nonZero(pos))
            return;
        var lx = pos.x / s, ly = pos.y / s;
        device = label + " " + Math.round(lx) + "," + Math.round(ly);
        console.log("flipper input " + src + " " + (pressed ? "down" : "up") + " " + Math.round(lx) + " " + Math.round(ly));
        var cur = sources[src];
        if (pressed) {
            if (!cur) {
                var plunger = lx > P.LANE_X - 20 && ly > 900;
                cur = { zone: plunger ? "plunger" : zoneFor(lx), y0: ly, pull: 0 };
                sources[src] = cur;
            } else if (cur.zone === "plunger") {
                cur.pull = Math.max(0, Math.min(1, (ly - cur.y0) / 220));
                cur.moved = cur.moved || cur.pull > 0.05;
            } else {
                cur.zone = zoneFor(lx);
            }
        } else if (cur) {
            if (cur.zone === "plunger" && !paused)
                P.launch(st, cur.moved ? cur.pull : 0.7);
            delete sources[src];
        }
        applyFlippers();
    }

    Settings {
        id: store
        fileName: root.settingsFile
        category: "flipper"
        property int best: 0
        property int speedIdx: 1
    }

    Timer {
        interval: 16
        repeat: true
        running: root.running && !root.paused && !root.over
        onRunningChanged: root.lastMs = 0
        onTriggered: {
            var now = Date.now();
            if (root.lastMs > 0)
                root.advance((now - root.lastMs) / 1000);
            root.lastMs = now;
        }
    }

    Item {
        id: board
        x: root.boardX
        y: root.boardY
        width: P.W * root.s
        height: P.H * root.s

        Canvas {
            id: table
            anchors.fill: parent
            onWidthChanged: requestPaint()
            onHeightChanged: requestPaint()
            onPaint: {
                var ctx = getContext("2d");
                ctx.reset();
                ctx.scale(root.s, root.s);
                ctx.fillStyle = "white";
                ctx.fillRect(0, 0, P.W, P.H);

                ctx.fillStyle = "#bbbbbb";
                ctx.font = "bold 92px 'Noto Sans', sans-serif";
                ctx.textAlign = "center";
                ctx.fillText("FLIPPER", 460, 900);

                ctx.fillStyle = "#999999";
                ctx.font = "26px 'Noto Sans', sans-serif";
                ctx.fillText("gauche", 220, 1590);
                ctx.fillText("les deux", 460, 1590);
                ctx.fillText("droite", 700, 1590);
                ctx.save();
                ctx.translate(920, 1100);
                ctx.rotate(Math.PI / 2);
                ctx.fillText("lanceur : tirer vers le bas", 0, 10);
                ctx.restore();

                ctx.fillStyle = "#cccccc";
                for (var side = 0; side < 2; side++) {
                    ctx.beginPath();
                    var x0 = side === 0 ? 110 : 810, x1 = side === 0 ? 240 : 680;
                    ctx.moveTo(x0, 980);
                    ctx.lineTo(x1, 1240);
                    ctx.lineTo(x0, 1160);
                    ctx.closePath();
                    ctx.fill();
                }

                ctx.strokeStyle = "black";
                ctx.lineCap = "round";
                for (var i = 0; i < P.segs.length; i++) {
                    var g = P.segs[i];
                    ctx.lineWidth = g.kind === "sling" ? 10 : 7;
                    ctx.beginPath();
                    ctx.moveTo(g.ax, g.ay);
                    ctx.lineTo(g.bx, g.by);
                    ctx.stroke();
                }
            }
        }

        Repeater {
            model: P.lanes.length
            Rectangle {
                property var c: P.lanes[index]
                x: (c.x - 22) * root.s
                y: (c.y - 22) * root.s
                width: 44 * root.s
                height: width
                radius: width / 2
                border.width: 4 * root.s
                border.color: "black"
                color: root.lit[index] ? "black" : "white"
            }
        }

        Repeater {
            model: P.bumpers.length
            Rectangle {
                property var c: P.bumpers[index]
                property bool hit: root.flash[index] > 0
                x: (c.x - c.r) * root.s
                y: (c.y - c.r) * root.s
                width: 2 * c.r * root.s
                height: width
                radius: width / 2
                color: hit ? "black" : "white"
                border.width: 8 * root.s
                border.color: "black"
                Text {
                    anchors.centerIn: parent
                    text: "100"
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: 26 * root.s
                    color: parent.hit ? "white" : "black"
                }
            }
        }

        Rectangle {
            id: plungerHead
            x: (P.LANE_X + 8) * root.s
            y: (P.FLOOR_Y + 4 + root.pull * 26) * root.s
            width: (960 - P.LANE_X - 16) * root.s
            height: 10 * root.s
            color: "black"
        }

        Repeater {
            model: 2
            Rectangle {
                property var pv: P.PIVOTS[index]
                x: (pv.x - P.FL.r) * root.s
                y: (pv.y - P.FL.r) * root.s
                width: (P.FL.len + 2 * P.FL.r) * root.s
                height: 2 * P.FL.r * root.s
                radius: height / 2
                color: "black"
                transform: Rotation {
                    origin.x: P.FL.r * root.s
                    origin.y: P.FL.r * root.s
                    angle: (index === 0 ? root.a0 : root.a1) * 180 / Math.PI
                }
            }
        }

        Rectangle {
            id: ball
            x: (root.bx - P.R) * root.s
            y: (root.by - P.R) * root.s
            width: 2 * P.R * root.s
            height: width
            radius: width / 2
            color: "black"
            Rectangle {
                x: parent.width * 0.22
                y: parent.width * 0.22
                width: parent.width * 0.28
                height: width
                radius: width / 2
                color: "white"
            }
        }

        // Pointer input: pen, mouse and fingers all feed root.input().
        Item {
            id: pad
            anchors.fill: parent

            // The pen: on this tablet the PointHandler reports press and
            // release at 0,0, so the position also comes from hovering.
            HoverHandler {
                id: penHover
                acceptedDevices: PointerDevice.Stylus | PointerDevice.Airbrush
                onPointChanged: root.penAt(point.position, point.scenePosition, "survol")
            }
            PointHandler {
                id: pen
                acceptedDevices: PointerDevice.Stylus | PointerDevice.Airbrush
                onActiveChanged: {
                    console.log("flipper pen " + (active ? "press" : "release")
                                + " pos " + point.position + " scene " + point.scenePosition
                                + " press " + point.pressPosition + " hover " + penHover.point.position);
                    root.penAt(point.position, point.scenePosition, "pointe");
                    root.penPress(active);
                }
                onPointChanged: if (active) root.penAt(point.position, point.scenePosition, "pointe")
            }
            PointHandler {
                id: mouse
                acceptedDevices: PointerDevice.Mouse
                property point at: point.position
                onActiveChanged: root.input("mouse", active, at, "souris")
                onAtChanged: if (active) root.input("mouse", true, at, "souris")
            }
            MultiPointTouchArea {
                anchors.fill: parent
                mouseEnabled: false
                maximumTouchPoints: 5
                function feed(points, pressed) {
                    for (var i = 0; i < points.length; i++)
                        root.input("t" + points[i].pointId, pressed, Qt.point(points[i].x, points[i].y), "doigt");
                }
                onPressed: (points) => feed(points, true)
                onUpdated: (points) => feed(points, true)
                onReleased: (points) => feed(points, false)
                onCanceled: (points) => feed(points, false)
            }
        }

        Rectangle {
            visible: root.over || root.paused
            anchors.centerIn: parent
            width: parent.width * 0.7
            height: overlayCol.height + 80 * root.u
            color: "white"
            border.width: 6 * root.u
            border.color: "black"
            radius: 16 * root.u

            Column {
                id: overlayCol
                anchors.centerIn: parent
                width: parent.width - 80 * root.u
                spacing: 30 * root.u
                Text {
                    width: parent.width
                    horizontalAlignment: Text.AlignHCenter
                    text: root.over ? "Partie terminée" : "Pause"
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: 64 * root.u
                }
                Text {
                    width: parent.width
                    horizontalAlignment: Text.AlignHCenter
                    visible: root.over
                    text: "Score " + root.score + (root.score >= store.best && root.score > 0 ? "\nNouveau record" : "\nRecord " + store.best)
                    font.family: "Noto Sans"
                    font.pixelSize: 40 * root.u
                }
                Btn {
                    u: root.u
                    width: parent.width
                    dark: true
                    label: root.over ? "Rejouer" : "Reprendre"
                    onClicked: root.over ? root.newGame() : (root.paused = false)
                }
            }
        }
    }

    // Finger swipe up from the bottom edge closes the app. Fingers only: the
    // pen plays near that edge. Passive grab, so the flippers still get it.
    Item {
        anchors.fill: parent
        property real pressY: -1
        property real lastY: -1
        PointHandler {
            acceptedDevices: PointerDevice.TouchScreen
            target: null
            onActiveChanged: {
                if (active) {
                    parent.pressY = point.pressPosition.y;
                    parent.lastY = point.position.y;
                    return;
                }
                if (parent.pressY >= root.height - 70 * root.u && parent.pressY - parent.lastY >= 300 * root.u) {
                    root.saveBest();
                    root.close();
                }
            }
            onPointChanged: if (active) parent.lastY = point.position.y
        }
    }

    // Right rail: scores at the top, buttons stacked from the bottom with
    // Close lowest, for one-handed use.
    Rectangle {
        id: rail
        x: root.width - root.railW
        width: root.railW
        height: root.height
        color: "white"
        Rectangle { width: 3 * root.u; height: parent.height; color: "black" }

        Column {
            x: 22 * root.u
            y: 30 * root.u
            width: parent.width - 36 * root.u
            spacing: 6 * root.u

            Text { text: "Score"; font.family: "Noto Sans"; font.pixelSize: 28 * root.u }
            Text { text: root.score; font.family: "Noto Sans"; font.bold: true; font.pixelSize: 52 * root.u }
            Item { width: 1; height: 16 * root.u }
            Text { text: "Record"; font.family: "Noto Sans"; font.pixelSize: 28 * root.u }
            Text { text: Math.max(store.best, root.score); font.family: "Noto Sans"; font.bold: true; font.pixelSize: 40 * root.u }
            Item { width: 1; height: 16 * root.u }
            Text { text: "Billes"; font.family: "Noto Sans"; font.pixelSize: 28 * root.u }
            Row {
                spacing: 12 * root.u
                Repeater {
                    model: 3
                    Rectangle {
                        width: 34 * root.u
                        height: width
                        radius: width / 2
                        border.width: 3 * root.u
                        border.color: "black"
                        color: index < root.balls ? "black" : "white"
                    }
                }
            }
            Item { width: 1; height: 16 * root.u }
            Text { text: "Bonus"; font.family: "Noto Sans"; font.pixelSize: 28 * root.u }
            Text { text: "x" + root.mult; font.family: "Noto Sans"; font.bold: true; font.pixelSize: 40 * root.u }
            Item { width: 1; height: 24 * root.u }
            Text {
                width: parent.width
                wrapMode: Text.WordWrap
                font.family: "Noto Sans"
                font.pixelSize: 24 * root.u
                text: root.inLane && !root.over
                      ? "Bille prête : tire le lanceur vers le bas dans le couloir de droite, puis lève le stylet."
                      : "Appuie à gauche ou à droite pour un batteur, au centre pour les deux. Allume les 3 couloirs du haut pour le bonus."
            }
        }

        Column {
            x: 18 * root.u
            width: parent.width - 30 * root.u
            anchors.bottom: parent.bottom
            anchors.bottomMargin: 24 * root.u
            spacing: 16 * root.u

            Text {
                width: parent.width
                wrapMode: Text.WordWrap
                color: "#777777"
                font.family: "Noto Sans"
                font.pixelSize: 20 * root.u
                text: "v3 · Entrée : " + root.device
            }
            Btn {
                u: root.u
                width: parent.width
                label: "Vitesse\n" + root.speedNames[store.speedIdx]
                onClicked: store.speedIdx = (store.speedIdx + 1) % root.speeds.length
            }
            Btn {
                u: root.u
                width: parent.width
                label: "Nouvelle partie"
                onClicked: root.newGame()
            }
            Btn {
                u: root.u
                width: parent.width
                label: "Lancer"
                enabled: root.inLane && !root.over && !root.paused
                opacity: enabled ? 1 : 0.4
                onClicked: P.launch(root.st, 0.6 + 0.4 * Math.random())
            }
            Btn {
                u: root.u
                width: parent.width
                label: root.paused ? "Reprendre" : "Pause"
                enabled: !root.over
                opacity: enabled ? 1 : 0.4
                onClicked: root.paused = !root.paused
            }
            Btn {
                u: root.u
                width: parent.width
                dark: true
                label: "Fermer"
                onClicked: { root.saveBest(); root.close(); }
            }
        }
    }
}
