pragma ComponentBehavior: Bound
import QtQuick 2.15

// Second step of a write. The first was a long press on the rail button,
// which showed the target's name. Here the target is printed in large type
// with what the write does, and the black button must be held for two
// seconds: it fills four boxes, one each half second, and letting go
// before the end cancels.
Item {
    id: confirm

    property var app
    readonly property real s: app ? app.s : 1
    readonly property var c: app ? app.confirm : null
    property int filled: 0
    property int replicas: 0

    onCChanged: {
        filled = 0;
        replicas = c && c.replicas !== undefined ? c.replicas : 0;
    }

    // Touches outside the sheet do not reach the view underneath.
    MouseArea {
        anchors.fill: parent
    }

    Rectangle {
        id: sheet
        anchors.bottom: parent.bottom
        width: parent.width - rail.width
        height: parent.height * 0.66
        color: "white"

        Rectangle {
            width: parent.width
            height: Math.round(6 * confirm.s)
            color: "black"
        }

        Column {
            x: Math.round(40 * confirm.s)
            y: Math.round(36 * confirm.s)
            width: parent.width - Math.round(80 * confirm.s)
            spacing: Math.round(28 * confirm.s)

            Label {
                s: confirm.s
                size: 22
                font.bold: true
                font.letterSpacing: Math.round(1 * confirm.s)
                text: "ÉCRITURE · ÉTAPE 2 SUR 2"
            }

            Label {
                objectName: "confirmTitle"
                s: confirm.s
                width: parent.width
                size: 48
                font.bold: true
                text: confirm.c ? confirm.c.title : ""
            }

            Rectangle {
                width: parent.width
                height: targetColumn.implicitHeight + Math.round(36 * confirm.s)
                radius: Math.round(24 * confirm.s)
                border.color: "black"
                border.width: Math.round(6 * confirm.s)

                Column {
                    id: targetColumn
                    x: Math.round(28 * confirm.s)
                    anchors.verticalCenter: parent.verticalCenter
                    width: parent.width - Math.round(56 * confirm.s)
                    Label {
                        s: confirm.s
                        width: parent.width
                        mono: true
                        size: 34
                        font.bold: true
                        text: confirm.c ? confirm.c.kind + "/" + confirm.c.name : ""
                    }
                    Label {
                        s: confirm.s
                        width: parent.width
                        size: 24
                        text: confirm.c ? (confirm.c.ns ? "namespace " + confirm.c.ns + " · " : "") + "cluster " + (confirm.c.cluster || "homelab") : ""
                    }
                }
            }

            Label {
                visible: confirm.c !== null && confirm.c.action === "scale"
                s: confirm.s
                size: 40
                font.bold: true
                text: "Nouveau nombre de replicas : " + confirm.replicas
            }

            Repeater {
                model: confirm.c && confirm.c.lines ? confirm.c.lines : []
                Label {
                    required property string modelData
                    s: confirm.s
                    width: sheet.width - Math.round(80 * confirm.s)
                    size: 26
                    text: "• " + modelData
                }
            }

            Rectangle {
                width: parent.width
                height: hint.implicitHeight + Math.round(32 * confirm.s)
                radius: Math.round(20 * confirm.s)
                color: "#ebebeb"
                Label {
                    id: hint
                    x: Math.round(24 * confirm.s)
                    anchors.verticalCenter: parent.verticalCenter
                    width: parent.width - Math.round(48 * confirm.s)
                    s: confirm.s
                    size: 24
                    text: "Maintiens le bouton noir du rail 2 secondes. Il se remplit en 4 cases. Lâcher avant la fin annule."
                }
            }
        }
    }

    Rectangle {
        id: rail
        anchors.right: parent.right
        width: Math.round(200 * confirm.s)
        height: parent.height
        color: "white"

        Rail {
            anchors.fill: parent
            s: confirm.s
            onCloseRequested: confirm.app.close()
            backText: "Annuler"
            onBackRequested: confirm.app.confirm = null

            RailButton {
                visible: confirm.c !== null && confirm.c.action === "scale"
                s: confirm.s
                text: "+1"
                textSize: 36
                enabled: confirm.replicas < 50
                onClicked: confirm.replicas += 1
            }
            RailButton {
                visible: confirm.c !== null && confirm.c.action === "scale"
                s: confirm.s
                text: "−1"
                textSize: 36
                enabled: confirm.replicas > 0
                onClicked: confirm.replicas -= 1
            }

            Rectangle {
                id: hold
                objectName: "confirmHold"
                width: Math.round(168 * confirm.s)
                height: Math.round(392 * confirm.s)
                radius: Math.round(24 * confirm.s)
                color: "black"

                Column {
                    anchors.fill: parent
                    anchors.margins: Math.round(18 * confirm.s)
                    spacing: Math.round(16 * confirm.s)

                    Label {
                        width: parent.width
                        s: confirm.s
                        size: 24
                        font.bold: true
                        color: "white"
                        horizontalAlignment: Text.AlignHCenter
                        text: "Maintenir 2 s"
                    }
                    Label {
                        width: parent.width
                        s: confirm.s
                        size: 22
                        color: "white"
                        horizontalAlignment: Text.AlignHCenter
                        text: confirm.c ? "pour " + confirm.c.action : ""
                    }
                    Label {
                        width: parent.width
                        s: confirm.s
                        mono: true
                        size: 20
                        color: "white"
                        wrapMode: Text.WrapAnywhere
                        horizontalAlignment: Text.AlignHCenter
                        text: confirm.c ? confirm.c.name : ""
                    }
                }

                Row {
                    anchors.bottom: parent.bottom
                    anchors.bottomMargin: Math.round(18 * confirm.s)
                    anchors.horizontalCenter: parent.horizontalCenter
                    spacing: Math.round(6 * confirm.s)
                    Repeater {
                        model: 4
                        Rectangle {
                            required property int index
                            width: Math.round(28 * confirm.s)
                            height: Math.round(18 * confirm.s)
                            radius: Math.round(4 * confirm.s)
                            color: index < confirm.filled ? "white" : "black"
                            border.color: "white"
                            border.width: Math.max(2, Math.round(2 * confirm.s))
                        }
                    }
                }

                MouseArea {
                    anchors.fill: parent
                    onPressed: {
                        confirm.filled = 0;
                        stepper.restart();
                    }
                    onReleased: {
                        stepper.stop();
                        if (confirm.filled < 4)
                            confirm.filled = 0;
                    }
                    onCanceled: {
                        stepper.stop();
                        confirm.filled = 0;
                    }
                }

                Timer {
                    id: stepper
                    interval: 500
                    repeat: true
                    onTriggered: {
                        confirm.filled += 1;
                        if (confirm.filled >= 4) {
                            stop();
                            const c = Object.assign({}, confirm.c, { replicas: confirm.replicas });
                            confirm.app.confirm = c;
                            confirm.app.runConfirmed();
                        }
                    }
                }
            }
        }
    }
}
