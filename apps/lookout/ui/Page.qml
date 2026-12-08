import QtQuick 2.15

// Scrolling content that never follows the finger: it jumps by a drag's
// distance or by a page, once, which suits e-ink.
Flickable {
    id: page

    property real s: 1
    property real margin: Math.round(32 * s)
    default property alias content: column.data
    property alias spacing: column.spacing

    readonly property bool canUp: contentY > 1
    readonly property bool canDown: contentY + height < contentHeight - 1

    interactive: false
    clip: true
    contentWidth: width
    contentHeight: column.implicitHeight + Math.round(40 * s)

    function scrollBy(distance) {
        const max = Math.max(0, contentHeight - height);
        contentY = Math.max(0, Math.min(max, contentY + distance));
    }

    function pageDown() {
        if (!canDown)
            return false;
        scrollBy(height * 0.9);
        return true;
    }

    function pageUp() {
        if (!canUp)
            return false;
        scrollBy(-height * 0.9);
        return true;
    }

    Column {
        id: column
        x: page.margin
        width: page.width - 2 * page.margin
        spacing: Math.round(20 * page.s)
    }
}
