import QtQuick 2.15
import QtTest 1.2

// Ledger variant (staged by scripts/test-frontend.sh): the real Main.qml against its companion on port 18378.
Item {
    id: scene
    width: 1404
    height: 1872

    readonly property string mainUrl: Qt.resolvedUrl("../build/stage-ledger/ui/Main.qml")
    readonly property string base: "http://127.0.0.1:18378"

    Loader { id: loader; anchors.fill: parent }
    Loader { id: second; anchors.fill: parent; visible: false }
    Component.onCompleted: loader.setSource(mainUrl, { base: base })

    SignalSpy { id: closed; target: loader.item; signalName: "close" }

    AppCase {
        name: "Ledger"
        scene: scene
        loader: loader
        second: second
        mainUrl: scene.mainUrl
        base: scene.base
        closed: closed
    }
}
