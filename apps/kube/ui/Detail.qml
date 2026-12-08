pragma ComponentBehavior: Bound
import QtQuick 2.15

// One object: its overview, its YAML or the log of a pod. The overview is
// laid out in parts; YAML and logs are fixed-pitch text that moves by whole
// lines. The control column holds what can be opened from the object, the
// actions its kind allows, the tabs, the page buttons, Back and Close.
Item {
    id: detail

    // Layout scale, see main.qml.
    property real s: 1
    property string heading: ""
    property string name: ""
    // "info", "yaml" or "logs".
    property string tab: "info"
    // The "overview" event shown on the info tab, or null.
    property var info: null
    // Lines of the YAML or of the log.
    property var lines: []
    property bool busy: false
    property string error: ""
    property bool hasLogs: false
    property bool canDelete: false
    property bool canRestart: false
    property bool canScale: false
    // Lists that can be opened from the object, as the backend names them.
    property var related: []
    property var containers: []
    property string container: ""
    property bool previous: false
    property bool follow: false
    property string notice: ""
    // Index of the first line of text on screen.
    property int firstLine: 0

    readonly property int margin: Math.round(40 * s)
    readonly property int lineHeight: Math.round(34 * s)
    readonly property bool textual: tab !== "info"
    // Characters per line and lines per page of the text area; the backend
    // wraps to the first, the pager cuts at the second.
    readonly property int cols: Math.max(20, Math.floor(body.width / (metrics.advanceWidth / 10)))
    readonly property int linesPerPage: Math.max(1, Math.floor(body.height / lineHeight))
    // Largest value of firstLine: the last line then sits at the bottom.
    readonly property int maxTop: Math.max(0, lines.length - linesPerPage)
    readonly property var visibleLines: lines.slice(firstLine, firstLine + linesPerPage)
    readonly property bool atStart: textual ? firstLine <= 0 : overview.scroll <= 0
    readonly property bool atEnd: textual ? firstLine >= maxTop : overview.scroll >= overview.maxScroll

    signal backRequested
    signal closeRequested
    signal tabRequested(string tab)
    signal refreshRequested
    signal retryRequested
    signal deleteRequested
    signal restartRequested
    signal scaleRequested
    signal containerRequested
    signal previousToggled
    signal followToggled
    signal relatedOpened(var target)
    signal containerOpened(string name)

    // Moves the text by a number of lines, forward when positive.
    function scrollBy(count) {
        firstLine = Math.max(0, Math.min(maxTop, firstLine + count));
    }

    // Follows a drag of some pixels, upwards when positive.
    function dragBy(distance) {
        if (textual)
            scrollBy(Math.round(distance / lineHeight));
        else
            overview.scrollBy(distance);
    }

    // Moves by one page, forward when direction is positive.
    function turn(direction) {
        const sign = direction > 0 ? 1 : -1;
        if (textual)
            scrollBy(sign * linesPerPage);
        else
            overview.scrollBy(sign * Math.round(body.height * 0.85));
    }

    function showStart() {
        firstLine = 0;
        overview.scroll = 0;
    }

    function showEnd() {
        firstLine = maxTop;
        overview.scroll = overview.maxScroll;
    }

    function position() {
        if (!textual || lines.length === 0)
            return "";
        return "Lines " + (firstLine + 1) + "–" + Math.min(lines.length, firstLine + linesPerPage) + " of " + lines.length;
    }

    TextMetrics {
        id: metrics
        font.family: "Noto Mono"
        font.pixelSize: Math.round(24 * detail.s)
        text: "MMMMMMMMMM"
    }

    Item {
        id: pane
        anchors.left: parent.left
        anchors.right: rail.left
        height: parent.height

        Item {
            id: header
            width: parent.width
            height: Math.round(120 * detail.s)

            Column {
                x: detail.margin
                width: parent.width - 2 * detail.margin
                anchors.verticalCenter: parent.verticalCenter

                Text {
                    objectName: "docNotice"
                    width: parent.width
                    text: detail.notice !== "" ? detail.notice : (detail.position() === "" ? detail.heading : detail.heading + " · " + detail.position())
                    elide: Text.ElideRight
                    textFormat: Text.PlainText
                    font.family: "Noto Sans"
                    font.bold: detail.notice !== ""
                    font.pixelSize: Math.round(24 * detail.s)
                }

                Text {
                    objectName: "docName"
                    width: parent.width
                    text: detail.name
                    elide: Text.ElideMiddle
                    textFormat: Text.PlainText
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round(44 * detail.s)
                }
            }

            Rectangle {
                anchors.bottom: parent.bottom
                width: parent.width
                height: Math.max(2, Math.round(3 * detail.s))
                color: "black"
            }
        }

        Item {
            id: body
            anchors.top: header.bottom
            anchors.bottom: parent.bottom
            anchors.bottomMargin: Math.round(16 * detail.s)
            x: detail.margin
            width: parent.width - 2 * detail.margin

            Overview {
                id: overview
                objectName: "overview"
                anchors.fill: parent
                s: detail.s
                info: detail.info
                visible: !detail.textual && detail.error === ""
                onContainerOpened: name => detail.containerOpened(name)
            }

            // One item per line of the page, so that the text never reflows.
            Column {
                id: sheet
                objectName: "docText"

                readonly property string text: detail.visibleLines.join("\n")

                y: Math.round(16 * detail.s)
                width: parent.width
                visible: detail.textual && detail.error === ""

                Repeater {
                    model: detail.linesPerPage

                    Text {
                        required property int index

                        objectName: "docLine" + index
                        width: sheet.width
                        height: detail.lineHeight
                        verticalAlignment: Text.AlignVCenter
                        textFormat: Text.PlainText
                        text: index < detail.visibleLines.length ? detail.visibleLines[index] : ""
                        font.family: "Noto Mono"
                        font.pixelSize: Math.round(24 * detail.s)
                    }
                }
            }

            Column {
                anchors.centerIn: parent
                width: parent.width - 2 * detail.margin
                spacing: Math.round(40 * detail.s)
                visible: status.text !== ""

                Text {
                    id: status
                    objectName: "docStatus"
                    width: parent.width
                    horizontalAlignment: Text.AlignHCenter
                    wrapMode: Text.Wrap
                    textFormat: Text.PlainText
                    text: {
                        if (detail.error !== "")
                            return detail.error;
                        const empty = detail.textual ? detail.lines.length === 0 : detail.info === null;
                        return detail.busy && empty ? "Loading…" : "";
                    }
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(36 * detail.s)
                }

                KButton {
                    objectName: "docRetry"
                    anchors.horizontalCenter: parent.horizontalCenter
                    s: detail.s
                    text: "Retry"
                    visible: detail.error !== ""
                    onClicked: detail.retryRequested()
                }
            }
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: detail.s

        Repeater {
            model: detail.related

            RailButton {
                required property var modelData
                required property int index

                objectName: "related" + index
                s: detail.s
                text: modelData.label
                visible: !detail.textual
                onClicked: detail.relatedOpened(modelData)
            }
        }

        RailButton {
            objectName: "containerButton"
            s: detail.s
            caption: "Container"
            value: detail.container
            visible: detail.tab === "logs"
            enabled: detail.containers.length > 1
            onClicked: detail.containerRequested()
        }

        RailButton {
            objectName: "previousButton"
            s: detail.s
            text: "Last run"
            visible: detail.tab === "logs"
            selected: detail.previous
            onClicked: detail.previousToggled()
        }

        RailButton {
            objectName: "followButton"
            s: detail.s
            text: "Follow"
            visible: detail.tab === "logs"
            selected: detail.follow
            onClicked: detail.followToggled()
        }

        RailButton {
            objectName: "deleteButton"
            s: detail.s
            text: "Delete"
            visible: detail.tab !== "logs" && detail.canDelete
            onClicked: detail.deleteRequested()
        }

        RailButton {
            objectName: "restartButton"
            s: detail.s
            text: "Restart"
            visible: detail.tab !== "logs" && detail.canRestart
            onClicked: detail.restartRequested()
        }

        RailButton {
            objectName: "scaleButton"
            s: detail.s
            text: "Scale"
            visible: detail.tab !== "logs" && detail.canScale
            onClicked: detail.scaleRequested()
        }

        RailButton {
            objectName: "tabInfo"
            s: detail.s
            text: "Info"
            selected: detail.tab === "info"
            onClicked: detail.tabRequested("info")
        }

        RailButton {
            objectName: "tabYaml"
            s: detail.s
            text: "YAML"
            selected: detail.tab === "yaml"
            onClicked: detail.tabRequested("yaml")
        }

        RailButton {
            objectName: "tabLogs"
            s: detail.s
            text: "Logs"
            visible: detail.hasLogs
            selected: detail.tab === "logs"
            onClicked: detail.tabRequested("logs")
        }

        RailButton {
            objectName: "docRefresh"
            s: detail.s
            text: "Refresh"
            onClicked: detail.refreshRequested()
        }

        RailButton {
            objectName: "docFirst"
            s: detail.s
            text: "Top"
            enabled: !detail.atStart
            onClicked: detail.showStart()
        }

        RailButton {
            objectName: "docPrevious"
            s: detail.s
            textSize: 44
            text: "↑"
            enabled: !detail.atStart
            onClicked: detail.turn(-1)
        }

        RailButton {
            objectName: "docNext"
            s: detail.s
            textSize: 44
            text: "↓"
            enabled: !detail.atEnd
            onClicked: detail.turn(1)
        }

        RailButton {
            objectName: "docLast"
            s: detail.s
            text: "End"
            enabled: !detail.atEnd
            onClicked: detail.showEnd()
        }

        RailButton {
            objectName: "backButton"
            s: detail.s
            text: "← Back"
            onClicked: detail.backRequested()
        }

        RailButton {
            objectName: "detailClose"
            s: detail.s
            text: "Close"
            onClicked: detail.closeRequested()
        }
    }
}
