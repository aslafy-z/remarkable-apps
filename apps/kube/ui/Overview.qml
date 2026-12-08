pragma ComponentBehavior: Bound
import QtQuick 2.15

// One object laid out in parts: its identity, the containers of a pod as
// cards that open their logs, conditions, plain spec and status fields, and
// the latest events. Taller than the screen, it moves by the distance of a
// drag, redrawn once when the finger lifts.
Item {
    id: pane

    // Layout scale, see main.qml.
    property real s: 1
    // The "overview" event of the backend, or null while it loads.
    property var info: null
    // Pixels of the content hidden above the top edge.
    property real scroll: 0

    readonly property real maxScroll: Math.max(0, content.height + Math.round(40 * s) - height)
    readonly property int gap: Math.round(16 * s)
    readonly property int keyWidth: Math.round(300 * s)

    signal containerOpened(string name)

    function scrollBy(distance) {
        scroll = Math.max(0, Math.min(maxScroll, scroll + distance));
    }

    function list(name) {
        return info !== null && info[name] ? info[name] : [];
    }

    function plural(count, word) {
        return count + " " + word + (count === 1 ? "" : "s");
    }

    function containerDetail(c) {
        const parts = [plural(c.restarts || 0, "restart")];
        if (c.since)
            parts.push("since " + c.since);
        if (c.last)
            parts.push("last: " + c.last);
        return parts.join(" · ");
    }

    clip: true

    component Heading: Text {
        topPadding: Math.round(20 * pane.s)
        font.family: "Noto Sans"
        font.bold: true
        font.pixelSize: Math.round(30 * pane.s)
    }

    component Badge: Rectangle {
        id: badge

        property string label: ""
        property bool filled: false

        width: Math.min(badgeLabel.implicitWidth + Math.round(36 * pane.s), Math.round(520 * pane.s))
        height: Math.round(44 * pane.s)
        radius: height / 2
        color: filled ? "black" : "white"
        border.color: "black"
        border.width: Math.max(1, Math.round(2 * pane.s))

        Text {
            id: badgeLabel
            anchors.centerIn: parent
            width: Math.min(implicitWidth, parent.width - Math.round(28 * pane.s))
            text: badge.label
            color: badge.filled ? "white" : "black"
            elide: Text.ElideRight
            textFormat: Text.PlainText
            font.family: "Noto Sans"
            font.bold: badge.filled
            font.pixelSize: Math.round(22 * pane.s)
        }
    }

    component Facts: Column {
        id: facts

        property var entries: []
        property string prefix: ""

        width: parent.width
        spacing: Math.round(6 * pane.s)

        Repeater {
            model: facts.entries

            Item {
                id: factRow
                required property var modelData
                required property int index

                objectName: facts.prefix + index
                width: facts.width
                height: Math.max(factKey.implicitHeight, factValue.implicitHeight)

                Text {
                    id: factKey
                    width: pane.keyWidth
                    text: factRow.modelData.k
                    elide: Text.ElideRight
                    textFormat: Text.PlainText
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(24 * pane.s)
                }

                Text {
                    id: factValue
                    objectName: "factValue"
                    anchors.left: factKey.right
                    anchors.leftMargin: pane.gap
                    anchors.right: parent.right
                    text: factRow.modelData.v
                    wrapMode: Text.WrapAnywhere
                    textFormat: Text.PlainText
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round(24 * pane.s)
                }
            }
        }
    }

    Column {
        id: content
        y: Math.round(16 * pane.s) - pane.scroll
        width: parent.width
        spacing: Math.round(14 * pane.s)
        visible: pane.info !== null

        // Why the object is unhealthy, when the backend found it.
        Rectangle {
            objectName: "overviewDiag"
            width: parent.width
            height: diagText.implicitHeight + Math.round(24 * pane.s)
            visible: pane.info !== null && !!pane.info.diag
            color: "black"
            radius: Math.round(12 * pane.s)

            Text {
                id: diagText
                x: Math.round(20 * pane.s)
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width - 2 * x
                text: pane.info !== null && pane.info.diag ? pane.info.diag : ""
                color: "white"
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(26 * pane.s)
            }
        }

        Facts {
            entries: pane.list("facts")
            prefix: "fact"
        }

        Flow {
            width: parent.width
            spacing: Math.round(10 * pane.s)
            visible: pane.list("labels").length > 0

            Repeater {
                model: pane.list("labels")

                Badge {
                    required property string modelData
                    label: modelData
                }
            }
        }

        Heading {
            text: "Containers"
            visible: pane.list("containers").length > 0
        }

        Repeater {
            model: pane.list("containers")

            Rectangle {
                id: card
                required property var modelData
                required property int index
                readonly property bool inverted: cardArea.armed

                objectName: "container" + index
                width: content.width
                height: cardBody.height + Math.round(40 * pane.s)
                radius: Math.round(24 * pane.s)
                color: inverted ? "black" : "white"
                border.color: "black"
                border.width: Math.max(2, Math.round(card.modelData.bad === true ? 5 * pane.s : 2 * pane.s))

                Column {
                    id: cardBody
                    x: Math.round(28 * pane.s)
                    width: parent.width - 2 * x
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: Math.round(6 * pane.s)

                    Item {
                        width: parent.width
                        height: Math.max(cardName.implicitHeight, cardState.height)

                        Text {
                            id: cardName
                            objectName: "containerName"
                            anchors.left: parent.left
                            anchors.right: cardState.left
                            anchors.rightMargin: pane.gap
                            anchors.verticalCenter: parent.verticalCenter
                            text: card.modelData.name
                            color: card.inverted ? "white" : "black"
                            elide: Text.ElideMiddle
                            textFormat: Text.PlainText
                            font.family: "Noto Sans"
                            font.bold: true
                            font.pixelSize: Math.round(30 * pane.s)
                        }

                        Rectangle {
                            id: cardState
                            readonly property bool filled: (card.modelData.bad === true) !== card.inverted

                            anchors.right: parent.right
                            anchors.verticalCenter: parent.verticalCenter
                            width: cardStateLabel.implicitWidth + Math.round(36 * pane.s)
                            height: Math.round(44 * pane.s)
                            radius: height / 2
                            color: filled ? "black" : "white"
                            border.color: card.inverted ? "white" : "black"
                            border.width: Math.max(1, Math.round(2 * pane.s))

                            Text {
                                id: cardStateLabel
                                objectName: "containerState"
                                anchors.centerIn: parent
                                text: card.modelData.state + (card.modelData.init === true ? " (init)" : "")
                                color: cardState.filled ? "white" : "black"
                                textFormat: Text.PlainText
                                font.family: "Noto Sans"
                                font.bold: card.modelData.bad === true
                                font.pixelSize: Math.round(22 * pane.s)
                            }
                        }
                    }

                    Text {
                        width: parent.width
                        text: card.modelData.image
                        color: card.inverted ? "white" : "black"
                        elide: Text.ElideMiddle
                        textFormat: Text.PlainText
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(24 * pane.s)
                    }

                    Text {
                        objectName: "containerDetail"
                        width: parent.width
                        text: pane.containerDetail(card.modelData)
                        color: card.inverted ? "white" : "black"
                        wrapMode: Text.Wrap
                        textFormat: Text.PlainText
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(24 * pane.s)
                    }
                }

                TapArea {
                    id: cardArea
                    anchors.fill: parent
                    slop: Math.round(40 * pane.s)
                    onTapped: pane.containerOpened(card.modelData.name)
                }
            }
        }

        Heading {
            text: "Conditions"
            visible: pane.list("conditions").length > 0
        }

        Repeater {
            model: pane.list("conditions")

            Column {
                id: condition
                required property var modelData
                required property int index

                objectName: "condition" + index
                width: content.width
                spacing: Math.round(4 * pane.s)

                Row {
                    spacing: pane.gap

                    Badge {
                        objectName: "conditionBadge"
                        label: condition.modelData.type + (condition.modelData.status === "True" ? "" : " · " + condition.modelData.status)
                        filled: condition.modelData.bad === true
                    }

                    Text {
                        anchors.verticalCenter: parent.verticalCenter
                        text: condition.modelData.reason || ""
                        textFormat: Text.PlainText
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(24 * pane.s)
                    }
                }

                Text {
                    width: parent.width
                    visible: condition.modelData.bad === true && text !== ""
                    text: condition.modelData.message || ""
                    wrapMode: Text.Wrap
                    textFormat: Text.PlainText
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(24 * pane.s)
                }
            }
        }

        Heading {
            text: "Spec"
            visible: pane.list("spec").length > 0
        }

        Facts {
            entries: pane.list("spec")
            prefix: "spec"
        }

        Heading {
            text: "Status"
            visible: pane.list("status").length > 0
        }

        Facts {
            entries: pane.list("status")
            prefix: "status"
        }

        Heading {
            text: "Events"
            visible: pane.list("events").length > 0 || (pane.info !== null && pane.info.eventsNote)
        }

        Repeater {
            model: pane.list("events")

            Column {
                id: event
                required property var modelData
                required property int index

                objectName: "event" + index
                width: content.width
                spacing: Math.round(4 * pane.s)

                Row {
                    spacing: pane.gap

                    Text {
                        anchors.verticalCenter: parent.verticalCenter
                        width: Math.round(80 * pane.s)
                        text: event.modelData.age
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(24 * pane.s)
                    }

                    Badge {
                        label: event.modelData.type
                        filled: event.modelData.type === "Warning"
                    }

                    Text {
                        anchors.verticalCenter: parent.verticalCenter
                        text: event.modelData.reason + (event.modelData.count > 1 ? "  ×" + event.modelData.count : "")
                        textFormat: Text.PlainText
                        font.family: "Noto Sans"
                        font.bold: true
                        font.pixelSize: Math.round(24 * pane.s)
                    }
                }

                Text {
                    objectName: "eventMessage"
                    width: parent.width
                    text: event.modelData.message
                    wrapMode: Text.Wrap
                    maximumLineCount: 3
                    elide: Text.ElideRight
                    textFormat: Text.PlainText
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(24 * pane.s)
                }
            }
        }

        Text {
            width: parent.width
            visible: text !== ""
            text: pane.info !== null && pane.info.eventsNote ? pane.info.eventsNote : ""
            wrapMode: Text.Wrap
            textFormat: Text.PlainText
            font.family: "Noto Sans"
            font.pixelSize: Math.round(24 * pane.s)
        }
    }
}
