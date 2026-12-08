import QtQuick 2.15
import QtTest 1.2
import "../ui"

Item {
    id: host
    width: 1404
    height: 1872

    Loader {
        id: loader
        anchors.fill: parent
    }

    TestCase {
        id: tc
        name: "App"
        when: windowShown

        property var app: null
        property int closes: 0

        function init() {
            loader.source = "";
            loader.setSource("../ui/main.qml", { settingsFile: "/tmp/esquisse-test-ui.ini" });
            app = loader.item;
            app.liftDelay = 150;
            app.hoverCap = 400;
            closes = 0;
            app.close.connect(() => tc.closes++);
            wait(20);
            backend({ ev: "ready" });
            app.endpoint.sent = [];
        }

        function backend(msg) {
            app.endpoint.messageReceived(1, JSON.stringify(msg));
        }

        function state(extra) {
            var st = { ev: "state", session: "s1", created: 1764800000000, strokes: 1, canUndo: true, canRedo: false,
                       pending: false, subject: "", busy: false, engineA: true, engineB: false,
                       budget: { spentA: 0.01, limitA: 0.5, countA: 1, spentB: 0, limitB: 0.5, countB: 0 },
                       used: 1048576, limit: 89128960, hasDrawing: true };
            for (var k in extra)
                st[k] = extra[k];
            backend(st);
        }

        function ops() {
            return app.endpoint.sent.map(m => m.op);
        }

        function drawStroke(x0, y0) {
            mousePress(app.drawing, x0, y0);
            mouseMove(app.drawing, x0 + 100, y0 + 100, -1, Qt.LeftButton);
            mouseMove(app.drawing, x0 + 200, y0 + 50, -1, Qt.LeftButton);
            mouseRelease(app.drawing, x0 + 200, y0 + 50);
        }

        function button(text) {
            var found = null;
            function walk(item) {
                if (found)
                    return;
                if (item.text === text && item.clicked !== undefined && item.visible)
                    found = item;
                for (var i = 0; i < item.children.length; i++)
                    walk(item.children[i]);
            }
            walk(app);
            verify(found !== null, "button " + text);
            return found;
        }

        function test_open_on_ready() {
            loader.source = "";
            loader.setSource("../ui/main.qml", { settingsFile: "/tmp/esquisse-test-ui.ini" });
            app = loader.item;
            app.endpoint.sent = [];
            backend({ ev: "ready" });
            var open = app.endpoint.sent[0];
            compare(open.op, "open");
            compare(open.width, 1204);
            compare(open.height, 1872);
        }

        function test_stroke_then_auto_suggest() {
            state({});
            drawStroke(300, 300);
            compare(ops(), ["cancel", "stroke"]);
            var st = app.endpoint.sent[1];
            compare(st.pts.slice(0, 2), [300, 300]);
            compare(st.t.length, st.pts.length / 2);
            verify(st.at > 0);
            verify(app.drawing.has("s" + st.at));
            tryVerify(() => ops().indexOf("suggest") >= 0, 2000);
            var req = app.endpoint.sent[ops().indexOf("suggest")];
            compare(req.engine, "s");
            verify(app.busy);
        }

        function test_hover_delays_trigger() {
            state({});
            drawStroke(300, 300);
            // The pen keeps hovering: mouse moves with no button down.
            for (var i = 0; i < 3; i++) {
                wait(80);
                mouseMove(app.drawing, 600 + 10 * i, 600);
            }
            compare(ops().indexOf("suggest"), -1);
            tryVerify(() => ops().indexOf("suggest") >= 0, 2000);
            compare(app.drawing.lastDevice, "stylet");
        }

        function test_pen_down_cancels() {
            state({});
            drawStroke(300, 300);
            tryVerify(() => app.busy, 2000);
            app.endpoint.sent = [];
            mousePress(app.drawing, 500, 900);
            compare(ops(), ["cancel"]);
            mouseRelease(app.drawing, 500, 900);
        }

        function test_no_suggest_when_auto_off_or_no_key() {
            state({ engineA: false });
            drawStroke(300, 300);
            wait(400);
            compare(ops().indexOf("suggest"), -1);
            verify(!button("Proposer").enabled);
        }

        function test_budget_exhausted() {
            state({ budget: { spentA: 0.499, limitA: 0.5, spentB: 0, limitB: 0.5 } });
            drawStroke(300, 300);
            wait(400);
            compare(ops().indexOf("suggest"), -1);
            compare(button("Auto").value, "non");
        }

        function test_stream_and_accept() {
            state({});
            drawStroke(300, 300);
            tryVerify(() => app.busy, 2000);
            var id = app.endpoint.sent[ops().indexOf("suggest")].id;
            backend({ ev: "add", items: [{ key: "p1", kind: "e", acc: false, h: false, polys: [[100, 100, 400, 100, 400, 400]], closed: [false] }] });
            verify(app.drawing.has("p1"));
            compare(app.stateText, "IA dessine");
            backend({ ev: "done", id: id, engine: "a", cancelled: false, firstMs: 900, totalMs: 1500, elements: 1, cost: 0.0003 });
            state({ pending: true, subject: "maison" });
            verify(!app.busy);
            verify(app.latencyText.indexOf("1er trait") === 0);
            app.endpoint.sent = [];
            mouseClick(button("Accepter"));
            compare(ops(), ["accept"]);
            backend({ ev: "rm", keys: ["p1"] });
            backend({ ev: "add", items: [{ key: "g1", kind: "e", acc: true, polys: [[100, 100, 400, 100]], closed: [false] }] });
            verify(!app.drawing.has("p1"));
            verify(app.drawing.has("g1"));
        }

        function test_hide_ai() {
            state({ pending: true });
            backend({ ev: "add", items: [{ key: "p3", kind: "e", acc: false, polys: [[10, 10, 50, 50]], closed: [false] }] });
            mouseClick(button("Masquer"));
            verify(app.drawing.aiHidden);
            mouseClick(button("Afficher"));
            verify(!app.drawing.aiHidden);
        }

        function test_rail_in_one_column_on_the_right() {
            state({ pending: true });
            var names = ["Fermer", "Accepter", "Rejeter", "Proposer", "Masquer", "Annuler", "Rétablir", "Auto", "Moteur", "Effacer", "Exporter", "Séances", "Doigt"];
            var prevY = 1e9;
            var x0 = -1;
            for (var i = 0; i < names.length; i++) {
                var b = button(names[i]);
                var p = b.mapToItem(app, 0, 0);
                if (x0 < 0)
                    x0 = p.x;
                compare(p.x, x0);
                verify(p.x > 0.85 * app.width);
                verify(p.y < prevY, names[i] + " above the previous one");
                verify(prevY === 1e9 || prevY - p.y < 150);
                prevY = p.y;
            }
            var close = button("Fermer").mapToItem(app, 0, 0);
            verify(close.y > app.height - 150);
        }

        function test_engine_cycle() {
            state({ engineA: true, engineB: true });
            compare(button("Moteur").value, "Sonnet");
            mouseClick(button("Moteur"));
            compare(button("Moteur").value, "Haiku");
            mouseClick(button("Moteur"));
            compare(button("Moteur").value, "Image");
            mouseClick(button("Moteur"));
            compare(button("Moteur").value, "Sonnet");
            state({ engineA: true, engineB: false });
            verify(!button("Moteur").enabled || button("Moteur").value !== "Image");
        }

        function fingerStroke(x0, y0, x1, y1) {
            var t = touchEvent(app.drawing);
            t.press(0, app.drawing, x0, y0).commit();
            t.move(0, app.drawing, (x0 + x1) / 2, (y0 + y1) / 2 + 5).commit();
            t.move(0, app.drawing, x1, y1).commit();
            t.release(0, app.drawing, x1, y1).commit();
        }

        function test_finger_draws() {
            state({});
            fingerStroke(200, 900, 700, 920);
            compare(ops(), ["cancel", "stroke"]);
            compare(app.endpoint.sent[1].pts.slice(0, 2), [200, 900]);
            compare(app.drawing.lastDevice, "doigt");
            compare(app.drawing.count(), 1);
        }

        function test_far_jump_inside_a_stroke_is_dropped() {
            state({});
            mousePress(app.drawing, 300, 300);
            mouseMove(app.drawing, 310, 305, -1, Qt.LeftButton);
            mouseMove(app.drawing, 900, 1500, -1, Qt.LeftButton);
            mouseMove(app.drawing, 320, 310, -1, Qt.LeftButton);
            mouseRelease(app.drawing, 320, 310);
            var st = app.endpoint.sent[ops().indexOf("stroke")];
            compare(st.pts, [300, 300, 310, 305, 320, 310]);
        }

        function test_palm_near_pen_does_not_draw() {
            state({});
            drawStroke(300, 300);
            app.endpoint.sent = [];
            fingerStroke(200, 900, 700, 920);
            compare(ops(), []);
        }

        function test_finger_swipe_accepts() {
            mouseClick(button("Doigt"));
            compare(button("Doigt").value, "gestes");
            state({ pending: true });
            app.endpoint.sent = [];
            var t = touchEvent(app.drawing);
            t.press(0, app.drawing, 200, 900).commit();
            t.move(0, app.drawing, 400, 910).commit();
            t.move(0, app.drawing, 700, 920).commit();
            t.release(0, app.drawing, 700, 920).commit();
            compare(ops(), ["accept"]);
            // In gesture mode fingers do not draw.
            compare(app.drawing.count(), 0);
            mouseClick(button("Doigt"));
            compare(button("Doigt").value, "dessine");
        }

        function test_bottom_swipe_closes() {
            var t = touchEvent(app);
            t.press(0, app, 600, 1860).commit();
            t.move(0, app, 600, 1600).commit();
            t.move(0, app, 600, 1300).commit();
            t.release(0, app, 600, 1300).commit();
            compare(closes, 1);
        }

        function test_sessions_picker() {
            state({});
            mouseClick(button("Séances"));
            verify(ops().indexOf("sessions") >= 0);
            verify(app.pickerOpen);
            backend({ ev: "sessions", current: "s1", items: [
                { id: "s1", updated: 1764800000000, strokes: 4, subject: "maison", thumb: "/nonexistent/thumb.png", bytes: 2000 },
                { id: "s2", updated: 1764700000000, strokes: 9, subject: "", thumb: "/nonexistent/thumb.png", bytes: 3000 }
            ] });
            compare(app.sessionPicker.selected, "s1");
            waitForRendering(app.sessionPicker);
            app.endpoint.sent = [];
            mouseClick(button("Supprimer"));
            compare(ops(), []);
            mouseClick(button("Confirmer"));
            compare(ops(), ["delete"]);
            app.endpoint.sent = [];
            app.sessionPicker.selected = "s2";
            mouseClick(button("Ouvrir"));
            compare(app.endpoint.sent[0], { op: "load", session: "s2" });
            verify(!app.pickerOpen);
        }

        function test_picker_taps_do_not_reach_main_rail() {
            state({ pending: true });
            mouseClick(button("Séances"));
            backend({ ev: "sessions", current: "s1", items: [] });
            app.endpoint.sent = [];
            // Retour sits exactly over Accepter, Page › over Rejeter.
            mouseClick(button("Page ›"));
            mouseClick(button("Retour"));
            compare(ops(), []);
            verify(!app.pickerOpen);
        }

        function test_connected_without_ready() {
            loader.source = "";
            loader.setSource("../ui/main.qml", { settingsFile: "/tmp/esquisse-test-ui.ini" });
            app = loader.item;
            verify(!app.connected);
            backend({ ev: "reset" });
            verify(app.connected);
        }

        function test_long_ai_line_is_cut_into_small_chunks() {
            backend({ ev: "add", items: [{ key: "p9", kind: "e", acc: false, polys: [[0, 0, 1204, 1872]], closed: [false] }] });
            var chunks = app.drawing.items["p9"];
            verify(chunks.length >= 8);
            for (var i = 0; i < chunks.length; i++)
                verify(chunks[i].width <= 260 && chunks[i].height <= 260, "chunk " + chunks[i].width + "x" + chunks[i].height);
        }

        function test_undo_rearms() {
            state({});
            drawStroke(300, 300);
            tryVerify(() => app.busy, 2000);
            backend({ ev: "done", id: app.reqId, engine: "a", cancelled: false, firstMs: 1, totalMs: 2, elements: 0, cost: 0 });
            app.endpoint.sent = [];
            mouseClick(button("Annuler"));
            compare(ops(), ["undo"]);
            backend({ ev: "rm", keys: [Object.keys(app.drawing.items)[0]] });
            compare(app.drawing.count(), 0);
            state({ pending: false });
            tryVerify(() => ops().indexOf("suggest") >= 0, 3000);
        }

        function test_undo_restoring_a_proposal_does_not_ask_again() {
            state({ pending: false });
            app.endpoint.sent = [];
            mouseClick(button("Annuler"));
            state({ pending: true });
            wait(1800);
            compare(ops(), ["undo"]);
        }

        function test_screenshots() {
            state({ pending: true, subject: "maison avec toit" });
            drawStroke(300, 600);
            drawStroke(300, 900);
            backend({ ev: "add", items: [
                { key: "g1", kind: "e", acc: true, polys: [[600, 1100, 900, 1100, 900, 1400, 600, 1400]], closed: [true] },
                { key: "p1", kind: "e", acc: false, polys: [[600, 1100, 750, 950, 900, 1100]], closed: [false] },
                { key: "p2", kind: "e", acc: false, h: true, polys: [[620, 1380, 680, 1320], [640, 1390, 700, 1330]], closed: [false, false] }
            ] });
            tryVerify(() => app.busy, 2000);
            backend({ ev: "done", id: app.reqId, engine: "a", cancelled: false, firstMs: 900, totalMs: 1500, elements: 2, cost: 0.0003 });
            compare(app.drawing.count(), 5);
            wait(300);
            waitForRendering(app);
            var dir = Qt.resolvedUrl("../build/screens/").toString().replace("file://", "");
            grabImage(app).save(dir + "main.png");
            mouseClick(button("Séances"));
            backend({ ev: "sessions", current: "s1", items: [
                { id: "s1", updated: 1764800000000, strokes: 4, subject: "maison", thumb: "/nonexistent/thumb.png", bytes: 2000 }
            ] });
            waitForRendering(app);
            grabImage(app).save(dir + "picker.png");
        }
    }
}
