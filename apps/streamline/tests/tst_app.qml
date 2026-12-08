import QtQuick 2.15
import QtTest 1.2

// Streamline default: the real Main.qml against its companion on port 18377.
Item {
    id: scene
    width: 1404
    height: 1872

    readonly property string mainUrl: Qt.resolvedUrl("../ui/Main.qml")
    readonly property string base: "http://127.0.0.1:18377"

    Loader { id: loader; anchors.fill: parent }
    Loader { id: second; anchors.fill: parent; visible: false }
    Component.onCompleted: loader.setSource(mainUrl, { base: base })

    SignalSpy { id: closed; target: loader.item; signalName: "close" }

    AppCase {
        name: "App"
        scene: scene
        loader: loader
        second: second
        mainUrl: scene.mainUrl
        base: scene.base
        closed: closed
    }
}
