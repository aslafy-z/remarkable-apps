import QtQuick 2.15

// A cover or artist picture. The backend downloads the Spotify image and
// renders a grayscale, dithered PNG at exactly this size (round for
// artists); until it is there a gray square with a glyph stands in.
Item {
    id: cover

    // The image store of main.qml: want(url, w, h, round), paths.
    property var store: null
    property string url: ""
    property bool round: false
    property string glyph: "note"
    // Black tile with a white glyph, as Spotify draws Liked Songs.
    property bool tile: false

    readonly property int w: Math.round(width)
    readonly property int h: Math.round(height)
    readonly property string key: url !== "" && w >= 16 && h >= 16 ? url + "@" + w + "x" + h + (round ? "r" : "") : ""
    readonly property string path: store && key !== "" ? (store.paths[key] || "") : ""

    function ask() {
        if (store && key !== "")
            store.want(url, w, h, round);
    }

    onKeyChanged: ask()
    Component.onCompleted: ask()

    Rectangle {
        anchors.fill: parent
        visible: cover.path === ""
        color: cover.tile ? "black" : "#e2e2e2"
        radius: cover.round ? width / 2 : Math.round(4 * cover.width / 100)

        Icon {
            anchors.centerIn: parent
            width: Math.round(parent.width * 0.4)
            height: width
            name: cover.tile ? "heart" : cover.glyph
            filled: cover.tile
            color: cover.tile ? "white" : "#808080"
        }
    }

    Image {
        objectName: "coverImage"
        anchors.fill: parent
        visible: cover.path !== ""
        source: cover.path !== "" ? "file://" + cover.path : ""
        smooth: false
        asynchronous: false
        fillMode: Image.Stretch
    }
}
