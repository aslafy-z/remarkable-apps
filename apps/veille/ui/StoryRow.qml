import QtQuick 2.15
import "Fmt.js" as Fmt

// One story on two lines: title, then why it matters; source and signal
// badges in a right-aligned column. Read rows are gray; saved rows have a
// bar in the left gutter.
Item {
    id: row

    property real s: 1
    property var entry: ({})
    // The list is shown from the store: rows without a stored article say
    // so.
    property bool offline: false
    // Day after the source, for lists spanning several days.
    property bool showDay: false
    property real nowMs: Date.now()
    // In "À lire", the badge line shows the storage state.
    property bool savedList: false

    readonly property bool read: !!entry.read
    readonly property color ink: read || entry.hidden ? "#888888" : "black"

    signal tapped
    signal metaTapped
    signal held
    signal swiped(string direction)

    objectName: "row-" + (entry.id || "")
    height: Math.round(92 * s)

    Rectangle {
        objectName: "savedBar"
        visible: !!row.entry.saved && !row.savedList
        x: Math.round(10 * row.s)
        y: Math.round(10 * row.s)
        width: Math.round(8 * row.s)
        height: row.height - Math.round(20 * row.s)
        color: "black"
    }

    Text {
        id: title
        objectName: "rowTitle"
        x: Math.round(36 * row.s)
        y: Math.round(6 * row.s)
        width: Math.round(868 * row.s)
        text: row.entry.t || ""
        textFormat: Text.PlainText
        elide: Text.ElideRight
        color: row.ink
        font.family: "Noto Sans"
        font.bold: !row.read
        font.pixelSize: Math.round(28 * row.s)
    }

    Text {
        objectName: "rowWhy"
        x: title.x
        y: Math.round(50 * row.s)
        width: title.width
        text: row.entry.why ? row.entry.why : (row.entry.ex ? "« " + row.entry.ex + " »" : "")
        textFormat: Text.PlainText
        elide: Text.ElideRight
        color: row.read ? "#888888" : (row.entry.why ? "black" : "#555555")
        font.family: "Noto Serif"
        font.pixelSize: Math.round(23 * row.s)
    }

    Text {
        objectName: "rowSource"
        x: Math.round(920 * row.s)
        y: Math.round(8 * row.s)
        width: Math.round(260 * row.s)
        horizontalAlignment: Text.AlignRight
        elide: Text.ElideLeft
        textFormat: Text.PlainText
        readonly property string mark: row.entry.mark === "more" ? "noté : plus" : row.entry.mark === "less" ? "noté : moins" : row.entry.mark === "hide" ? "source masquée" : ""
        text: {
            if (mark !== "")
                return mark;
            let label = row.entry.src || "";
            if (row.savedList && row.entry.savedAt)
                return label + " · gardé " + (Fmt.day(row.entry.savedAt, row.nowMs) || "auj.");
            const d = row.showDay ? Fmt.day(row.entry.pub, row.nowMs) : "";
            return d !== "" ? label + " · " + d : label;
        }
        color: mark !== "" ? "black" : (row.read ? "#888888" : "#555555")
        font.bold: mark !== ""
        font.family: "Noto Sans"
        font.pixelSize: Math.round(21 * row.s)
    }

    Text {
        objectName: "rowBadges"
        x: Math.round(920 * row.s)
        y: Math.round(52 * row.s)
        width: Math.round(260 * row.s)
        horizontalAlignment: Text.AlignRight
        elide: Text.ElideLeft
        readonly property string storage: {
            if (row.savedList)
                return row.entry.stored === "ok" ? "stocké" : row.entry.stored === "fail" ? "<b>échec</b>" : "en attente";
            if (row.offline && row.entry.stored !== "ok")
                return "<b>non stocké</b>";
            return "";
        }
        textFormat: Text.StyledText
        text: storage !== "" ? storage : Fmt.badges(row.entry)
        color: row.read ? "#888888" : "black"
        font.family: "Noto Sans"
        font.pixelSize: Math.round(20 * row.s)
    }

    Rectangle {
        x: Math.round(36 * row.s)
        y: row.height - height
        width: Math.round(1144 * row.s)
        height: 1
        color: "#cccccc"
    }

    TapArea {
        objectName: "rowArea"
        anchors.fill: parent
        s: row.s
        onTapped: (x, y) => {
            if (x >= 910 * row.s)
                row.metaTapped();
            else
                row.tapped();
        }
        onLongPressed: row.held()
        onSwiped: direction => row.swiped(direction)
    }
}
