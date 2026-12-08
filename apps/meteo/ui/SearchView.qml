pragma ComponentBehavior: Bound
import QtQuick 2.15
import "meteo.js" as M

// Finds a place by name with on-screen AZERTY keys. The results come from
// the main view (search is asked for after each key, with a short delay);
// a tap on one adds it.
Rectangle {
    id: view

    property real s: 1
    property string draft: ""
    property var results: []
    // "", "busy", "error" or "done".
    property string state_: ""

    readonly property int margin: Math.round(32 * s)
    readonly property var keyRows: ["azertyuiop", "qsdfghjklm", "wxcvbn'-", "éèêàçëïô"]

    signal edited(string draft)
    signal picked(var place)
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

        Column {
            id: head
            x: view.margin
            y: view.margin
            width: parent.width - 2 * view.margin
            spacing: Math.round(16 * view.s)

            Text {
                text: "Ajouter un lieu"
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(36 * view.s)
            }
            Rectangle {
                width: parent.width
                height: Math.round(96 * view.s)
                radius: Math.round(20 * view.s)
                border.color: "black"
                border.width: Math.max(2, Math.round(3 * view.s))
                Text {
                    objectName: "draftText"
                    x: Math.round(28 * view.s)
                    width: parent.width - 2 * x
                    anchors.verticalCenter: parent.verticalCenter
                    text: view.draft === "" ? "Nom de la ville" : view.draft
                    color: view.draft === "" ? "#808080" : "black"
                    elide: Text.ElideLeft
                    textFormat: Text.PlainText
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(42 * view.s)
                }
            }
            Text {
                text: view.draft.length < 2 ? "Au moins deux lettres."
                    : view.state_ === "busy" ? "Recherche..."
                    : view.state_ === "error" ? "Recherche impossible (réseau ?)."
                    : view.results.length === 0 && view.state_ === "done" ? "Aucun lieu trouvé."
                    : view.results.length + " résultats, touchez pour ajouter."
                color: "#404040"
                font.family: "Noto Sans"
                font.pixelSize: Math.round(22 * view.s)
            }
        }

        Column {
            anchors.top: head.bottom
            anchors.topMargin: Math.round(8 * view.s)
            x: view.margin
            width: parent.width - 2 * view.margin

            Repeater {
                model: view.draft.length < 2 ? 0 : Math.min(8, view.results.length)
                Item {
                    id: result
                    required property int index
                    readonly property var place: view.results[index]
                    objectName: "result-" + index
                    width: parent.width
                    height: Math.round(92 * view.s)
                    Rectangle {
                        anchors.bottom: parent.bottom
                        width: parent.width
                        height: Math.max(1, Math.round(2 * view.s))
                        color: "#808080"
                    }
                    Column {
                        anchors.verticalCenter: parent.verticalCenter
                        width: parent.width
                        Text {
                            width: parent.width
                            text: result.place.name
                            elide: Text.ElideRight
                            textFormat: Text.PlainText
                            font.family: "Noto Sans"
                            font.bold: true
                            font.pixelSize: Math.round(32 * view.s)
                        }
                        Text {
                            width: parent.width
                            text: result.place.detail
                                + (result.place.population > 0 ? ", " + M.group(result.place.population) + " hab." : "")
                                + (result.place.elevation !== null ? ", " + Math.round(result.place.elevation) + " m" : "")
                            elide: Text.ElideRight
                            textFormat: Text.PlainText
                            color: "#404040"
                            font.family: "Noto Sans"
                            font.pixelSize: Math.round(22 * view.s)
                        }
                    }
                    TapArea {
                        anchors.fill: parent
                        slop: Math.round(40 * view.s)
                        onTapped: view.picked(result.place)
                    }
                }
            }
        }

        Column {
            id: keys
            x: view.margin
            anchors.bottom: parent.bottom
            anchors.bottomMargin: Math.round(40 * view.s)
            spacing: Math.round(12 * view.s)

            readonly property real keyW: Math.floor((pane.width - 2 * view.margin - 9 * Math.round(10 * view.s)) / 10)

            Repeater {
                model: view.keyRows
                Row {
                    id: keyRow
                    required property string modelData
                    spacing: Math.round(10 * view.s)
                    Repeater {
                        model: keyRow.modelData.length
                        KButton {
                            required property int index
                            readonly property string sign: keyRow.modelData.charAt(index)
                            objectName: "key-" + sign
                            s: view.s
                            width: keys.keyW
                            height: Math.round(100 * view.s)
                            radius: Math.round(20 * view.s)
                            textSize: 36
                            text: sign
                            onClicked: view.edited(view.draft + sign)
                        }
                    }
                }
            }
            KButton {
                objectName: "key-space"
                s: view.s
                width: keys.keyW * 6 + 5 * Math.round(10 * view.s)
                height: Math.round(100 * view.s)
                radius: Math.round(20 * view.s)
                textSize: 28
                text: "espace"
                onClicked: view.edited(view.draft + " ")
            }
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: view.s

        RailButton {
            objectName: "keyBackspace"
            s: view.s
            text: "Corriger"
            enabled: view.draft !== ""
            onClicked: view.edited(view.draft.slice(0, -1))
        }
        RailButton {
            objectName: "keyClear"
            s: view.s
            text: "Vider"
            enabled: view.draft !== ""
            onClicked: view.edited("")
        }
        RailButton {
            objectName: "keyCancel"
            s: view.s
            text: "Annuler"
            onClicked: view.cancelled()
        }
    }
}
