pragma ComponentBehavior: Bound
import QtQuick 2.15

// The home page: the state of the cluster at a glance. Counts of the main
// kinds, the alerts, the pods by status and the latest warnings; each of
// them opens the list it summarises.
Item {
    id: home

    // Layout scale, see main.qml.
    property real s: 1
    property string ctx: ""
    property var tiles: []
    property var podStates: []
    property var warnings: []
    // Alert counts (firing, critical, pending, silenced, error), or null.
    property var alerts: null
    property string time: ""
    // The summary is the copy kept on the tablet: the cluster cannot be
    // reached.
    property bool offline: false
    property bool busy: false
    property string error: ""
    // The incident briefing and, per incident, the object a tap opens.
    property var brief: null
    property var briefTargets: []

    readonly property int margin: Math.round(40 * s)
    readonly property int gap: Math.round(16 * s)
    readonly property bool loaded: tiles.length > 0
    readonly property bool alerting: alerts !== null && !alerts.error && alerts.firing > 0
    readonly property int podTotal: {
        let total = 0;
        for (const st of podStates)
            total += st.count;
        return total;
    }

    signal briefOpened(var target)
    signal tileOpened(var tile)
    signal stateOpened(var podState)
    signal warningOpened(var warning)
    signal contextRequested
    signal alertsRequested
    signal browseRequested
    signal refreshRequested
    signal closeRequested

    Item {
        id: pane
        anchors.left: parent.left
        anchors.right: rail.left
        height: parent.height
        clip: true

        Item {
            id: header
            width: parent.width
            height: Math.round(120 * home.s)

            Logo {
                id: logo
                x: home.margin
                anchors.verticalCenter: parent.verticalCenter
                width: Math.round(72 * home.s)
                height: width
            }

            Column {
                anchors.left: logo.right
                anchors.leftMargin: Math.round(24 * home.s)
                anchors.right: parent.right
                anchors.rightMargin: home.margin
                anchors.verticalCenter: parent.verticalCenter

                Text {
                    width: parent.width
                    text: home.ctx === "" ? "Cluster" : home.ctx
                    elide: Text.ElideRight
                    textFormat: Text.PlainText
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round(44 * home.s)
                }

                Text {
                    objectName: "homeSync"
                    width: parent.width
                    text: home.time === "" ? "Cluster overview" : (home.offline ? "Offline · synced " : "Cluster overview · synced ") + home.time
                    elide: Text.ElideRight
                    font.bold: home.offline
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(24 * home.s)
                }
            }

            Rectangle {
                anchors.bottom: parent.bottom
                width: parent.width
                height: Math.max(2, Math.round(3 * home.s))
                color: "black"
            }
        }

        Column {
            anchors.top: header.bottom
            anchors.topMargin: Math.round(32 * home.s)
            x: home.margin
            width: parent.width - 2 * home.margin
            spacing: Math.round(28 * home.s)
            visible: home.loaded && home.error === ""

            Brief {
                objectName: "brief"
                width: parent.width
                s: home.s
                model: home.brief
                targets: home.briefTargets
                onOpened: target => home.briefOpened(target)
            }

            Grid {
                id: grid
                columns: 3
                spacing: home.gap

                Repeater {
                    model: home.tiles

                    Rectangle {
                        id: tile
                        required property var modelData
                        readonly property bool failed: modelData.error !== undefined && modelData.error !== ""
                        readonly property bool inverted: tileArea.armed

                        objectName: "tile-" + modelData.key
                        width: Math.floor((grid.parent.width - 2 * home.gap) / 3)
                        height: Math.round(210 * home.s)
                        radius: Math.round(28 * home.s)
                        color: inverted ? "black" : "white"
                        border.color: "black"
                        border.width: Math.max(2, Math.round(3 * home.s))

                        Column {
                            x: Math.round(28 * home.s)
                            width: parent.width - 2 * x
                            anchors.verticalCenter: parent.verticalCenter
                            spacing: Math.round(2 * home.s)

                            Text {
                                width: parent.width
                                text: tile.modelData.label
                                color: tile.inverted ? "white" : "black"
                                elide: Text.ElideRight
                                font.family: "Noto Sans"
                                font.pixelSize: Math.round(26 * home.s)
                            }

                            Text {
                                objectName: "tileTotal"
                                text: tile.failed ? "–" : tile.modelData.total
                                color: tile.inverted ? "white" : "black"
                                font.family: "Noto Sans"
                                font.bold: true
                                font.pixelSize: Math.round(68 * home.s)
                            }

                            Rectangle {
                                readonly property bool alarm: !tile.failed && tile.modelData.bad > 0

                                width: Math.min(parent.width, tileBad.implicitWidth + (alarm ? Math.round(32 * home.s) : 0))
                                height: Math.round(42 * home.s)
                                radius: height / 2
                                color: alarm !== tile.inverted ? "black" : "white"

                                Text {
                                    id: tileBad
                                    objectName: "tileBad"
                                    anchors.verticalCenter: parent.verticalCenter
                                    x: parent.alarm ? Math.round(16 * home.s) : 0
                                    width: Math.min(implicitWidth, tile.width - Math.round(88 * home.s))
                                    text: tile.failed ? tile.modelData.error : (tile.modelData.bad > 0 ? tile.modelData.bad + (tile.modelData.bad === 1 ? " problem" : " problems") : "all good")
                                    color: parent.alarm !== tile.inverted ? "white" : "black"
                                    elide: Text.ElideRight
                                    textFormat: Text.PlainText
                                    font.family: "Noto Sans"
                                    font.bold: parent.alarm
                                    font.pixelSize: Math.round(22 * home.s)
                                }
                            }
                        }

                        TapArea {
                            id: tileArea
                            anchors.fill: parent
                            slop: Math.round(40 * home.s)
                            onTapped: home.tileOpened(tile.modelData)
                        }
                    }
                }
            }

            // Filled while alerts fire.
            Rectangle {
                id: alertBanner
                objectName: "alertBanner"
                readonly property bool inverted: alertArea.armed !== home.alerting

                width: parent.width
                height: Math.round(104 * home.s)
                radius: Math.round(28 * home.s)
                visible: home.alerts !== null
                color: inverted ? "black" : "white"
                border.color: "black"
                border.width: Math.max(2, Math.round(3 * home.s))

                Text {
                    id: alertCount
                    objectName: "alertCount"
                    x: Math.round(28 * home.s)
                    anchors.verticalCenter: parent.verticalCenter
                    text: home.alerts === null || home.alerts.error ? "Alerts" : home.alerts.firing + (home.alerts.firing === 1 ? " alert firing" : " alerts firing")
                    color: alertBanner.inverted ? "white" : "black"
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round(36 * home.s)
                }

                Text {
                    objectName: "alertBreakdown"
                    anchors.left: alertCount.right
                    anchors.leftMargin: home.gap
                    anchors.right: parent.right
                    anchors.rightMargin: Math.round(28 * home.s)
                    anchors.verticalCenter: parent.verticalCenter
                    horizontalAlignment: Text.AlignRight
                    text: {
                        const a = home.alerts;
                        if (a === null)
                            return "";
                        if (a.error)
                            return a.error;
                        const parts = [];
                        if (a.critical > 0)
                            parts.push(a.critical + " critical");
                        parts.push(a.pending + " pending");
                        parts.push(a.silenced + " silenced or inhibited");
                        return parts.join(" · ");
                    }
                    color: alertBanner.inverted ? "white" : "black"
                    elide: Text.ElideRight
                    textFormat: Text.PlainText
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(26 * home.s)
                }

                TapArea {
                    id: alertArea
                    anchors.fill: parent
                    slop: Math.round(40 * home.s)
                    onTapped: home.alertsRequested()
                }
            }

            Text {
                text: "Pods by status"
                visible: home.podStates.length > 0
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(30 * home.s)
            }

            Column {
                width: parent.width

                Repeater {
                    model: home.podStates.slice(0, 6)

                    Item {
                        id: stateRow
                        required property var modelData
                        readonly property bool alarm: modelData.bad === true

                        objectName: "state-" + modelData.status
                        width: parent.width
                        height: Math.round(64 * home.s)

                        Rectangle {
                            anchors.fill: parent
                            radius: Math.round(12 * home.s)
                            color: "black"
                            visible: stateArea.armed
                        }

                        Text {
                            id: stateName
                            x: Math.round(8 * home.s)
                            width: Math.round(330 * home.s)
                            anchors.verticalCenter: parent.verticalCenter
                            text: stateRow.modelData.status
                            color: stateArea.armed ? "white" : "black"
                            elide: Text.ElideRight
                            textFormat: Text.PlainText
                            font.family: "Noto Sans"
                            font.bold: stateRow.alarm
                            font.pixelSize: Math.round(26 * home.s)
                        }

                        // Share of the pods in this status: filled when it
                        // needs attention, hatched grey otherwise.
                        Item {
                            id: track
                            anchors.left: stateName.right
                            anchors.leftMargin: home.gap
                            anchors.right: stateCount.left
                            anchors.rightMargin: home.gap
                            anchors.verticalCenter: parent.verticalCenter
                            height: Math.round(26 * home.s)

                            Rectangle {
                                width: Math.max(height, track.width * stateRow.modelData.count / Math.max(1, home.podTotal))
                                height: parent.height
                                radius: height / 2
                                color: stateRow.alarm ? (stateArea.armed ? "white" : "black") : "#9a9a9a"
                                border.color: stateArea.armed ? "white" : "black"
                                border.width: Math.max(1, Math.round(2 * home.s))
                            }
                        }

                        Text {
                            id: stateCount
                            objectName: "stateCount"
                            anchors.right: parent.right
                            anchors.rightMargin: Math.round(8 * home.s)
                            anchors.verticalCenter: parent.verticalCenter
                            width: Math.round(90 * home.s)
                            horizontalAlignment: Text.AlignRight
                            text: stateRow.modelData.count
                            color: stateArea.armed ? "white" : "black"
                            font.family: "Noto Sans"
                            font.bold: true
                            font.pixelSize: Math.round(26 * home.s)
                        }

                        TapArea {
                            id: stateArea
                            anchors.fill: parent
                            slop: Math.round(40 * home.s)
                            onTapped: home.stateOpened(stateRow.modelData)
                        }
                    }
                }
            }

            Text {
                text: home.warnings.length > 0 ? "Latest warnings" : "No warning events."
                font.family: "Noto Sans"
                font.bold: home.warnings.length > 0
                font.pixelSize: Math.round(30 * home.s)
            }

            Column {
                width: parent.width

                Repeater {
                    model: home.warnings

                    Item {
                        id: warning
                        required property var modelData
                        required property int index

                        objectName: "warning" + index
                        width: parent.width
                        height: Math.round(100 * home.s)

                        Rectangle {
                            anchors.fill: parent
                            radius: Math.round(12 * home.s)
                            color: "black"
                            visible: warningArea.armed
                        }

                        Column {
                            x: Math.round(8 * home.s)
                            width: parent.width - 2 * x
                            anchors.verticalCenter: parent.verticalCenter
                            spacing: Math.round(4 * home.s)

                            Item {
                                width: parent.width
                                height: warningTitle.implicitHeight

                                Text {
                                    id: warningTitle
                                    objectName: "warningTitle"
                                    anchors.left: parent.left
                                    anchors.right: warningAge.left
                                    anchors.rightMargin: home.gap
                                    text: warning.modelData.title
                                    color: warningArea.armed ? "white" : "black"
                                    elide: Text.ElideMiddle
                                    textFormat: Text.PlainText
                                    font.family: "Noto Sans"
                                    font.bold: true
                                    font.pixelSize: Math.round(28 * home.s)
                                }

                                Text {
                                    id: warningAge
                                    anchors.right: parent.right
                                    text: warning.modelData.age
                                    color: warningArea.armed ? "white" : "black"
                                    font.family: "Noto Sans"
                                    font.pixelSize: Math.round(24 * home.s)
                                }
                            }

                            Text {
                                width: parent.width
                                text: (warning.modelData.ns ? warning.modelData.ns + " · " : "") + warning.modelData.reason + " · " + warning.modelData.message
                                color: warningArea.armed ? "white" : "black"
                                elide: Text.ElideRight
                                textFormat: Text.PlainText
                                font.family: "Noto Sans"
                                font.pixelSize: Math.round(24 * home.s)
                            }
                        }

                        Rectangle {
                            anchors.bottom: parent.bottom
                            width: parent.width
                            height: 1
                            color: "black"
                        }

                        TapArea {
                            id: warningArea
                            anchors.fill: parent
                            slop: Math.round(40 * home.s)
                            onTapped: home.warningOpened(warning.modelData)
                        }
                    }
                }
            }
        }

        Column {
            anchors.centerIn: parent
            width: parent.width - 4 * home.margin
            spacing: Math.round(40 * home.s)
            visible: status.text !== ""

            Text {
                id: status
                objectName: "homeStatus"
                width: parent.width
                horizontalAlignment: Text.AlignHCenter
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
                text: {
                    if (home.error !== "")
                        return home.error;
                    return home.busy && !home.loaded ? "Loading…" : "";
                }
                font.family: "Noto Sans"
                font.pixelSize: Math.round(36 * home.s)
            }

            KButton {
                objectName: "homeRetry"
                anchors.horizontalCenter: parent.horizontalCenter
                s: home.s
                text: "Retry"
                visible: home.error !== ""
                onClicked: home.refreshRequested()
            }
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: home.s

        RailButton {
            objectName: "homeCtx"
            s: home.s
            caption: "Context"
            value: home.ctx
            enabled: home.ctx !== ""
            onClicked: home.contextRequested()
        }

        RailButton {
            objectName: "alertsButton"
            s: home.s
            caption: "Alerts"
            value: home.alerts === null || home.alerts.error ? "–" : home.alerts.firing + " firing"
            selected: home.alerting
            enabled: home.ctx !== ""
            onClicked: home.alertsRequested()
        }

        RailButton {
            objectName: "browseButton"
            s: home.s
            text: "Browse"
            enabled: home.ctx !== ""
            onClicked: home.browseRequested()
        }

        RailButton {
            objectName: "homeRefresh"
            s: home.s
            text: "Refresh"
            onClicked: home.refreshRequested()
        }

        RailButton {
            objectName: "homeClose"
            s: home.s
            text: "Close"
            onClicked: home.closeRequested()
        }
    }
}
