import QtQuick 2.15
import "Look.js" as L

// Right rail, under the thumb of the hand holding the tablet. Close sits
// alone at the top; the sections, the tabs of the open one and Refresh are
// stacked from the bottom corner, next to the paging buttons.
Rectangle {
    id: rail
    property real u: 1
    property bool ready: false
    property string section: ""
    property string tab: ""
    // Counts shown beside a section name, by section id.
    property var badges: ({})
    property string live: ""
    signal pick(string section, string tab)
    signal refresh
    signal leave

    color: "white"
    width: 230 * u

    Rectangle { width: 3 * rail.u; height: parent.height; color: "black" }

    Item {
        id: mark
        x: 3 * rail.u
        width: parent.width - x
        height: 96 * rail.u
        Text {
            textFormat: Text.PlainText
            x: 20 * rail.u
            y: 10 * rail.u
            text: "Lab"
            color: "black"
            font.family: "Noto Serif"
            font.bold: true
            font.pixelSize: 34 * rail.u
        }
        Text {
            textFormat: Text.PlainText
            x: 21 * rail.u
            y: 60 * rail.u
            text: "HOMELAB"
            color: "#444"
            font.family: "Noto Mono"
            font.pixelSize: 15 * rail.u
            font.letterSpacing: 3 * rail.u
        }
        Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 3 * rail.u; color: "black" }
    }

    Column {
        anchors.top: mark.bottom
        anchors.topMargin: 16 * rail.u
        x: 19 * rail.u
        width: parent.width - 35 * rail.u
        spacing: 12 * rail.u
        Btn { unit: rail.u; width: parent.width; label: "Close"; onTapped: rail.leave() }
        Text {
            textFormat: Text.PlainText
            width: parent.width
            visible: rail.live !== ""
            elide: Text.ElideRight
            text: "ntfy " + rail.live
            color: "#444"
            font.family: "Noto Mono"
            font.pixelSize: 15 * rail.u
        }
    }

    Column {
        anchors.bottom: parent.bottom
        x: 3 * rail.u
        width: parent.width - x
        visible: rail.ready
        Rectangle { width: parent.width; height: 3 * rail.u; color: "black" }
        Repeater {
            model: L.sections
            Column {
                id: group
                readonly property var def: modelData
                readonly property bool on: rail.section === def.id
                readonly property string badge: rail.badges[def.id] !== undefined ? String(rail.badges[def.id]) : ""
                width: parent.width
                Rectangle {
                    width: parent.width
                    height: 70 * rail.u
                    color: group.on ? "black" : "white"
                    Text {
                        textFormat: Text.PlainText
                        x: 20 * rail.u
                        anchors.verticalCenter: parent.verticalCenter
                        text: group.def.label
                        color: group.on ? "white" : "black"
                        font.family: "Noto Sans"
                        font.pixelSize: 25 * rail.u
                        font.bold: true
                    }
                    Rectangle {
                        visible: group.badge !== "" && group.badge !== "0"
                        anchors.right: parent.right
                        anchors.rightMargin: 16 * rail.u
                        anchors.verticalCenter: parent.verticalCenter
                        width: Math.max(height, count.implicitWidth + 14 * rail.u)
                        height: 32 * rail.u
                        color: group.on ? "white" : "black"
                        Text {
                            textFormat: Text.PlainText
                            id: count
                            anchors.centerIn: parent
                            text: group.badge
                            color: group.on ? "black" : "white"
                            font.family: "Noto Mono"
                            font.bold: true
                            font.pixelSize: 17 * rail.u
                        }
                    }
                    Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: "#999"; visible: !group.on }
                    Touch { anchors.fill: parent; unit: rail.u; onTapped: rail.pick(group.def.id, "") }
                }
                Repeater {
                    model: group.on ? group.def.tabs : []
                    Item {
                        readonly property bool on: rail.tab === modelData[0]
                        width: group.width
                        height: 58 * rail.u
                        Rectangle { anchors.right: parent.right; width: 8 * rail.u; height: parent.height; color: "black" }
                        Rectangle {
                            visible: parent.on
                            x: 22 * rail.u
                            anchors.verticalCenter: parent.verticalCenter
                            width: 12 * rail.u
                            height: 12 * rail.u
                            color: "black"
                        }
                        Text {
                            textFormat: Text.PlainText
                            x: 46 * rail.u
                            anchors.verticalCenter: parent.verticalCenter
                            text: modelData[1]
                            color: "black"
                            font.family: "Noto Sans"
                            font.pixelSize: 22 * rail.u
                            font.bold: parent.on
                        }
                        Rectangle { anchors.bottom: parent.bottom; width: parent.width - 8 * rail.u; height: 1; color: "#bbb" }
                        Touch { anchors.fill: parent; unit: rail.u; onTapped: rail.pick(group.def.id, modelData[0]) }
                    }
                }
                Rectangle { visible: group.on && group.def.tabs.length > 0; width: parent.width; height: 3 * rail.u; color: "black" }
            }
        }
        // Same height as the paging strip of the content, so Refresh lines
        // up with Previous and Next.
        Item {
            width: parent.width
            height: 92 * rail.u
            Rectangle { width: parent.width; height: 3 * rail.u; color: "black" }
            Btn {
                unit: rail.u
                x: 16 * rail.u
                width: parent.width - 32 * rail.u
                anchors.verticalCenter: parent.verticalCenter
                label: "Refresh"
                onTapped: rail.refresh()
            }
        }
    }
}
