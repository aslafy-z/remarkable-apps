import QtQuick 2.15

// Flat button. TapHandler accepts finger, stylus and mouse alike.
Rectangle {
    id: btn
    property alias label: caption.text
    property real u: 1
    property bool dark: false
    signal clicked

    height: 104 * u
    radius: 10 * u
    color: dark ? "black" : "white"
    border.color: "black"
    border.width: 3 * u

    Text {
        id: caption
        anchors.centerIn: parent
        width: parent.width - 16 * btn.u
        horizontalAlignment: Text.AlignHCenter
        wrapMode: Text.WordWrap
        font.family: "Noto Sans"
        font.pixelSize: 30 * btn.u
        font.bold: true
        color: btn.dark ? "white" : "black"
    }

    TapHandler {
        acceptedDevices: PointerDevice.AllDevices
        onTapped: btn.clicked()
    }
}
