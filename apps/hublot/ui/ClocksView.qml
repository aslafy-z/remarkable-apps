pragma ComponentBehavior: Bound
import QtQuick 2.15

// "Heures": the three local times that matter in a plane, UTC to check the
// tablet clock, the sun, and the schedule as the model sees it.
Item {
    id: page

    property real s: 1
    property var info: null
    // The info with the details this view needs, or null: the map view's
    // info leaves them out.
    readonly property var d: info && info.clockDep !== undefined ? info : null

    readonly property real pad: Math.round(32 * s)

    component Clock: Item {
        id: clock
        property string caption: ""
        property string time: ""
        property string detail: ""
        property string detail2: ""
        width: parent ? parent.width : 0
        height: Math.round(206 * page.s)

        Text {
            id: cap
            text: clock.caption
            width: parent.width
            elide: Text.ElideRight
            textFormat: Text.PlainText
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(30 * page.s)
        }
        Text {
            id: big
            anchors.top: cap.bottom
            text: clock.time
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(110 * page.s)
            lineHeight: 0.9
        }
        Column {
            anchors.left: big.right
            anchors.leftMargin: Math.round(32 * page.s)
            anchors.right: parent.right
            anchors.verticalCenter: big.verticalCenter
            Text {
                width: parent.width
                text: clock.detail
                elide: Text.ElideRight
                font.family: "Noto Sans"
                font.pixelSize: Math.round(30 * page.s)
            }
            Text {
                width: parent.width
                text: clock.detail2
                wrapMode: Text.WordWrap
                maximumLineCount: 2
                elide: Text.ElideRight
                font.family: "Noto Sans"
                font.pixelSize: Math.round(24 * page.s)
            }
        }
        Rectangle {
            anchors.bottom: parent.bottom
            width: parent.width
            height: 1
            color: "#808080"
        }
    }

    Header {
        id: header
        width: parent.width
        s: page.s
        title: "Heures"
        status: page.d ? page.d.status : ""
    }

    Column {
        anchors.top: header.bottom
        anchors.topMargin: Math.round(16 * page.s)
        x: page.pad
        width: parent.width - 2 * page.pad
        spacing: Math.round(14 * page.s)

        Clock {
            objectName: "clockDep"
            caption: page.d ? "Départ · " + page.d.clockDep.place : ""
            time: page.d ? page.d.clockDep.time : ""
            detail: page.d ? page.d.clockDep.day + " · " + page.d.clockDep.offset : ""
        }
        Clock {
            objectName: "clockArr"
            caption: page.d ? "Destination · " + page.d.clockArr.place : ""
            time: page.d ? page.d.clockArr.time : ""
            detail: page.d ? page.d.clockArr.day + " · " + page.d.clockArr.offset : ""
            detail2: page.d ? "Soleil : " + page.d.arrSun : ""
        }
        Clock {
            objectName: "clockPos"
            caption: "Sous l'avion (estimation)"
            time: page.d ? "≈ " + page.d.clockPos.time : ""
            detail: page.d ? page.d.clockPos.offset + " · " + page.d.posSun : ""
            detail2: page.d ? page.d.clockPos.method : ""
        }

        Item {
            width: parent.width
            height: Math.round(90 * page.s)

            Text {
                id: utcCap
                text: "UTC (horloge de la tablette, base de tous les calculs)"
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(26 * page.s)
            }
            Text {
                anchors.top: utcCap.bottom
                text: page.d ? page.d.clockUtc : ""
                font.family: "Noto Sans"
                font.pixelSize: Math.round(44 * page.s)
            }
        }

        Text {
            visible: page.d !== null && page.d.tzWarning !== ""
            width: parent.width
            wrapMode: Text.WordWrap
            text: page.d ? page.d.tzWarning : ""
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(28 * page.s)
        }

        Text {
            text: "Horaire du modèle"
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(30 * page.s)
        }

        Repeater {
            model: page.d ? page.d.schedule.length : 0

            Item {
                id: line
                required property int index
                readonly property var entry: page.d.schedule[index] || ["", ""]
                width: parent.width
                height: Math.round(52 * page.s)

                Text {
                    anchors.verticalCenter: parent.verticalCenter
                    text: line.entry[0]
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(30 * page.s)
                }
                Text {
                    anchors.right: parent.right
                    anchors.verticalCenter: parent.verticalCenter
                    text: line.entry[1]
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round(30 * page.s)
                }
            }
        }

        Text {
            width: parent.width
            wrapMode: Text.WordWrap
            text: page.d ? "Calage : " + page.d.calib + ". Distance orthodromique " + page.d.distance + ", croisière " + page.d.cruise + "." : ""
            font.family: "Noto Sans"
            font.pixelSize: Math.round(24 * page.s)
        }
    }
}
