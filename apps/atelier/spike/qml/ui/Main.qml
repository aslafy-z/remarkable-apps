import QtQuick 2.15

// QML half of the input spike: shows what the pen and the fingers report to
// an AppLoad QML app (pressure, rotation, contact size, device) and draws
// pressure-sized dots on a Canvas so ink latency can be measured.
Rectangle {
    id: root
    signal close
    function unloading() {}

    color: "white"
    property var queue: []
    property int logged: 0
    property string penInfo: "stylet: -"
    property string touchInfo: "doigt: -"

    function note(kind, p, dev) {
        var s = kind + " pos " + Math.round(p.position.x) + "," + Math.round(p.position.y)
            + " pression " + p.pressure.toFixed(3)
            + " rotation " + p.rotation.toFixed(1)
            + " ellipse " + p.ellipseDiameters.width.toFixed(1) + "x" + p.ellipseDiameters.height.toFixed(1)
            + " device " + (dev ? dev.name + " type " + dev.type + " ptr " + dev.pointerType + " caps " + dev.capabilities : "?");
        if (root.logged < 120) {
            console.log("[atelier-qml-spike] " + s);
            root.logged++;
        }
        return s;
    }

    function dot(p, r) {
        if (p.x === 0 && p.y === 0)
            return;
        queue.push({x: p.x, y: p.y, r: r});
        canvas.markDirty(Qt.rect(p.x - r - 1, p.y - r - 1, 2 * r + 2, 2 * r + 2));
    }

    Canvas {
        id: canvas
        anchors.fill: parent
        onPaint: {
            var ctx = getContext("2d");
            ctx.fillStyle = "black";
            for (var i = 0; i < root.queue.length; i++) {
                var d = root.queue[i];
                ctx.beginPath();
                ctx.arc(d.x, d.y, d.r, 0, 2 * Math.PI);
                ctx.fill();
            }
            root.queue = [];
        }
    }

    HoverHandler {
        acceptedDevices: PointerDevice.Stylus | PointerDevice.Airbrush
        onPointChanged: root.penInfo = "survol " + root.note("hover", point, point.device)
    }
    PointHandler {
        acceptedDevices: PointerDevice.Stylus | PointerDevice.Airbrush
        onPointChanged: {
            root.penInfo = root.note("pen", point, point.device);
            if (active)
                root.dot(point.position, 1 + point.pressure * 14);
        }
    }
    PointHandler {
        acceptedDevices: PointerDevice.TouchScreen
        onPointChanged: {
            root.touchInfo = root.note("touch", point, point.device);
            if (active)
                root.dot(point.position, 4);
        }
    }
    MouseArea {
        anchors.fill: parent
        onPressed: mouse => root.dot(Qt.point(mouse.x, mouse.y), 6)
        onPositionChanged: mouse => {
            root.dot(Qt.point(mouse.x, mouse.y), 6);
            if (root.logged < 120) {
                console.log("[atelier-qml-spike] mouse " + mouse.x + "," + mouse.y + " source " + mouse.source);
                root.logged++;
            }
        }
    }

    Column {
        x: 20; y: 20; spacing: 10
        Text { text: root.penInfo; font.pixelSize: 26; width: 1250; wrapMode: Text.WrapAnywhere }
        Text { text: root.touchInfo; font.pixelSize: 26; width: 1250; wrapMode: Text.WrapAnywhere }
    }

    Rectangle {
        x: parent.width - 220; y: parent.height - 120; width: 200; height: 100
        color: "black"
        Text { anchors.centerIn: parent; text: "Fermer"; color: "white"; font.pixelSize: 32 }
        TapHandler { acceptedDevices: PointerDevice.AllDevices; onTapped: root.close() }
    }
}
