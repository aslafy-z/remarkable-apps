pragma ComponentBehavior: Bound
import QtQuick 2.15

// Full-screen choice among many entries, without a keyboard: pages of large
// cells and a letter bar that jumps to the entries starting with a letter.
// It also serves as the menu of a row, whose entries are few.
//
// An entry is { label, sub, pinned, current }. Pinned entries come first and
// stay out of the letter bar; current marks the active choice.
Rectangle {
    id: picker

    // Layout scale, see main.qml.
    property real s: 1
    property string title: ""
    property var items: []
    property bool busy: false
    property string error: ""
    property int page: 0

    readonly property int margin: Math.round(40 * s)
    readonly property int gap: Math.round(16 * s)
    readonly property int cellHeight: Math.round(116 * s)
    readonly property int columns: 2
    readonly property int perPage: Math.max(columns, Math.floor(grid.height / cellHeight) * columns)
    readonly property int pageCount: Math.max(1, Math.ceil(items.length / perPage))
    readonly property bool hasLetters: items.length > perPage
    readonly property string alphabet: "ABCDEFGHIJKLMNOPQRSTUVWXYZ"

    // Index of the entry chosen in items.
    signal picked(int index)
    signal cancelled

    color: "white"

    onItemsChanged: page = 0

    // Moves by one page, forward when direction is positive.
    function turn(direction) {
        page = Math.max(0, Math.min(pageCount - 1, page + (direction > 0 ? 1 : -1)));
    }

    // Index of the first entry starting with a letter, or -1.
    function firstWith(letter) {
        for (let i = 0; i < items.length; i++) {
            if (!items[i].pinned && items[i].label.charAt(0).toUpperCase() === letter)
                return i;
        }
        return -1;
    }

    // Swallows taps aimed at the view underneath.
    MouseArea {
        anchors.fill: parent
    }

    Item {
        id: pane
        anchors.left: parent.left
        anchors.right: rail.left
        height: parent.height

        Item {
            id: header
            width: parent.width
            height: Math.round(110 * picker.s)

            Text {
                x: picker.margin
                width: parent.width - 2 * picker.margin
                anchors.verticalCenter: parent.verticalCenter
                text: picker.title
                elide: Text.ElideRight
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(44 * picker.s)
            }

            Rectangle {
                anchors.bottom: parent.bottom
                width: parent.width
                height: Math.max(1, Math.round(2 * picker.s))
                color: "black"
            }
        }

        Item {
            id: grid
            anchors.top: header.bottom
            anchors.topMargin: Math.round(20 * picker.s)
            anchors.bottom: letters.top
            anchors.bottomMargin: Math.round(12 * picker.s)
            x: picker.margin
            width: parent.width - 2 * picker.margin

            Grid {
                columns: picker.columns
                columnSpacing: picker.gap

                Repeater {
                    model: picker.perPage

                    Item {
                        id: cell
                        required property int index
                        readonly property int itemIndex: picker.page * picker.perPage + index
                        readonly property var entry: itemIndex < picker.items.length ? picker.items[itemIndex] : null

                        objectName: "pick" + index
                        width: Math.floor((grid.width - picker.gap) / picker.columns)
                        height: picker.cellHeight
                        visible: entry !== null

                        Rectangle {
                            id: face
                            readonly property bool inverted: cellArea.armed || (cell.entry !== null && cell.entry.current === true)

                            anchors.fill: parent
                            anchors.topMargin: Math.round(8 * picker.s)
                            anchors.bottomMargin: Math.round(8 * picker.s)
                            radius: Math.round(24 * picker.s)
                            color: inverted ? "black" : "white"
                            border.color: "black"
                            border.width: Math.max(1, Math.round(2 * picker.s))

                            Column {
                                x: Math.round(32 * picker.s)
                                width: parent.width - 2 * x
                                anchors.verticalCenter: parent.verticalCenter

                                Text {
                                    objectName: "pickLabel"
                                    width: parent.width
                                    text: cell.entry ? cell.entry.label : ""
                                    color: face.inverted ? "white" : "black"
                                    elide: Text.ElideMiddle
                                    textFormat: Text.PlainText
                                    font.family: "Noto Sans"
                                    font.bold: true
                                    font.pixelSize: Math.round(30 * picker.s)
                                }

                                Text {
                                    width: parent.width
                                    visible: text !== ""
                                    text: cell.entry && cell.entry.sub ? cell.entry.sub : ""
                                    color: face.inverted ? "white" : "black"
                                    elide: Text.ElideRight
                                    textFormat: Text.PlainText
                                    font.family: "Noto Sans"
                                    font.pixelSize: Math.round(22 * picker.s)
                                }
                            }

                            TapArea {
                                id: cellArea
                                anchors.fill: parent
                                slop: Math.round(40 * picker.s)
                                onTapped: picker.picked(cell.itemIndex)
                            }
                        }
                    }
                }
            }

            Text {
                objectName: "pickerStatus"
                anchors.centerIn: parent
                width: parent.width
                horizontalAlignment: Text.AlignHCenter
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
                visible: text !== ""
                text: {
                    if (picker.error !== "")
                        return picker.error;
                    if (picker.items.length > 0)
                        return "";
                    return picker.busy ? "Loading…" : "Nothing to choose from.";
                }
                font.family: "Noto Sans"
                font.pixelSize: Math.round(36 * picker.s)
            }
        }

        Grid {
            id: letters
            anchors.bottom: parent.bottom
            anchors.bottomMargin: Math.round(40 * picker.s)
            x: picker.margin
            width: parent.width - 2 * picker.margin
            height: visible ? implicitHeight : 0
            visible: picker.hasLetters
            columns: 13
            spacing: Math.round(8 * picker.s)

            Repeater {
                model: picker.hasLetters ? 26 : 0

                KButton {
                    required property int index
                    readonly property string letter: picker.alphabet.charAt(index)
                    readonly property int target: picker.firstWith(letter)

                    objectName: "letter" + letter
                    s: picker.s
                    width: Math.floor((letters.width - 12 * letters.spacing) / 13)
                    height: Math.round(84 * picker.s)
                    text: letter
                    enabled: target >= 0
                    onClicked: picker.page = Math.floor(target / picker.perPage)
                }
            }
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: picker.s

        Text {
            width: Math.round(168 * picker.s)
            horizontalAlignment: Text.AlignHCenter
            visible: picker.pageCount > 1
            text: (picker.page + 1) + " / " + picker.pageCount
            font.family: "Noto Sans"
            font.pixelSize: Math.round(24 * picker.s)
        }

        RailButton {
            objectName: "pickerPrevious"
            s: picker.s
            textSize: 44
            text: "↑"
            enabled: picker.page > 0
            onClicked: picker.turn(-1)
        }

        RailButton {
            objectName: "pickerNext"
            s: picker.s
            textSize: 44
            text: "↓"
            enabled: picker.page + 1 < picker.pageCount
            onClicked: picker.turn(1)
        }

        RailButton {
            objectName: "pickerCancel"
            s: picker.s
            text: "Cancel"
            onClicked: picker.cancelled()
        }
    }
}
