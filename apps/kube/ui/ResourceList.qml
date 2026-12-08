pragma ComponentBehavior: Bound
import QtQuick 2.15

// The list view: a title bar and the list one page at a time, and along the
// right edge the control column: where to go, what is listed (context,
// namespace, kind, filters), then the page buttons and Close.
Item {
    id: list

    // Layout scale, see main.qml.
    property real s: 1
    property string ctx: ""
    property string ns: ""
    property var kind: null
    property var columns: []
    property var rows: []
    property int offset: 0
    property int total: 0
    property int bad: 0
    property string time: ""
    // The rows are the copy kept on the tablet: the cluster cannot be
    // reached.
    property bool offline: false
    property bool busy: false
    property string error: ""
    property bool problems: false
    property bool auto: false
    property string notice: ""
    // What the list is narrowed to after a drill-down, such as
    // "Deployment web"; empty for a plain list.
    property string scopeLabel: ""
    // Part of a name the list is filtered on.
    property string filter: ""
    // The list was opened from an object, which Back returns to.
    property bool canGoBack: false

    readonly property int margin: Math.round(40 * s)
    readonly property int gap: Math.round(16 * s)
    readonly property int rowHeight: Math.round(112 * s)
    // Rows that fit on a page.
    readonly property int perPage: Math.max(1, Math.floor(body.height / rowHeight))
    readonly property bool namespaced: kind !== null && kind.namespaced
    readonly property bool hasPrevious: !busy && offset > 0
    readonly property bool hasNext: !busy && offset + perPage < total

    signal closeRequested
    signal homeRequested
    signal backRequested
    signal filterRequested
    // A row was pressed for a while.
    signal held(var row)
    signal contextRequested
    signal namespaceRequested
    signal kindRequested
    signal refreshRequested
    signal problemsToggled
    signal autoToggled
    signal retryRequested
    signal previousRequested
    signal nextRequested
    signal opened(var row)

    // Index of the column a row shows as its status badge, or -1: the
    // status when the kind has one, else how many replicas are ready.
    readonly property int statusColumn: {
        const wanted = kind !== null && kind.resource === "events" ? ["Type"] : ["Status", "Health Status", "Phase", "Ready"];
        for (const name of wanted) {
            const i = columns.indexOf(name);
            if (i >= 0)
                return i;
        }
        return -1;
    }
    // Index of the column shown at the right end of a row, or -1.
    readonly property int ageColumn: Math.max(columns.indexOf("Age"), columns.indexOf("Last Seen"))

    function cell(row, column) {
        const cells = row.cells || [];
        return column >= 0 && column < cells.length ? cells[column] : "";
    }

    // Second line of a row: the namespace when the list spans several, then
    // why the row is unhealthy when the backend found it, else the
    // remaining columns "kubectl get" would print.
    function describe(row) {
        const parts = [];
        if (list.ns === "" && row.ns)
            parts.push(row.ns);
        if (row.diag) {
            parts.push(row.diag);
            return parts.join(" · ");
        }
        const cells = row.cells || [];
        for (let i = 0; i < cells.length; i++) {
            if (cells[i] !== "" && i !== list.statusColumn && i !== list.ageColumn)
                parts.push(list.columns[i] + " " + cells[i]);
        }
        return parts.join(" · ");
    }

    function heading() {
        if (kind === null)
            return "";
        return kind.resource.charAt(0).toUpperCase() + kind.resource.slice(1);
    }

    function scope() {
        const parts = [];
        if (scopeLabel !== "")
            parts.push("of " + scopeLabel);
        parts.push(!namespaced ? "cluster-wide" : (ns === "" ? "all namespaces" : ns));
        if (filter !== "")
            parts.push("name has “" + filter + "”");
        if (ctx !== "")
            parts.push(ctx);
        return parts.join(" · ");
    }

    Item {
        id: pane
        anchors.left: parent.left
        anchors.right: rail.left
        height: parent.height

        Item {
            id: statusBar
            width: parent.width
            height: Math.round(120 * list.s)

            Logo {
                id: logo
                x: list.margin
                anchors.verticalCenter: parent.verticalCenter
                width: Math.round(72 * list.s)
                height: width
            }

            Column {
                anchors.left: logo.right
                anchors.leftMargin: Math.round(24 * list.s)
                anchors.right: counts.left
                anchors.rightMargin: list.gap
                anchors.verticalCenter: parent.verticalCenter

                Text {
                    objectName: "listTitle"
                    width: parent.width
                    text: list.heading()
                    elide: Text.ElideRight
                    textFormat: Text.PlainText
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round(44 * list.s)
                }

                Text {
                    objectName: "notice"
                    width: parent.width
                    text: list.notice !== "" ? list.notice : list.scope()
                    elide: Text.ElideRight
                    textFormat: Text.PlainText
                    font.family: "Noto Sans"
                    font.bold: list.notice !== ""
                    font.pixelSize: Math.round(24 * list.s)
                }
            }

            Row {
                id: counts
                anchors.right: parent.right
                anchors.rightMargin: list.margin
                anchors.verticalCenter: parent.verticalCenter
                spacing: Math.round(24 * list.s)
                visible: list.time !== ""

                Rectangle {
                    anchors.verticalCenter: parent.verticalCenter
                    width: problemCount.implicitWidth + Math.round(40 * list.s)
                    height: Math.round(52 * list.s)
                    radius: height / 2
                    color: "black"
                    visible: list.bad > 0

                    Text {
                        id: problemCount
                        anchors.centerIn: parent
                        text: list.bad + (list.bad === 1 ? " problem" : " problems")
                        color: "white"
                        font.family: "Noto Sans"
                        font.bold: true
                        font.pixelSize: Math.round(24 * list.s)
                    }
                }

                Column {
                    anchors.verticalCenter: parent.verticalCenter

                    Text {
                        anchors.right: parent.right
                        text: list.total + (list.total === 1 ? " item" : " items")
                        font.family: "Noto Sans"
                        font.bold: true
                        font.pixelSize: Math.round(30 * list.s)
                    }

                    Text {
                        objectName: "listSync"
                        anchors.right: parent.right
                        text: (list.offline ? "offline · synced " : "synced ") + list.time
                        font.bold: list.offline
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(22 * list.s)
                    }
                }
            }

            Rectangle {
                anchors.bottom: parent.bottom
                width: parent.width
                height: Math.max(2, Math.round(3 * list.s))
                color: "black"
            }
        }

        Item {
            id: body
            anchors.top: statusBar.bottom
            anchors.bottom: parent.bottom
            width: parent.width

            Column {
                width: parent.width

                Repeater {
                    model: list.rows

                    Item {
                        id: row
                        required property var modelData
                        required property int index

                        objectName: "row" + index
                        width: body.width
                        height: list.rowHeight

                        Rectangle {
                            anchors.fill: parent
                            color: "black"
                            visible: rowArea.armed
                        }

                        Rectangle {
                            objectName: "badMark"
                            x: Math.round(12 * list.s)
                            anchors.verticalCenter: parent.verticalCenter
                            width: Math.round(12 * list.s)
                            height: parent.height - Math.round(28 * list.s)
                            color: rowArea.armed ? "white" : "black"
                            visible: row.modelData.bad === true
                        }

                        Column {
                            x: list.margin
                            width: parent.width - 2 * list.margin
                            anchors.verticalCenter: parent.verticalCenter
                            spacing: Math.round(6 * list.s)

                            Item {
                                width: parent.width
                                height: Math.max(title.implicitHeight, badge.height)

                                Text {
                                    id: title
                                    objectName: "rowTitle"
                                    anchors.left: parent.left
                                    anchors.right: badge.visible ? badge.left : parent.right
                                    anchors.rightMargin: badge.visible ? list.gap : 0
                                    anchors.verticalCenter: parent.verticalCenter
                                    text: row.modelData.title || row.modelData.name
                                    color: rowArea.armed ? "white" : "black"
                                    elide: Text.ElideMiddle
                                    textFormat: Text.PlainText
                                    font.family: "Noto Sans"
                                    font.bold: true
                                    font.pixelSize: Math.round(32 * list.s)
                                }

                                // Outlined when all is well, filled when the row
                                // needs attention.
                                Rectangle {
                                    id: badge
                                    readonly property bool filled: (row.modelData.bad === true) !== rowArea.armed

                                    anchors.right: parent.right
                                    anchors.verticalCenter: parent.verticalCenter
                                    width: Math.min(badgeText.implicitWidth + Math.round(36 * list.s), Math.round(520 * list.s))
                                    height: Math.round(44 * list.s)
                                    radius: height / 2
                                    visible: badgeText.text !== ""
                                    color: filled ? "black" : "white"
                                    border.color: rowArea.armed ? "white" : "black"
                                    border.width: Math.max(1, Math.round(2 * list.s))

                                    Text {
                                        id: badgeText
                                        objectName: "rowStatus"
                                        anchors.centerIn: parent
                                        width: Math.min(implicitWidth, parent.width - Math.round(28 * list.s))
                                        text: list.cell(row.modelData, list.statusColumn)
                                        color: badge.filled ? "white" : "black"
                                        elide: Text.ElideRight
                                        textFormat: Text.PlainText
                                        font.family: "Noto Sans"
                                        font.bold: row.modelData.bad === true
                                        font.pixelSize: Math.round(22 * list.s)
                                    }
                                }
                            }

                            Item {
                                width: parent.width
                                height: age.implicitHeight

                                Text {
                                    objectName: "rowDetail"
                                    anchors.left: parent.left
                                    anchors.right: age.left
                                    anchors.rightMargin: list.gap
                                    text: list.describe(row.modelData)
                                    color: rowArea.armed ? "white" : "black"
                                    elide: Text.ElideRight
                                    textFormat: Text.PlainText
                                    font.family: "Noto Sans"
                                    font.italic: !!row.modelData.diag
                                    font.pixelSize: Math.round(24 * list.s)
                                }

                                Text {
                                    id: age
                                    objectName: "rowAge"
                                    anchors.right: parent.right
                                    text: list.cell(row.modelData, list.ageColumn)
                                    color: rowArea.armed ? "white" : "black"
                                    textFormat: Text.PlainText
                                    font.family: "Noto Sans"
                                    font.pixelSize: Math.round(24 * list.s)
                                }
                            }
                        }

                        Rectangle {
                            anchors.bottom: parent.bottom
                            x: list.margin
                            width: parent.width - 2 * list.margin
                            height: 1
                            color: "black"
                        }

                        TapArea {
                            id: rowArea
                            anchors.fill: parent
                            slop: Math.round(40 * list.s)
                            onTapped: list.opened(row.modelData)
                            onHeld: list.held(row.modelData)
                        }
                    }
                }
            }

            Column {
                anchors.centerIn: parent
                width: parent.width - 4 * list.margin
                spacing: Math.round(40 * list.s)
                visible: status.text !== ""

                Text {
                    id: status
                    objectName: "listStatus"
                    width: parent.width
                    horizontalAlignment: Text.AlignHCenter
                    wrapMode: Text.Wrap
                    textFormat: Text.PlainText
                    text: {
                        if (list.error !== "")
                            return list.error;
                        if (list.rows.length > 0)
                            return "";
                        if (list.busy)
                            return "Loading…";
                        return list.problems ? "No problems." : "Nothing here.";
                    }
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(36 * list.s)
                }

                KButton {
                    objectName: "retryButton"
                    anchors.horizontalCenter: parent.horizontalCenter
                    s: list.s
                    text: "Retry"
                    visible: list.error !== ""
                    onClicked: list.retryRequested()
                }
            }
        }

        Text {
            objectName: "pageLabel"
            anchors.right: parent.right
            anchors.rightMargin: list.margin
            anchors.bottom: parent.bottom
            anchors.bottomMargin: Math.round(8 * list.s)
            text: "Page " + (Math.floor(list.offset / list.perPage) + 1) + " / " + Math.max(1, Math.ceil(list.total / list.perPage))
            font.family: "Noto Sans"
            font.pixelSize: Math.round(22 * list.s)
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: list.s

        RailButton {
            objectName: "homeButton"
            s: list.s
            text: "Home"
            onClicked: list.homeRequested()
        }

        RailButton {
            objectName: "trailBack"
            s: list.s
            text: "← Back"
            visible: list.canGoBack
            onClicked: list.backRequested()
        }

        RailButton {
            objectName: "ctxButton"
            s: list.s
            caption: "Context"
            value: list.ctx
            onClicked: list.contextRequested()
        }

        RailButton {
            objectName: "nsButton"
            s: list.s
            caption: "Namespace"
            value: !list.namespaced ? "cluster" : (list.ns === "" ? "all" : list.ns)
            enabled: list.namespaced
            onClicked: list.namespaceRequested()
        }

        RailButton {
            objectName: "kindButton"
            s: list.s
            caption: "Kind"
            value: list.kind ? list.kind.resource : ""
            onClicked: list.kindRequested()
        }

        RailButton {
            objectName: "filterButton"
            s: list.s
            caption: list.filter === "" ? "" : "Filter"
            value: list.filter
            text: "Filter"
            selected: list.filter !== ""
            onClicked: list.filterRequested()
        }

        RailButton {
            objectName: "problemsButton"
            s: list.s
            text: "Problems"
            selected: list.problems
            onClicked: list.problemsToggled()
        }

        RailButton {
            objectName: "autoButton"
            s: list.s
            text: "Auto"
            selected: list.auto
            onClicked: list.autoToggled()
        }

        RailButton {
            objectName: "refreshButton"
            s: list.s
            text: "Refresh"
            onClicked: list.refreshRequested()
        }

        RailButton {
            objectName: "previousPage"
            s: list.s
            textSize: 44
            text: "↑"
            enabled: list.hasPrevious
            onClicked: list.previousRequested()
        }

        RailButton {
            objectName: "nextPage"
            s: list.s
            textSize: 44
            text: "↓"
            enabled: list.hasNext
            onClicked: list.nextRequested()
        }

        RailButton {
            objectName: "closeButton"
            s: list.s
            text: "Close"
            onClicked: list.closeRequested()
        }
    }
}
