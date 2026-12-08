import QtQuick 2.15

// One line under the header: reading, or why the view could not be read.
Text {
    id: status

    property real s: 1
    property bool busy: false
    property string failure: ""
    property bool hasData: false

    visible: busy || failure !== ""
    text: failure !== "" ? failure : (hasData ? "Actualisation…" : "Lecture…")
    width: parent ? parent.width : 0
    wrapMode: Text.WordWrap
    font.family: "Noto Sans"
    font.bold: failure !== ""
    font.pixelSize: Math.round(24 * s)
}
