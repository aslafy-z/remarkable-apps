pragma ComponentBehavior: Bound
import QtQuick 2.15

// One page of a list, as fetched: the backend pages, so a page is exactly
// what fits on the screen and turning it asks for the next one.
Item {
    id: list

    // Layout scale, see main.qml.
    property real s: 1
    property string title: ""
    property string subtitle: ""
    // The subtitle is the backend's note, a sentence: cut at its end.
    property bool noted: false
    property var items: []
    property int page: 1
    property bool more: false
    property int total: 0
    property bool busy: false
    property string error: ""
    property string empty: "Nothing here."
    // See TitleBar.sync.
    property string sync: ""
    // Offline: which rows open a stored document, by row key.
    property bool offline: false
    property var avail: ({})
    // Bookmarked rows, by row key.
    property var kept: ({})

    readonly property int rowHeight: Math.round(112 * s)
    // Rows that fit under the title bar; the page size asked of GitHub.
    readonly property int rowsFit: Math.max(1, Math.floor((height - bar.height - Math.round(16 * s)) / rowHeight))

    signal opened(var item)
    signal held(var item)

    TitleBar {
        id: bar
        width: parent.width
        s: list.s
        title: list.title
        subtitle: list.subtitle
        subtitleElide: list.noted ? Text.ElideRight : Text.ElideMiddle
        sync: list.busy ? "" : list.sync
        aside: {
            if (list.busy)
                return "Loading…";
            let pages = "Page " + list.page;
            if (list.total > 0)
                pages += " / " + Math.max(1, Math.ceil(Math.min(list.total, 1000) / list.rowsFit));
            return pages;
        }
    }

    Column {
        id: rows
        anchors.top: bar.bottom
        anchors.topMargin: Math.round(8 * list.s)
        width: parent.width

        Repeater {
            model: list.items

            EntryRow {
                required property var modelData
                required property int index
                objectName: "row-" + index
                width: rows.width
                s: list.s
                item: modelData
                missing: list.offline && list.avail !== undefined && list.avail[modelData.key] === false
                kept: list.kept !== undefined && list.kept[modelData.key] === true
                onTapped: list.opened(modelData)
                onHeld: list.held(modelData)
            }
        }
    }

    Text {
        objectName: "listStatus"
        anchors.centerIn: parent
        width: parent.width - Math.round(120 * list.s)
        horizontalAlignment: Text.AlignHCenter
        wrapMode: Text.Wrap
        textFormat: Text.PlainText
        visible: text !== ""
        text: {
            if (list.error !== "")
                return list.error;
            if (list.busy && list.items.length === 0)
                return "Loading…";
            if (!list.busy && list.items.length === 0)
                return list.empty;
            return "";
        }
        font.family: "Noto Sans"
        font.pixelSize: Math.round(34 * list.s)
    }
}
