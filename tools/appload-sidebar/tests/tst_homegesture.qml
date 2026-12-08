import QtQuick 2.5
import QtTest 1.2

Item {
    id: root
    width: 1404
    height: 1872
    property bool fullscreen: true
    property int closes: 0
    property int swipes: 0
    property int appPresses: 0
    property int appReleases: 0

    // Stands in for FBController: accepts every touch point.
    MultiPointTouchArea {
        anchors.fill: parent
        maximumTouchPoints: 5
        onPressed: (points) => root.appPresses += points.length
        onReleased: (points) => root.appReleases += points.length
    }

    Loader {
        id: appLoadHomeGesture
        anchors.fill: parent
        z: 1000
        active: root.fullscreen
        source: Qt.resolvedUrl("../HomeGesture.qml")
    }

    Connections {
        target: appLoadHomeGesture.item
        function onFourFingerTap() { root.closes++; }
        function onTopSwipe() { root.swipes++; }
    }

    TestCase {
        name: "HomeGesture"
        when: windowShown

        function init() {
            root.closes = 0; root.swipes = 0; root.appPresses = 0; root.appReleases = 0;
            verify(appLoadHomeGesture.item !== null, "detector loaded");
        }

        // Fingers land one after the other, then lift one after the other.
        function tap(n, ys) {
            var t = touchEvent(root);
            for (var i = 0; i < n; i++) {
                for (var k = 0; k < i; k++) {
                    t.stationary(k);
                }
                t.press(i, root, 200 + 150 * i, ys ? ys[i] : 900).commit();
            }
            for (var j = 0; j < n; j++) {
                for (var m = j + 1; m < n; m++) {
                    t.stationary(m);
                }
                t.release(j, root, 200 + 150 * j, ys ? ys[j] : 900).commit();
            }
        }

        function test_fourFingerTapCloses() {
            tap(4);
            compare(root.closes, 1);
            compare(root.swipes, 0);
            compare(root.appPresses, 4);
            compare(root.appReleases, 4);
        }
        function test_fourFingersSimultaneous() {
            var t = touchEvent(root);
            t.press(0, root, 200, 900).press(1, root, 400, 900).press(2, root, 600, 900).press(3, root, 800, 900).commit();
            compare(root.closes, 0);
            t.release(0, root, 200, 900).release(1, root, 400, 900).release(2, root, 600, 900).release(3, root, 800, 900).commit();
            compare(root.closes, 1);
        }
        function test_fiveFingerTapDoesNotClose() {
            tap(5);
            compare(root.closes, 0);
            compare(root.swipes, 0);
            compare(root.appPresses, 5);
        }
        function test_threeFingerTapDoesNotClose() {
            tap(3);
            compare(root.closes, 0);
        }
        function test_fourFingersOneNearTop() {
            tap(4, [20, 900, 900, 900]);
            compare(root.closes, 1);
            compare(root.swipes, 0);
        }
        function test_longTopSwipeThenTopTap() {
            var t = touchEvent(root);
            t.press(0, root, 700, 20).commit();
            t.move(0, root, 700, 400).commit();
            t.move(0, root, 700, 936).commit();
            t.release(0, root, 700, 936).commit();
            compare(root.swipes, 1);
            compare(root.closes, 0);
            compare(root.appPresses, 1);
            t = touchEvent(root);
            t.press(0, root, 700, 20).commit();
            t.release(0, root, 700, 20).commit();
            compare(root.swipes, 1);
        }
        function test_shortTopSwipe() {
            var t = touchEvent(root);
            t.press(0, root, 700, 20).commit();
            t.move(0, root, 700, 250).commit();
            t.release(0, root, 700, 250).commit();
            compare(root.swipes, 1);
        }
        function test_swipeFromMiddleIgnored() {
            var t = touchEvent(root);
            t.press(0, root, 700, 500).commit();
            t.move(0, root, 700, 1200).commit();
            t.release(0, root, 700, 1200).commit();
            compare(root.swipes, 0);
            compare(root.closes, 0);
        }
        function test_inactiveWhenNotFullscreen() {
            root.fullscreen = false;
            tap(4);
            compare(root.closes, 0);
            root.fullscreen = true;
        }
    }
}
