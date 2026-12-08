pragma ComponentBehavior: Bound
import QtQuick 2.15
import "World.js" as World

// Full-screen typing: an airport search (IATA, ICAO, city or name, results
// above the keys) or a short free text such as a flight number.
Rectangle {
    id: keyboard

    property real s: 1
    property string title: ""
    property string draft: ""
    // "airport" or "text"
    property string mode: "airport"
    // Offer "Retirer" (an existing stopover).
    property bool canRemove: false

    readonly property var results: mode === "airport" ? World.searchAirports(draft, 7) : []
    readonly property real pad: Math.round(40 * s)
    readonly property var keyRows: ["1234567890", "azertyuiop", "qsdfghjklm", "wxcvbn-' "]

    signal picked(string icao)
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
                text: keyboard.draft === "" ? (keyboard.mode === "airport" ? "code, ville ou nom" : "") : keyboard.draft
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
                visible: keyboard.mode === "airport" && keyboard.draft.trim() !== "" && keyboard.results.length === 0
                text: "Aucun aéroport trouvé"
                font.family: "Noto Sans"
                font.pixelSize: Math.round(30 * keyboard.s)
            }

            Repeater {
                model: keyboard.results.length

                Rectangle {
                    id: result
                    required property int index
                    readonly property var airport: keyboard.results[index] || {}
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

                    Text {
                        id: code
                        x: Math.round(16 * keyboard.s)
                        width: Math.round(130 * keyboard.s)
                        anchors.verticalCenter: parent.verticalCenter
                        text: result.airport.iata || "—"
                        color: area.armed ? "white" : "black"
                        font.family: "Noto Sans"
                        font.bold: true
                        font.pixelSize: Math.round(40 * keyboard.s)
                    }
                    Column {
                        anchors.left: code.right
                        anchors.right: parent.right
                        anchors.rightMargin: Math.round(16 * keyboard.s)
                        anchors.verticalCenter: parent.verticalCenter
                        Text {
                            width: parent.width
                            text: (result.airport.city || "") + (result.airport.name !== result.airport.city ? " · " + (result.airport.name || "") : "")
                            color: area.armed ? "white" : "black"
                            elide: Text.ElideRight
                            textFormat: Text.PlainText
                            font.family: "Noto Sans"
                            font.bold: true
                            font.pixelSize: Math.round(28 * keyboard.s)
                        }
                        Text {
                            width: parent.width
                            text: (result.airport.icao || "") + " · " + (result.airport.country || "")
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
                        onTapped: keyboard.picked(result.airport.icao)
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
            text: keyboard.mode === "airport" ? "1er choix" : "OK"
            selected: true
            enabled: keyboard.mode !== "airport" || keyboard.results.length > 0
            onClicked: {
                if (keyboard.mode === "airport")
                    keyboard.picked(keyboard.results[0].icao);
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
