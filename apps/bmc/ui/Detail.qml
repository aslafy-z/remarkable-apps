import QtQuick 2.15
import "Screens.js" as S

// Detail panel shown under the list: status, title, text, the fields in two
// columns, then the actions in the strip the list uses for its filters.
// Stepping between rows and going back belong to the paging strip below.
Rectangle {
    id: panel
    property real u: 1
    property var sheet: null
    property var extra: []
    property string armed: ""
    // Where the open row sits in the list, as a short caption.
    property string place: ""
    signal run(var action)
    signal shut

    color: "white"

    readonly property real pad: 24 * u
    readonly property real fieldH: 44 * u
    readonly property var fields: sheet ? (sheet.fields || []).concat(extra).filter(function (f) {
        return f[1] !== undefined && f[1] !== null && f[1] !== "";
    }) : []
    readonly property int half: Math.ceil(fields.length / 2)
    readonly property var actions: sheet ? sheet.actions || [] : []
    // Height that shows every field without scrolling.
    readonly property real wanted: head.height + note.height + 12 * u + grid.height + 12 * u + bar.height
    readonly property bool scrollable: fieldView.contentHeight > fieldView.height + 1

    // Numbers, dates, paths, addresses and hashes are set in the mono face.
    function figure(v) { return /^[0-9\/]|^https?:|^[0-9a-f]{16,}$/.test(v); }

    // Moves the fields by one view, less one row kept for context.
    function scroll(delta) {
        var most = Math.max(0, fieldView.contentHeight - fieldView.height);
        fieldView.contentY = Math.max(0, Math.min(most, fieldView.contentY + delta * (fieldView.height - fieldH)));
    }

    onSheetChanged: fieldView.contentY = 0

    component Field: Item {
        id: field
        property var pair: ["", ""]
        readonly property bool mono: panel.figure(String(pair[1]))
        width: parent ? parent.width : 0
        height: Math.max(panel.fieldH, value.implicitHeight + 18 * panel.u)
        Text {
            y: 11 * panel.u
            width: 200 * panel.u
            elide: Text.ElideRight
            text: field.pair[0]
            color: "#555"
            font.family: "Noto Sans"
            font.pixelSize: 17 * panel.u
        }
        Text {
            id: value
            x: field.pair[0] === "" ? 0 : 212 * panel.u
            y: (field.mono ? 10 : 8) * panel.u
            width: parent.width - x
            wrapMode: Text.Wrap
            maximumLineCount: 3
            elide: Text.ElideRight
            text: String(field.pair[1])
            color: "black"
            font.family: field.mono ? "Noto Mono" : "Noto Sans"
            font.pixelSize: (field.mono ? 18 : 20) * panel.u
        }
        Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: "#bbb" }
    }

    // Swipe right to go back, up or down to page through the fields. Taps
    // on the empty parts of the panel stop here.
    Touch {
        anchors.fill: parent
        unit: panel.u
        onSwiped: (direction) => {
            if (direction === "right") panel.shut();
            else if (direction === "up") panel.scroll(1);
            else if (direction === "down") panel.scroll(-1);
        }
    }

    Item {
        id: head
        width: parent.width
        height: 58 * u + title.height
        Rectangle { width: parent.width; height: 4 * panel.u; color: "black" }
        Text {
            id: where
            x: panel.pad
            y: 20 * panel.u
            text: panel.place.toUpperCase()
            color: "#444"
            font.family: "Noto Mono"
            font.pixelSize: 15 * panel.u
            font.letterSpacing: 2 * panel.u
        }
        Tag {
            unit: panel.u
            anchors.left: where.right
            anchors.leftMargin: where.text !== "" ? 18 * panel.u : 0
            anchors.verticalCenter: where.verticalCenter
            width: Math.min(implicitWidth, parent.width - x - panel.pad)
            label: panel.sheet && panel.sheet.chip ? panel.sheet.chip : ""
            loud: S.isAlarming(label)
        }
        Text {
            id: title
            x: panel.pad
            y: 52 * panel.u
            width: parent.width - 2 * panel.pad
            wrapMode: Text.Wrap
            maximumLineCount: 2
            elide: Text.ElideRight
            text: panel.sheet ? panel.sheet.title || "" : ""
            color: "black"
            font.family: "Noto Serif"
            font.bold: true
            font.pixelSize: 28 * panel.u
        }
    }

    Text {
        id: note
        x: panel.pad
        anchors.top: head.bottom
        width: parent.width - 2 * panel.pad
        height: visible ? implicitHeight + 8 * u : 0
        verticalAlignment: Text.AlignBottom
        visible: text !== ""
        wrapMode: Text.WordWrap
        maximumLineCount: 3
        elide: Text.ElideRight
        text: panel.sheet && panel.sheet.text ? panel.sheet.text : ""
        color: "#222"
        font.family: "Noto Serif"
        font.pixelSize: 21 * u
        lineHeight: 1.1
    }
    Rectangle { id: rule; x: panel.pad; anchors.top: note.bottom; anchors.topMargin: 10 * u; width: parent.width - 2 * panel.pad; height: 2 * u; color: "black" }

    // Moved by scroll() only, so that drags stay free for the swipes.
    Flickable {
        id: fieldView
        anchors.top: rule.bottom
        // Whole rows only, so that the edge does not cut a field in half.
        height: Math.max(0, Math.floor((bar.y - rule.y - rule.height) / panel.fieldH)) * panel.fieldH
        x: panel.pad
        width: parent.width - 2 * panel.pad
        clip: true
        interactive: false
        contentHeight: grid.height
        Item {
            id: grid
            width: fieldView.width
            height: Math.max(first.height, second.height)
            Column {
                id: first
                width: (grid.width - 36 * panel.u) / 2
                Repeater {
                    model: panel.fields.slice(0, panel.half)
                    Field { pair: modelData }
                }
            }
            Column {
                id: second
                x: first.width + 36 * panel.u
                width: first.width
                Repeater {
                    model: panel.fields.slice(panel.half)
                    Field { pair: modelData }
                }
            }
        }
    }

    Item {
        id: bar
        anchors.bottom: parent.bottom
        width: parent.width
        height: 84 * u
        Rectangle { width: parent.width; height: 2 * panel.u; color: "black" }
        Row {
            anchors.right: parent.right
            anchors.rightMargin: panel.pad
            anchors.verticalCenter: parent.verticalCenter
            spacing: 10 * panel.u
            Repeater {
                model: panel.actions
                Btn {
                    unit: panel.u
                    size: 20
                    height: 60 * panel.u
                    label: panel.armed === modelData.label ? "Tap again: " + modelData.label : modelData.label
                    active: panel.armed === modelData.label
                    onTapped: panel.run(modelData)
                }
            }
        }
        Text {
            x: panel.pad
            anchors.verticalCenter: parent.verticalCenter
            visible: panel.actions.length === 0
            text: "No action on this row."
            color: "#555"
            font.family: "Noto Sans"
            font.pixelSize: 20 * panel.u
        }
    }
}
