import QtQuick 2.15
import QtTest 1.2
import "../ui/Guard.js" as Guard
import "../ui" as App

// EdgeClose.qml fires on a swipe up from the bottom edge and leaves the
// controls underneath alone.
Item {
    id: scene
    width: 600
    height: 800

    property int closes: 0
    property int clicks: 0

    // Stands for a button of the bottom bar.
    MouseArea {
        x: 0
        y: 700
        width: 600
        height: 100
        onClicked: scene.clicks++
    }

    App.EdgeClose {
        anchors.fill: parent
        onSwipedUp: scene.closes++
    }

    TestCase {
        name: "EdgeClose"
        when: windowShown

        function init() {
            Guard.reset();
            scene.closes = 0;
            scene.clicks = 0;
        }

        function drag(x, y, dx, dy) {
            mousePress(scene, x, y);
            mouseMove(scene, x + dx / 3, y + dy / 3);
            mouseMove(scene, x + 2 * dx / 3, y + 2 * dy / 3);
            mouseMove(scene, x + dx, y + dy);
            mouseRelease(scene, x + dx, y + dy);
        }

        function test_swipe_up_from_the_bottom_edge_closes() {
            drag(300, 780, 20, -400);
            compare(scene.closes, 1);
            compare(scene.clicks, 0);
        }

        function test_a_tap_on_the_bottom_bar_still_clicks() {
            mouseClick(scene, 300, 760);
            compare(scene.clicks, 1);
            compare(scene.closes, 0);
        }

        function test_a_swipe_up_that_starts_higher_does_nothing() {
            drag(300, 500, 0, -400);
            compare(scene.closes, 0);
        }

        function test_a_short_swipe_from_the_edge_does_nothing() {
            drag(300, 780, 0, -150);
            compare(scene.closes, 0);
        }

        function test_a_sideways_swipe_along_the_edge_does_nothing() {
            drag(100, 780, 400, -20);
            compare(scene.closes, 0);
        }
    }
}
