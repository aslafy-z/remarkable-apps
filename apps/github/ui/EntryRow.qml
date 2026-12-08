import QtQuick 2.15
import "Look.js" as Look

// One dense two-line row: title on top, then type, state, a filled Gardé
// when bookmarked, reference and details. An unread notification has a
// bar on its left edge and a bold title. A tap opens it, a long press
// offers its actions. Offline, a row whose document is not stored has a
// gray title and says so.
Item {
    id: entry

    // Layout scale, see main.qml.
    property real s: 1
    property var item: ({})
    // Offline and what the row opens is not stored.
    property bool missing: false
    property bool kept: false

    signal tapped
    signal held

    height: Math.round(112 * s)

    Rectangle {
        anchors.fill: parent
        color: area.armed ? "black" : "white"
    }

    Rectangle {
        visible: entry.item.unread === true
        width: Math.round(10 * entry.s)
        height: parent.height - Math.round(24 * entry.s)
        anchors.verticalCenter: parent.verticalCenter
        color: area.armed ? "white" : "black"
    }

    Column {
        x: Math.round(32 * entry.s)
        width: parent.width - x - Math.round(16 * entry.s)
        anchors.verticalCenter: parent.verticalCenter
        spacing: Math.round(8 * entry.s)

        Text {
            width: parent.width
            text: entry.item.title || ""
            textFormat: Text.PlainText
            elide: Text.ElideRight
            color: area.armed ? "white" : (entry.missing ? "#777777" : "black")
            font.family: "Noto Sans"
            font.bold: entry.item.unread === true || entry.item.unread === undefined
            font.pixelSize: Math.round(29 * entry.s)
        }

        Row {
            width: parent.width
            spacing: Math.round(10 * entry.s)

            Badge {
                objectName: "typeBadge"
                s: entry.s
                label: Look.typeLabel(entry.item.type)
                visible: entry.item.type !== "repo"
            }

            Badge {
                s: entry.s
                label: Look.stateLabel(entry.item.state)
                filled: Look.stateFilled(entry.item.state)
                muted: Look.stateMuted(entry.item.state)
            }

            Badge {
                objectName: "keptBadge"
                s: entry.s
                label: entry.kept ? "Gardé" : ""
                filled: true
            }

            Text {
                width: parent.width - x
                anchors.verticalCenter: parent.verticalCenter
                text: {
                    const parts = [];
                    if (entry.missing)
                        parts.push("pas en cache");
                    if (entry.item.type !== "repo")
                        parts.push(Look.reference(entry.item));
                    parts.push(entry.item.meta || "");
                    if (entry.item.labels && entry.item.labels.length > 0)
                        parts.push(entry.item.labels.join(", "));
                    return parts.filter(p => p !== "").join(" · ");
                }
                textFormat: Text.PlainText
                elide: Text.ElideRight
                color: area.armed ? "white" : "#333333"
                font.family: "Noto Sans"
                font.pixelSize: Math.round(22 * entry.s)
            }
        }
    }

    Rectangle {
        anchors.bottom: parent.bottom
        width: parent.width
        height: 1
        color: "#999999"
    }

    TapArea {
        id: area
        anchors.fill: parent
        slop: Math.round(40 * entry.s)
        onTapped: entry.tapped()
        onHeld: entry.held()
    }
}
