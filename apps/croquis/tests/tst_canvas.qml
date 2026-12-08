import QtQuick 2.15
import QtTest 1.2
import "../ui"

Item {
    width: 600
    height: 600

    DrawingCanvas {
        id: canvas
        anchors.fill: parent
    }

TestCase {
    name: "DrawingCanvas"
    when: windowShown

    function init() {
        canvas.clear();
    }

    function drawStroke() {
        mousePress(canvas, 100, 100);
        mouseMove(canvas, 150, 150, -1, Qt.LeftButton);
        mouseMove(canvas, 200, 120, -1, Qt.LeftButton);
        mouseRelease(canvas, 200, 120);
    }

    function test_empty_initially() {
        verify(canvas.isEmpty());
    }

    function test_stroke_then_undo() {
        drawStroke();
        compare(canvas.strokes.length, 1);
        verify(canvas.strokes[0].length >= 2);
        verify(!canvas.isEmpty());
        canvas.undo();
        compare(canvas.strokes.length, 0);
        verify(canvas.isEmpty());
    }

    function test_clear() {
        drawStroke();
        drawStroke();
        compare(canvas.strokes.length, 2);
        canvas.clear();
        verify(canvas.isEmpty());
    }

    function test_mouse_sets_device() {
        drawStroke();
        compare(canvas.lastDevice, "souris");
    }

    function test_chunks_follow_strokes() {
        drawStroke();
        verify(canvas.chunkCount() >= 1);
        canvas.undo();
        compare(canvas.chunkCount(), 0);
        drawStroke();
        canvas.clear();
        compare(canvas.chunkCount(), 0);
    }

    function test_long_stroke_is_split_in_small_chunks() {
        mousePress(canvas, 20, 300);
        for (var i = 1; i <= 40; i++)
            mouseMove(canvas, 20 + i * 13, 300 + (i % 2) * 6, -1, Qt.LeftButton);
        mouseRelease(canvas, 540, 300);
        verify(canvas.chunkCount() >= 5);
        for (var c = 0; c < canvas.children.length; c++) {
            var item = canvas.children[c];
            if (item.points !== undefined)
                verify(item.width < 200);
        }
    }
}
}
