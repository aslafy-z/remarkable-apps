import QtQuick 2.15
import QtTest 1.2
import "../ui"

Item {
    width: 1404
    height: 1872

    Loader {
        id: loader
        anchors.fill: parent
    }

    TestCase {
        name: "App"
        when: windowShown

        property var app: null

        function init() {
            loader.source = "";
            loader.source = "../ui/main.qml";
            app = loader.item;
            app.endpoint.sent = [];
            wait(20);
        }

        function drawStroke() {
            mousePress(app.canvas, 300, 300);
            mouseMove(app.canvas, 400, 400, -1, Qt.LeftButton);
            mouseMove(app.canvas, 500, 350, -1, Qt.LeftButton);
            mouseRelease(app.canvas, 500, 350);
            wait(20);
        }

        function test_describe_empty_canvas() {
            app.describe();
            compare(app.endpoint.sent.length, 0);
            compare(app.panel.kind, "info");
            compare(app.panel.text, "Dessine quelque chose d'abord.");
        }

        function test_describe_sends_path() {
            drawStroke();
            app.describe();
            compare(app.endpoint.sent.length, 1);
            var req = app.endpoint.sent[0];
            compare(req.op, "describe");
            compare(req.strokes.length, 1);
            compare(req.strokes[0].slice(0, 2), [300, 300]);
            verify(req.strokes[0].length >= 4);
            compare(req.width, Math.round(app.canvas.width));
            compare(app.panel.kind, "busy");
        }

        function test_busy_blocks_second_request() {
            drawStroke();
            app.describe();
            app.describe();
            wait(200);
            compare(app.endpoint.sent.length, 1);
            verify(app.busy);
        }

        function test_described_shows_text() {
            drawStroke();
            app.describe();
            app.endpoint.messageReceived(1, JSON.stringify({ ev: "described", text: "Un chat.", ms: 4200 }));
            verify(!app.busy);
            compare(app.panel.kind, "text");
            verify(app.panel.text.indexOf("Un chat.") === 0);
            verify(app.panel.text.indexOf("4 s") > 0);
            compare(app.panel.textFormat, Text.MarkdownText);
        }

        function test_error_reenables() {
            drawStroke();
            app.describe();
            app.endpoint.messageReceived(1, JSON.stringify({ ev: "error", message: "Pas de réseau." }));
            verify(!app.busy);
            compare(app.panel.kind, "error");
            app.describe();
            compare(app.endpoint.sent.length, 2);
        }

        function test_unsolicited_answer_ignored() {
            app.endpoint.messageReceived(1, JSON.stringify({ ev: "error", message: "Pas de réseau." }));
            compare(app.panel.kind, "");
            app.endpoint.messageReceived(1, JSON.stringify({ ev: "described", text: "Vieux.", ms: 1000 }));
            compare(app.panel.kind, "");
        }

        function test_huge_drawing_is_thinned_to_fit() {
            var pts = [];
            for (var i = 0; i < 40000; i++)
                pts.push({ x: 100 + (i % 1000), y: 100 + Math.floor(i / 1000) * 10 });
            app.canvas.strokes = [pts];
            app.describe();
            compare(app.endpoint.sent.length, 1);
            verify(JSON.stringify(app.endpoint.sent[0]).length <= app.maxRequestBytes);
        }

        function test_new_stroke_hides_result() {
            drawStroke();
            app.describe();
            app.endpoint.messageReceived(1, JSON.stringify({ ev: "described", text: "Un chat.", ms: 1000 }));
            drawStroke();
            compare(app.panel.kind, "");
        }
    }
}
