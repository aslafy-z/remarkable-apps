import QtQuick 2.15

// One button of the right rail. A disabled button stays in place, dimmed.
// It answers the pen, a finger and the mouse; a drag that starts on it
// does not trigger it.
Rectangle {
    id: button

    property real s: 1
    property string text: ""
    // Optional second line, smaller: the current value of a setting.
    property string value: ""
    property bool active: false

    signal clicked

    width: 168 * s
    height: 92 * s
    radius: 14 * s
    color: active ? "black" : "white"
    border.color: enabled ? "black" : "#b0b0b0"
    border.width: 3 * s

    Column {
        anchors.centerIn: parent
        spacing: 2 * button.s
        Text {
            anchors.horizontalCenter: parent.horizontalCenter
            width: button.width - 10 * button.s
            horizontalAlignment: Text.AlignHCenter
            text: button.text
            font.pixelSize: 28 * button.s
            fontSizeMode: Text.HorizontalFit
            minimumPixelSize: 18 * button.s
            font.bold: true
            color: button.active ? "white" : (button.enabled ? "black" : "#a0a0a0")
        }
        Text {
            anchors.horizontalCenter: parent.horizontalCenter
            visible: button.value !== ""
            text: button.value
            font.pixelSize: 22 * button.s
            color: button.active ? "white" : (button.enabled ? "black" : "#a0a0a0")
        }
    }

    TapHandler {
        acceptedDevices: PointerDevice.AllDevices
        gesturePolicy: TapHandler.DragThreshold
        onTapped: if (button.enabled) button.clicked()
    }
}
