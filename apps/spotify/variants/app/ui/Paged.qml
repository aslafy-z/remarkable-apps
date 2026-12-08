import QtQuick 2.15

// A vertical page that turns by whole screens: no scrolling follows the
// finger, which would leave trails on e-ink. A bar on the right edge
// shows where the view is.
Item {
    id: paged

    property real s: 1
    default property alias content: column.data
    property real offset: 0
    readonly property real step: Math.max(100, height - Math.round(120 * s))
    readonly property real maxOffset: Math.max(0, column.height - height)
    readonly property bool atEnd: offset >= maxOffset - 1
    readonly property alias contentHeight: column.height

    // Emitted when a turn forward hits the end, to load more.
    signal reachedEnd

    // Turns by n screens, snapped so that a block cut at the bottom edge
    // starts the next screen; reports whether the view moved.
    function turn(n) {
        let next = offset + n * step;
        if (n === 1)
            next = snapForward();
        else if (n === -1)
            next = snapBack();
        // Forward may pass maxOffset to keep a block whole at the top;
        // the screen then ends with blank space.
        const limit = n > 0 && next > maxOffset ? Math.min(next, column.height - Math.round(200 * s)) : maxOffset;
        next = Math.max(0, Math.min(Math.max(limit, maxOffset), next));
        if (n > 0 && next >= maxOffset - 1)
            reachedEnd();
        if (next === offset)
            return false;
        offset = next;
        return true;
    }

    // The first block that does not fit entirely, if it fits on a screen.
    function snapForward() {
        const limit = offset + height;
        for (let i = 0; i < column.children.length; i++) {
            const c = column.children[i];
            if (!c.visible || c.height <= 0)
                continue;
            if (c.y + c.height > limit + 1) {
                if (c.y > offset + 1 && c.height < height)
                    return c.y;
                return offset + step;
            }
        }
        return offset + step;
    }

    // The block that will sit at the bottom stays whole: start at the
    // first block whose top is at most one screen above.
    function snapBack() {
        const target = offset - height;
        if (target <= 0)
            return 0;
        for (let i = 0; i < column.children.length; i++) {
            const c = column.children[i];
            if (!c.visible || c.height <= 0)
                continue;
            if (c.y >= target)
                return c.y < offset ? c.y : offset - step;
        }
        return offset - step;
    }

    function reset() {
        offset = 0;
    }

    clip: true
    onMaxOffsetChanged: {
        if (offset > 0 && offset > column.height - Math.round(200 * s))
            offset = maxOffset;
    }

    Column {
        id: column
        y: -paged.offset
        width: parent.width
    }

    Rectangle {
        objectName: "scrollBar"
        visible: paged.maxOffset > 0
        anchors.right: parent.right
        anchors.rightMargin: Math.round(4 * paged.s)
        y: Math.min(paged.height - height, paged.height * paged.offset / column.height)
        width: Math.round(8 * paged.s)
        height: Math.max(Math.round(40 * paged.s), paged.height * paged.height / column.height)
        radius: width / 2
        color: "#808080"
    }
}
