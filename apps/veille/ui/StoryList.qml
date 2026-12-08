pragma ComponentBehavior: Bound
import QtQuick 2.15
import "Fmt.js" as Fmt

// A paged list of stories: La Une (grouped by section), a section, or "À
// lire". Pages are computed once per list: section headers (56 px) and
// two-line rows (92 px) fill the body greedily; a header never ends a
// page and is repeated, marked "(suite)", on the page that continues it.
Item {
    id: list

    property real s: 1
    // "une", "section" or "saved".
    property string mode: "une"
    property string title: ""
    property string context: ""
    property bool contextBold: false
    property string sync: ""
    property bool syncBold: false
    property string readiness: ""
    property bool readinessBold: false
    property string message: ""
    property string emptyText: ""
    property string emptyDetail: ""
    // Entries: {kind: "header", section, label, right} or {kind: "row", row}.
    property var entries: []
    property bool offline: false
    property bool syncing: false
    property int savedCount: 0
    property string statusValue: ""
    property string sectionLabel: ""
    property int page: 0
    property real nowMs: Date.now()

    readonly property int bodyHeight: Math.round(1736 * s)
    readonly property int headerHeight: Math.round(56 * s)
    readonly property int rowHeight: Math.round(92 * s)
    readonly property var pages: paginate(entries)
    readonly property int pageCount: Math.max(1, pages.length)
    readonly property var current: pages.length > 0 ? pages[Math.min(page, pages.length - 1)] : []

    signal openStory(var row)
    signal openDiscussion(var row)
    signal rowMenu(var row)
    signal openSection(string section)
    signal backRequested
    signal closeRequested
    signal refreshRequested
    signal sectionPickerRequested
    signal savedRequested
    signal sourcesRequested
    signal statusRequested

    onPageCountChanged: {
        if (page >= pageCount)
            page = pageCount - 1;
    }

    function paginate(items) {
        const out = [];
        let cur = [];
        let used = 0;
        let lastHeader = null;
        for (let i = 0; i < items.length; i++) {
            const it = items[i];
            if (it.kind === "header") {
                // A header needs room for itself and one row.
                if (used + headerHeight + rowHeight > bodyHeight && cur.length > 0) {
                    out.push(cur);
                    cur = [];
                    used = 0;
                }
                cur.push(it);
                used += headerHeight;
                lastHeader = it;
                continue;
            }
            if (used + rowHeight > bodyHeight) {
                out.push(cur);
                cur = [];
                used = 0;
                if (lastHeader) {
                    cur.push(Object.assign({}, lastHeader, { label: lastHeader.label + " (suite)" }));
                    used += headerHeight;
                }
            }
            cur.push(it);
            used += rowHeight;
        }
        if (cur.length > 0)
            out.push(cur);
        return out;
    }

    function nextPage() {
        if (page + 1 < pageCount)
            page += 1;
    }

    function previousPage() {
        if (page > 0)
            page -= 1;
    }

    function swipe(direction) {
        if (direction === "left" || direction === "up")
            nextPage();
        else if (direction === "right" && page === 0 && mode !== "une")
            backRequested();
        else
            previousPage();
    }

    Header {
        objectName: "listHeader"
        s: list.s
        title: list.title
        context: list.context
        contextBold: list.contextBold
        sync: list.sync
        syncBold: list.syncBold
        readiness: list.readiness
        readinessBold: list.readinessBold
    }

    Item {
        id: body
        y: Math.round(96 * list.s)
        width: Math.round(1204 * list.s)
        height: list.bodyHeight

        TapArea {
            anchors.fill: parent
            s: list.s
            onSwiped: direction => list.swipe(direction)
        }

        Column {
            Repeater {
                model: list.current

                Loader {
                    id: entryLoader
                    required property var modelData
                    width: Math.round(1204 * list.s)
                    sourceComponent: modelData.kind === "header" ? headerComponent : rowComponent

                    Component {
                        id: headerComponent
                        SectionHeader {
                            s: list.s
                            width: Math.round(1204 * list.s)
                            label: entryLoader.modelData.label
                            count: entryLoader.modelData.right || ""
                            tappable: list.mode === "une"
                            onTapped: list.openSection(entryLoader.modelData.section)
                            onSwiped: direction => list.swipe(direction)
                        }
                    }

                    Component {
                        id: rowComponent
                        StoryRow {
                            s: list.s
                            width: Math.round(1204 * list.s)
                            entry: entryLoader.modelData.row
                            offline: list.offline
                            showDay: list.mode !== "une"
                            savedList: list.mode === "saved"
                            nowMs: list.nowMs
                            onTapped: list.openStory(entryLoader.modelData.row)
                            onMetaTapped: list.openDiscussion(entryLoader.modelData.row)
                            onHeld: list.rowMenu(entryLoader.modelData.row)
                            onSwiped: direction => list.swipe(direction)
                        }
                    }
                }
            }
        }

        Column {
            objectName: "emptyState"
            anchors.centerIn: parent
            width: Math.round(1000 * list.s)
            visible: list.entries.length === 0
            spacing: Math.round(16 * list.s)

            Text {
                width: parent.width
                horizontalAlignment: Text.AlignHCenter
                wrapMode: Text.Wrap
                text: list.emptyText
                textFormat: Text.PlainText
                font.family: "Noto Sans"
                font.pixelSize: Math.round(30 * list.s)
            }

            Text {
                width: parent.width
                horizontalAlignment: Text.AlignHCenter
                wrapMode: Text.Wrap
                text: list.emptyDetail
                textFormat: Text.PlainText
                color: "#555555"
                font.family: "Noto Sans"
                font.pixelSize: Math.round(24 * list.s)
            }
        }
    }

    Footer {
        y: Math.round(1832 * list.s)
        s: list.s
        message: list.message
        page: (list.page + 1) + " / " + list.pageCount
    }

    Rail {
        anchors.right: parent.right
        height: parent.height
        s: list.s

        RailButton {
            objectName: "statusButton"
            s: list.s
            visible: list.mode === "une"
            caption: "État"
            text: list.statusValue
            onClicked: list.statusRequested()
        }

        RailButton {
            objectName: "sourcesButton"
            s: list.s
            visible: list.mode === "une"
            text: "Sources"
            onClicked: list.sourcesRequested()
        }

        RailButton {
            objectName: "refreshButton"
            s: list.s
            text: list.syncing ? "Synchro…" : "Actualiser"
            enabled: !list.syncing
            onClicked: list.refreshRequested()
        }

        RailButton {
            objectName: "sectionButton"
            s: list.s
            visible: list.mode !== "saved"
            caption: list.mode === "section" ? "Rubrique" : ""
            text: list.mode === "section" ? list.sectionLabel : "Rubriques"
            onClicked: list.sectionPickerRequested()
        }

        RailButton {
            objectName: "savedButton"
            s: list.s
            visible: list.mode !== "saved"
            caption: "À lire"
            text: String(list.savedCount)
            onClicked: list.savedRequested()
        }

        RailButton {
            objectName: "previousPage"
            s: list.s
            text: "Précédent"
            enabled: list.page > 0
            onClicked: list.previousPage()
        }

        RailButton {
            objectName: "nextPage"
            s: list.s
            text: "Suivant"
            enabled: list.page + 1 < list.pageCount
            onClicked: list.nextPage()
        }

        RailButton {
            objectName: "backButton"
            s: list.s
            text: "Retour"
            enabled: list.mode !== "une"
            onClicked: list.backRequested()
        }

        RailButton {
            objectName: "closeButton"
            s: list.s
            text: "Fermer"
            onClicked: list.closeRequested()
        }
    }
}
