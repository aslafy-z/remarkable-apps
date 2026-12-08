pragma ComponentBehavior: Bound
import QtQuick 2.15

// Full-screen typing: a search with its results above the keys (the
// caller computes `results` from `draft`), or a short free text.
Rectangle {
    id: keyboard

    property real s: 1
    property string title: ""
    property string draft: ""
    // "search" or "text"
    property string mode: "search"
    property string placeholder: ""
    // [{title, subtitle}] for the current draft, set by the caller.
    property var results: []
    property bool canRemove: false
    readonly property real pad: Math.round(40 * s)
    readonly property var keyRows: ["1234567890", "azertyuiop", "qsdfghjklm", "wxcvbn-' "]

    signal picked(int index)
    signal accepted(string text)
    signal removed
    signal cancelled

    color: "white"

    // Swallows taps aimed at the view underneath.
    MouseArea {
        anchors.fill: parent
    }

    Item {
        id: pane
        anchors.left: parent.left
        anchors.right: rail.left
        height: parent.height

        Text {
            id: caption
            x: keyboard.pad
            y: Math.round(30 * keyboard.s)
            width: parent.width - 2 * keyboard.pad
            text: keyboard.title
            elide: Text.ElideRight
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(34 * keyboard.s)
        }

        Rectangle {
            id: field
            anchors.top: caption.bottom
            anchors.topMargin: Math.round(14 * keyboard.s)
            x: keyboard.pad
            width: parent.width - 2 * keyboard.pad
            height: Math.round(100 * keyboard.s)
            radius: Math.round(20 * keyboard.s)
            border.color: "black"
            border.width: Math.max(2, Math.round(3 * keyboard.s))

            Text {
                objectName: "draftText"
                x: Math.round(28 * keyboard.s)
                width: parent.width - 2 * x
                anchors.verticalCenter: parent.verticalCenter
                text: keyboard.draft === "" ? keyboard.placeholder : keyboard.draft
                color: keyboard.draft === "" ? "#707070" : "black"
                elide: Text.ElideLeft
                textFormat: Text.PlainText
                font.family: "Noto Sans"
                font.pixelSize: Math.round(44 * keyboard.s)
            }
        }

        Column {
            anchors.top: field.bottom
            anchors.topMargin: Math.round(14 * keyboard.s)
            x: keyboard.pad
            width: parent.width - 2 * keyboard.pad

            Text {
                visible: keyboard.mode === "search" && keyboard.draft.trim() !== "" && keyboard.results.length === 0
                text: "Aucun résultat"
                font.family: "Noto Sans"
                font.pixelSize: Math.round(30 * keyboard.s)
            }

            Repeater {
                model: keyboard.results.length

                Rectangle {
                    id: result
                    required property int index
                    readonly property var item: keyboard.results[index] || {}
                    objectName: "result-" + index
                    width: parent.width
                    height: Math.round(92 * keyboard.s)
                    color: area.armed ? "black" : "white"
                    border.width: index === 0 ? Math.max(2, Math.round(3 * keyboard.s)) : 0
                    border.color: "black"

                    Rectangle {
                        anchors.bottom: parent.bottom
                        width: parent.width
                        height: 1
                        color: "#808080"
                    }

                    Column {
                        x: Math.round(16 * keyboard.s)
                        width: parent.width - 2 * x
                        anchors.verticalCenter: parent.verticalCenter
                        Text {
                            width: parent.width
                            text: result.item.title || ""
                            color: area.armed ? "white" : "black"
                            elide: Text.ElideRight
                            textFormat: Text.PlainText
                            font.family: "Noto Sans"
                            font.bold: true
                            font.pixelSize: Math.round(32 * keyboard.s)
                        }
                        Text {
                            width: parent.width
                            text: result.item.subtitle || ""
                            visible: text !== ""
                            color: area.armed ? "white" : "black"
                            elide: Text.ElideRight
                            textFormat: Text.PlainText
                            font.family: "Noto Sans"
                            font.pixelSize: Math.round(24 * keyboard.s)
                        }
                    }

                    TapArea {
                        id: area
                        anchors.fill: parent
                        slop: Math.round(40 * keyboard.s)
                        onTapped: keyboard.picked(result.index)
                    }
                }
            }
        }

        Column {
            id: keys
            x: keyboard.pad
            anchors.bottom: parent.bottom
            anchors.bottomMargin: Math.round(40 * keyboard.s)
            spacing: Math.round(12 * keyboard.s)

            Repeater {
                model: keyboard.keyRows

                Row {
                    id: keyRow
                    required property string modelData
                    spacing: Math.round(10 * keyboard.s)

                    Repeater {
                        model: keyRow.modelData.length

                        KButton {
                            required property int index
                            readonly property string sign: keyRow.modelData.charAt(index)
                            readonly property real unit: Math.floor((pane.width - 2 * keyboard.pad - 9 * keyRow.spacing) / 10)

                            objectName: "key-" + (sign === " " ? "space" : sign)
                            s: keyboard.s
                            width: sign === " " ? 2 * unit + keyRow.spacing : unit
                            height: Math.round(104 * keyboard.s)
                            radius: Math.round(20 * keyboard.s)
                            textSize: sign === " " ? 26 : 38
                            text: sign === " " ? "espace" : sign
                            onClicked: keyboard.draft += sign
                        }
                    }
                }
            }
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: keyboard.s

        RailButton {
            objectName: "kbRemove"
            s: keyboard.s
            text: "Retirer"
            visible: keyboard.canRemove
            onClicked: keyboard.removed()
        }
        RailButton {
            objectName: "kbBackspace"
            s: keyboard.s
            textSize: 36
            text: "←"
            enabled: keyboard.draft !== ""
            onClicked: keyboard.draft = keyboard.draft.slice(0, -1)
        }
        RailButton {
            objectName: "kbClear"
            s: keyboard.s
            text: "Effacer"
            enabled: keyboard.draft !== ""
            onClicked: keyboard.draft = ""
        }
        RailButton {
            objectName: "kbAccept"
            s: keyboard.s
            text: keyboard.mode === "search" ? "1er choix" : "OK"
            selected: true
            enabled: keyboard.mode !== "search" || keyboard.results.length > 0
            onClicked: {
                if (keyboard.mode === "search")
                    keyboard.picked(0);
                else
                    keyboard.accepted(keyboard.draft.trim());
            }
        }
        RailButton {
            objectName: "kbCancel"
            s: keyboard.s
            text: "Annuler"
            onClicked: keyboard.cancelled()
        }
    }
}
