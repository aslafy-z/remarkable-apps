import QtQuick 2.15

// Top bar of a page: Back at the top left as in Spotify, a title, and
// up to two icons on the right.
Item {
    id: header

    property real s: 1
    property string title: ""
    property bool back: true
    property string icon1: ""
    property string icon2: ""
    // Large page title (Accueil, Bibliothèque) instead of a bar title.
    property bool big: false

    signal backClicked
    signal icon1Clicked
    signal icon2Clicked

    height: Math.round((big ? 136 : 112) * s)

    IconButton {
        id: backButton
        objectName: "headerBack"
        visible: header.back
        s: header.s
        icon: "back"
        anchors.left: parent.left
        anchors.leftMargin: Math.round(16 * header.s)
        anchors.verticalCenter: parent.verticalCenter
        onClicked: header.backClicked()
    }

    Text {
        anchors.left: header.back ? backButton.right : parent.left
        anchors.leftMargin: Math.round((header.back ? 12 : 40) * header.s)
        anchors.right: icons.left
        anchors.verticalCenter: parent.verticalCenter
        text: header.title
        elide: Text.ElideRight
        textFormat: Text.PlainText
        font.family: "Noto Sans"
        font.bold: true
        font.pixelSize: Math.round((header.big ? 56 : 36) * header.s)
    }

    Row {
        id: icons
        anchors.right: parent.right
        anchors.rightMargin: Math.round(20 * header.s)
        anchors.verticalCenter: parent.verticalCenter
        spacing: Math.round(8 * header.s)

        IconButton {
            objectName: "headerIcon1"
            visible: header.icon1 !== ""
            s: header.s
            icon: header.icon1
            onClicked: header.icon1Clicked()
        }
        IconButton {
            objectName: "headerIcon2"
            visible: header.icon2 !== ""
            s: header.s
            icon: header.icon2
            onClicked: header.icon2Clicked()
        }
    }
}
