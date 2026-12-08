import QtQuick 2.15
import "Look.js" as L

// Detail panel under the list: status, title, text, the fields in two
// columns (one when a QR code takes the right side), then the actions.
// Stepping between rows and going back belong to the paging strip below.
Rectangle {
    id: panel
    property real u: 1
    property var sheet: null
    property var extra: []
    property string armed: ""
    property string place: ""
    // Address the "pair" QR code stands for.
    property string pairUrl: ""
    signal run(var action)
    signal shut

    color: "white"

    readonly property real pad: 24 * u
    readonly property real fieldH: 48 * u
    readonly property var fields: sheet ? (sheet.fields || []).concat(extra).filter(function (f) {
        return f[1] !== undefined && f[1] !== null && f[1] !== "";
    }) : []
    readonly property string qrText: !sheet || !sheet.qr ? "" : sheet.qr === "pair" ? pairUrl : sheet.qr
    readonly property bool coded: sheet !== null && !!sheet.qr
    readonly property real qrSide: (sheet && sheet.qr === "pair" ? 470 : 300) * u
    readonly property int half: coded ? fields.length : Math.ceil(fields.length / 2)
    readonly property var actions: sheet ? sheet.actions || [] : []
    readonly property real wanted: head.height + (note.visible ? note.height + 8 * u : 0) + 12 * u
                                   + Math.max(coded ? qrSide + 70 * u : 0, Math.min(grid.height, 8 * fieldH)) + 12 * u + bar.height
    readonly property bool scrollable: fieldView.contentHeight > fieldView.height + 1

    function figure(v) { return /^[0-9#\/]|^https?:|^[0-9a-f]{10,}$/.test(v); }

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
        height: Math.max(panel.fieldH, Math.ceil((value.implicitHeight + 18 * panel.u) / panel.fieldH) * panel.fieldH)
        Text {
            textFormat: Text.PlainText
            y: 11 * panel.u
            width: 190 * panel.u
            elide: Text.ElideRight
            text: field.pair[0]
            color: "#555"
            font.family: "Noto Sans"
            font.pixelSize: 17 * panel.u
        }
        Text {
            textFormat: Text.PlainText
            id: value
            x: field.pair[0] === "" ? 0 : 200 * panel.u
            y: (field.mono ? 10 : 8) * panel.u
            width: parent.width - x
            wrapMode: Text.Wrap
            maximumLineCount: 4
            elide: Text.ElideRight
            text: String(field.pair[1])
            color: "black"
            font.family: field.mono ? "Noto Mono" : "Noto Sans"
            font.pixelSize: (field.mono ? 18 : 20) * panel.u
        }
        Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: "#bbb" }
    }

    // Swipe right to go back, up or down to page through the fields.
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
            textFormat: Text.PlainText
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
            loud: L.isAlarming(label)
        }
        Text {
            textFormat: Text.PlainText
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
        textFormat: Text.PlainText
        id: note
        x: panel.pad
        anchors.top: head.bottom
        width: parent.width - 2 * panel.pad
        visible: text !== ""
        wrapMode: Text.Wrap
        maximumLineCount: 5
        elide: Text.ElideRight
        text: panel.sheet && panel.sheet.text ? panel.sheet.text : ""
        color: "#222"
        font.family: "Noto Serif"
        font.pixelSize: 21 * u
        lineHeight: 1.1
    }
    Rectangle { id: rule; x: panel.pad; anchors.top: note.visible ? note.bottom : head.bottom; anchors.topMargin: (note.visible ? 18 : 10) * u; width: parent.width - 2 * panel.pad; height: 2 * u; color: "black" }

    // Moved by scroll() only, so that drags stay free for the swipes.
    Flickable {
        id: fieldView
        anchors.top: rule.bottom
        height: Math.max(0, Math.floor((bar.y - rule.y - rule.height) / panel.fieldH)) * panel.fieldH
        x: panel.pad
        width: (panel.coded ? code.x - 30 * panel.u : parent.width - panel.pad) - x
        clip: true
        interactive: false
        contentHeight: grid.height
        Item {
            id: grid
            width: fieldView.width
            height: Math.max(first.height, second.height)
            Column {
                id: first
                width: panel.coded ? grid.width : (grid.width - 36 * panel.u) / 2
                Repeater {
                    model: panel.fields.slice(0, panel.half)
                    Field { pair: modelData }
                }
            }
            Column {
                id: second
                x: first.width + 36 * panel.u
                width: first.width
                visible: !panel.coded
                Repeater {
                    model: panel.coded ? [] : panel.fields.slice(panel.half)
                    Field { pair: modelData }
                }
            }
        }
    }

    Column {
        id: code
        visible: panel.coded
        anchors.top: rule.bottom
        anchors.topMargin: 16 * panel.u
        anchors.right: parent.right
        anchors.rightMargin: panel.pad
        width: panel.qrSide
        spacing: 8 * panel.u
        Qr {
            anchors.horizontalCenter: parent.horizontalCenter
            side: panel.qrSide
            text: panel.qrText
        }
        Text {
            textFormat: Text.PlainText
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            wrapMode: Text.WrapAnywhere
            maximumLineCount: 2
            elide: Text.ElideRight
            text: panel.qrText !== "" ? panel.qrText : "Connect the tablet to Wi-Fi: the code appears here."
            color: "#333"
            font.family: "Noto Mono"
            font.pixelSize: 15 * panel.u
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
            textFormat: Text.PlainText
            x: panel.pad
            anchors.verticalCenter: parent.verticalCenter
            visible: panel.actions.length === 0
            text: panel.coded ? "Scan the code to open it on the phone." : "No action on this row."
            color: "#555"
            font.family: "Noto Sans"
            font.pixelSize: 20 * panel.u
        }
    }
}
