import QtQuick 2.15
import "Screens.js" as S

// Rail along the right edge. Close and the account sit apart at the top; the
// sections, the tabs of the open section and Refresh are stacked from the
// bottom corner, next to the paging buttons of the content, where the thumb
// of the hand holding the tablet rests.
Rectangle {
    id: rail
    property real u: 1
    property bool ready: false
    property string section: ""
    property string tab: ""
    property var link: ({})
    signal pick(string section, string tab)
    signal refresh
    signal leave

    color: "white"
    width: 220 * u

    Item {
        id: mark
        width: parent.width
        height: 96 * u
        Text {
            x: 20 * rail.u
            y: 12 * rail.u
            text: "Telltale"
            color: "black"
            font.family: "Noto Serif"
            font.bold: true
            font.pixelSize: 29 * rail.u
        }
        Text {
            x: 21 * rail.u
            y: 58 * rail.u
            text: "DNS"
            color: "#444"
            font.family: "Noto Mono"
            font.pixelSize: 15 * rail.u
            font.letterSpacing: 4 * rail.u
        }
        Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 3 * rail.u; color: "black" }
    }

    Column {
        anchors.top: mark.bottom
        anchors.topMargin: 16 * u
        x: 19 * u
        width: parent.width - 35 * u
        spacing: 12 * u
        Btn { unit: rail.u; width: parent.width; label: "Close"; onTapped: rail.leave() }
        Column {
            width: parent.width
            visible: rail.ready
            spacing: 2 * rail.u
            Text {
                width: parent.width
                elide: Text.ElideRight
                text: rail.link.user || ""
                color: "black"
                font.family: "Noto Sans"
                font.pixelSize: 20 * rail.u
                font.bold: true
            }
            Text {
                width: parent.width
                elide: Text.ElideRight
                text: S.words(rail.link.role)
                color: "#444"
                font.family: "Noto Sans"
                font.pixelSize: 18 * rail.u
            }
        }
    }

    Column {
        anchors.bottom: parent.bottom
        width: parent.width
        visible: rail.ready
        Rectangle { width: parent.width; height: 3 * rail.u; color: "black" }
        Repeater {
            model: S.sections
            Column {
                id: group
                readonly property var def: modelData
                readonly property bool on: rail.section === def.id
                width: rail.width
                Rectangle {
                    width: parent.width
                    height: 76 * rail.u
                    color: group.on ? "black" : "white"
                    Text {
                        x: 20 * rail.u
                        anchors.verticalCenter: parent.verticalCenter
                        text: group.def.label
                        color: group.on ? "white" : "black"
                        font.family: "Noto Sans"
                        font.pixelSize: 26 * rail.u
                        font.bold: true
                    }
                    Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: "#999"; visible: !group.on }
                    Touch { anchors.fill: parent; unit: rail.u; onTapped: rail.pick(group.def.id, "") }
                }
                Repeater {
                    model: group.on ? group.def.tabs : []
                    Item {
                        readonly property bool on: rail.tab === modelData[0]
                        width: rail.width
                        height: 60 * rail.u
                        Rectangle { width: 8 * rail.u; height: parent.height; color: "black" }
                        Rectangle {
                            visible: parent.on
                            x: 24 * rail.u
                            anchors.verticalCenter: parent.verticalCenter
                            width: 12 * rail.u
                            height: 12 * rail.u
                            color: "black"
                        }
                        Text {
                            x: 48 * rail.u
                            anchors.verticalCenter: parent.verticalCenter
                            text: modelData[1]
                            color: "black"
                            font.family: "Noto Sans"
                            font.pixelSize: 22 * rail.u
                            font.bold: parent.on
                        }
                        Rectangle { anchors.bottom: parent.bottom; x: 8 * rail.u; width: parent.width - x; height: 1; color: "#bbb" }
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
                x: 19 * rail.u
                width: parent.width - 35 * rail.u
                anchors.verticalCenter: parent.verticalCenter
                label: "Refresh"
                onTapped: rail.refresh()
            }
        }
    }

    Rectangle { anchors.left: parent.left; width: 3 * u; height: parent.height; color: "black" }
}
