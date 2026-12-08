import QtQuick 2.15
import QtTest 1.2
import "../ui/Guard.js" as Guard
import "../ui" as App

// Touch.qml tells taps from swipes.
Item {
    width: 600
    height: 400

    App.Touch {
        id: touch
        anchors.fill: parent
        property int taps: 0
        property var swipes: []
        onTapped: taps++
        onSwiped: (direction) => { swipes = swipes.concat([direction]); }
    }

    TestCase {
        name: "Touch"
        when: windowShown

        function init() {
            Guard.reset();
            touch.taps = 0;
            touch.swipes = [];
        }

        function drag(x, y, dx, dy) {
            mousePress(touch, x, y);
            mouseMove(touch, x + dx / 2, y + dy / 2);
            mouseMove(touch, x + dx, y + dy);
            mouseRelease(touch, x + dx, y + dy);
        }

        function test_tap() {
            mouseClick(touch, 100, 100);
            compare(touch.taps, 1);
            compare(touch.swipes.length, 0);
        }

        // One finger tap delivered twice (as the tablet does when the item
        // under the finger is rebuilt) counts once; a later tap counts.
        function test_a_doubled_tap_counts_once() {
            mouseClick(touch, 100, 100);
            mouseClick(touch, 100, 100);
            compare(touch.taps, 1);
            wait(Guard.WINDOW_MS + 50);
            mouseClick(touch, 100, 100);
            compare(touch.taps, 2);
        }

        function test_swipes_data() {
            return [
                { tag: "left", dx: -200, dy: 20, want: "left" },
                { tag: "right", dx: 200, dy: -30, want: "right" },
                { tag: "up", dx: 10, dy: -180, want: "up" },
                { tag: "down", dx: -20, dy: 180, want: "down" }
            ];
        }

        function test_swipes(data) {
            drag(300, 200, data.dx, data.dy);
            compare(touch.swipes, [data.want]);
            compare(touch.taps, 0);
        }

        function test_a_swipe_that_leaves_the_surface_still_counts() {
            drag(500, 200, 300, 0);
            compare(touch.swipes, ["right"]);
        }

        function test_a_short_wander_is_neither() {
            drag(300, 200, 80, 60);
            compare(touch.taps, 0);
            compare(touch.swipes.length, 0);
        }

        function test_a_diagonal_is_neither() {
            drag(300, 200, 180, 170);
            compare(touch.taps, 0);
            compare(touch.swipes.length, 0);
        }
    }
}
