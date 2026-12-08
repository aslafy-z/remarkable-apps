pragma ComponentBehavior: Bound
import QtQuick 2.15
import "meteo.js" as M

// Hour-by-hour chart: pictograms, temperature, rain (amount as bars,
// probability as a line), wind and UV, over a shared time axis. Night hours
// are shaded. Values are written every `step` hours so that the chart reads
// without guessing from the curves.
Item {
    id: chart

    property real s: 1
    property var hours: []
    property int offset: 0
    // Hours between two written values.
    property int step: 3

    readonly property int n: hours ? hours.length : 0
    readonly property real gutter: Math.round(96 * s)
    readonly property real plotW: width - gutter - Math.round(8 * s)
    readonly property real cell: n > 0 ? plotW / n : 1
    readonly property real pictoH: Math.round(76 * s)

    function xAt(i) {
        return gutter + (i + 0.5) * cell;
    }

    onHoursChanged: plot.requestPaint()
    onWidthChanged: plot.requestPaint()
    onHeightChanged: plot.requestPaint()

    // Pictograms, one per step.
    Repeater {
        model: chart.n > 0 ? Math.ceil(chart.n / chart.step) : 0

        Picto {
            required property int index
            readonly property var hour: chart.hours[Math.min(chart.n - 1, index * chart.step + Math.floor(chart.step / 2))]
            width: Math.min(chart.pictoH, chart.cell * chart.step)
            height: width
            x: chart.xAt(index * chart.step + (chart.step - 1) / 2) - width / 2
            y: 0
            kind: hour ? M.codeKind(hour.code) : "clear"
            night: hour ? !hour.day : false
        }
    }

    Canvas {
        id: plot
        anchors.fill: parent
        anchors.topMargin: chart.pictoH + Math.round(6 * chart.s)

        function arrow(ctx, cx, cy, deg, len) {
            // The arrow points where the wind blows to.
            const a = (deg + 180 - 90) * Math.PI / 180;
            const dx = Math.cos(a) * len / 2, dy = Math.sin(a) * len / 2;
            ctx.beginPath();
            ctx.moveTo(cx - dx, cy - dy);
            ctx.lineTo(cx + dx, cy + dy);
            ctx.stroke();
            const h = len * 0.38;
            ctx.beginPath();
            ctx.moveTo(cx + dx, cy + dy);
            ctx.lineTo(cx + dx - Math.cos(a - 0.5) * h, cy + dy - Math.sin(a - 0.5) * h);
            ctx.lineTo(cx + dx - Math.cos(a + 0.5) * h, cy + dy - Math.sin(a + 0.5) * h);
            ctx.closePath();
            ctx.fill();
        }

        function line(ctx, key, y0, y1, lo, hi) {
            ctx.beginPath();
            let started = false;
            for (let i = 0; i < chart.n; i++) {
                const v = chart.hours[i][key];
                if (v === null || v === undefined) {
                    started = false;
                    continue;
                }
                const y = y1 - (v - lo) / (hi - lo) * (y1 - y0);
                if (started)
                    ctx.lineTo(chart.xAt(i), y);
                else
                    ctx.moveTo(chart.xAt(i), y);
                started = true;
            }
            ctx.stroke();
        }

        function label(ctx, text, x, y, size, bold, align) {
            ctx.font = (bold ? "bold " : "") + Math.round(size * chart.s) + "px 'Noto Sans'";
            ctx.textAlign = align || "center";
            ctx.fillText(text, x, y);
        }

        onPaint: {
            const ctx = getContext("2d");
            ctx.reset();
            const n = chart.n;
            if (n === 0)
                return;
            const s = chart.s, H = height, g = chart.gutter, right = g + chart.plotW;
            const hs = chart.hours;
            const lw = Math.max(2, Math.round(3 * s));
            // Vertical layout of the bands.
            const tTop = Math.round(34 * s), tBot = Math.round(H * 0.42);
            const rTop = tBot + Math.round(96 * s), rBot = Math.round(H * 0.66);
            const wTop = rBot + Math.round(70 * s), wBot = Math.round(H * 0.86);
            const arrowY = wBot + Math.round(30 * s);
            const uvY = arrowY + Math.round(48 * s);
            const axisY = H - Math.round(8 * s);

            // Night shading and day separators.
            ctx.fillStyle = "#e6e6e6";
            for (let i = 0; i < n; i++) {
                if (!hs[i].day)
                    ctx.fillRect(chart.xAt(i) - chart.cell / 2, 0, chart.cell + 0.5, axisY - Math.round(34 * s));
            }
            ctx.fillStyle = "black";
            ctx.strokeStyle = "black";
            ctx.lineWidth = Math.max(1, Math.round(2 * s));
            for (let i = 0; i < n; i++) {
                const d = M.local(hs[i].t, chart.offset);
                if (i > 0 && d.getUTCHours() === 0) {
                    const x = chart.xAt(i) - chart.cell / 2;
                    ctx.beginPath();
                    ctx.moveTo(x, 0);
                    ctx.lineTo(x, axisY - Math.round(34 * s));
                    ctx.stroke();
                    label(ctx, M.shortDay(hs[i].t, chart.offset), x + Math.round(6 * s), Math.round(24 * s), 22, true, "left");
                }
            }

            // Temperature, felt temperature in gray.
            let lo = 1e9, hi = -1e9;
            for (let i = 0; i < n; i++) {
                for (const k of ["temp", "feels"]) {
                    const v = hs[i][k];
                    if (v !== null && v !== undefined) {
                        lo = Math.min(lo, v);
                        hi = Math.max(hi, v);
                    }
                }
            }
            lo = Math.floor(lo - 1);
            hi = Math.ceil(hi + 1);
            const tLabelTop = tTop + Math.round(36 * s);
            label(ctx, "Temp.", Math.round(4 * s), tTop + Math.round(20 * s), 20, true, "left");
            label(ctx, M.temp(hi), g - Math.round(8 * s), tLabelTop + Math.round(8 * s), 20, false, "right");
            label(ctx, M.temp(lo), g - Math.round(8 * s), tBot, 20, false, "right");
            ctx.strokeStyle = "#909090";
            ctx.lineWidth = Math.max(1, Math.round(2 * s));
            line(ctx, "feels", tLabelTop, tBot, lo, hi);
            ctx.strokeStyle = "black";
            ctx.lineWidth = lw;
            line(ctx, "temp", tLabelTop, tBot, lo, hi);
            for (let i = Math.floor(chart.step / 2); i < n; i += chart.step) {
                const v = hs[i].temp;
                if (v === null)
                    continue;
                const y = tBot - (v - lo) / (hi - lo) * (tBot - tLabelTop);
                ctx.beginPath();
                ctx.arc(chart.xAt(i), y, Math.round(5 * s), 0, 2 * Math.PI);
                ctx.fill();
                label(ctx, M.temp(v), chart.xAt(i), y - Math.round(14 * s), 24, true);
            }

            // Rain: probability written above, amount as bars, probability
            // as a line over the same band (0 to 100 %).
            let maxRain = 2;
            for (let i = 0; i < n; i++)
                maxRain = Math.max(maxRain, hs[i].rain || 0);
            maxRain = Math.ceil(maxRain);
            label(ctx, "Pluie", Math.round(4 * s), rTop - Math.round(58 * s), 20, true, "left");
            label(ctx, "risque", g - Math.round(8 * s), rTop - Math.round(32 * s), 18, false, "right");
            label(ctx, "mm", g - Math.round(8 * s), rTop - Math.round(6 * s), 18, false, "right");
            ctx.fillStyle = "#808080";
            for (let i = 0; i < n; i++) {
                const r = hs[i].rain || 0;
                if (r <= 0)
                    continue;
                const h = Math.max(Math.round(3 * s), r / maxRain * (rBot - rTop));
                ctx.fillRect(chart.xAt(i) - chart.cell * 0.38, rBot - h, chart.cell * 0.76, h);
            }
            // Guides at 50 and 100 % for the probability line.
            ctx.strokeStyle = "#a0a0a0";
            ctx.lineWidth = 1;
            for (const f of [0.5, 1]) {
                const y = Math.round(rBot - f * (rBot - rTop)) + 0.5;
                ctx.beginPath();
                ctx.moveTo(g, y);
                ctx.lineTo(right, y);
                ctx.stroke();
            }
            ctx.fillStyle = "black";
            label(ctx, "100 %", g - Math.round(8 * s), rTop + Math.round(20 * s), 16, false, "right");
            label(ctx, "50 %", g - Math.round(8 * s), Math.round((rTop + rBot) / 2) + Math.round(8 * s), 16, false, "right");
            ctx.strokeStyle = "black";
            ctx.lineWidth = Math.max(1, Math.round(2 * s));
            ctx.beginPath();
            ctx.moveTo(g, rBot);
            ctx.lineTo(right, rBot);
            ctx.stroke();
            ctx.lineWidth = lw;
            line(ctx, "prob", rTop, rBot, 0, 100);
            for (let i = Math.floor(chart.step / 2); i < n; i += chart.step) {
                label(ctx, M.pct(hs[i].prob), chart.xAt(i), rTop - Math.round(32 * s), 20, false);
                let sum = 0;
                for (let k = i - Math.floor(chart.step / 2); k < Math.min(n, i - Math.floor(chart.step / 2) + chart.step); k++)
                    sum += hs[k].rain || 0;
                if (sum > 0)
                    label(ctx, M.num(sum, 1), chart.xAt(i), rTop - Math.round(6 * s), 20, true);
            }

            // Wind: speed in black, gusts in gray, arrows and speeds under.
            let maxWind = 20;
            for (let i = 0; i < n; i++)
                maxWind = Math.max(maxWind, hs[i].gust || 0, hs[i].wind || 0);
            maxWind = Math.ceil(maxWind / 10) * 10;
            label(ctx, "Vent", Math.round(4 * s), wTop - Math.round(34 * s), 20, true, "left");
            label(ctx, "rafales", g - Math.round(8 * s), wTop - Math.round(6 * s), 18, false, "right");
            ctx.strokeStyle = "#909090";
            ctx.lineWidth = Math.max(1, Math.round(2 * s));
            line(ctx, "gust", wTop, wBot, 0, maxWind);
            ctx.strokeStyle = "black";
            ctx.lineWidth = lw;
            line(ctx, "wind", wTop, wBot, 0, maxWind);
            ctx.lineWidth = Math.max(1, Math.round(2 * s));
            for (let i = Math.floor(chart.step / 2); i < n; i += chart.step) {
                const h = hs[i];
                if (h.gust !== null)
                    label(ctx, Math.round(h.gust), chart.xAt(i), wTop - Math.round(6 * s), 18, false);
                if (h.dir !== null)
                    arrow(ctx, chart.xAt(i), arrowY - Math.round(8 * s), h.dir, Math.round(30 * s));
                label(ctx, M.num(Math.round(h.wind || 0)), chart.xAt(i), arrowY + Math.round(24 * s), 20, true);
                label(ctx, h.uv === null ? "-" : M.num(Math.round(h.uv)), chart.xAt(i), uvY + Math.round(20 * s), 20, false);
            }
            label(ctx, "km/h", g - Math.round(8 * s), arrowY + Math.round(24 * s), 18, false, "right");
            label(ctx, "UV", g - Math.round(8 * s), uvY + Math.round(20 * s), 18, true, "right");

            // Time axis.
            ctx.lineWidth = Math.max(1, Math.round(2 * s));
            for (let i = 0; i < n; i += chart.step) {
                label(ctx, M.hourLabel(hs[i].t, chart.offset), chart.xAt(i) - chart.cell / 2 + Math.round(2 * s), axisY, 20, false, "left");
            }
        }
    }
}
