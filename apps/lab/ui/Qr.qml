import QtQuick 2.15
import "qrcode.js" as QR

// QR code drawn with rectangles: dark modules merged into horizontal runs,
// a 4-module quiet zone, the largest whole module size that fits.
Rectangle {
    id: qr
    property string text: ""
    property real side: 300
    readonly property var code: runs(text)
    readonly property real cell: code.n ? Math.floor(side / (code.n + 8)) : 0

    function runs(value) {
        if (!value) return { n: 0, runs: [] };
        var q = QR.qrcode(0, "M");
        q.addData(value);
        q.make();
        var n = q.getModuleCount(), out = [];
        for (var r = 0; r < n; r++) {
            var c = 0;
            while (c < n) {
                if (!q.isDark(r, c)) { c++; continue; }
                var start = c;
                while (c < n && q.isDark(r, c)) c++;
                out.push({ r: r, c: start, len: c - start });
            }
        }
        return { n: n, runs: out };
    }

    visible: code.n > 0
    width: (code.n + 8) * cell
    height: width
    color: "white"
    border.width: 2
    border.color: "black"
    Repeater {
        model: qr.code.runs
        Rectangle {
            x: (modelData.c + 4) * qr.cell
            y: (modelData.r + 4) * qr.cell
            width: modelData.len * qr.cell
            height: qr.cell
            color: "black"
        }
    }
}
