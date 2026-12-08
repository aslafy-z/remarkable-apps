import QtQuick 2.15

// One object in a list: its kind, its shape, its name with the searched
// part underlined, and a short summary.
Item {
    id: row

    property real s: 1
    property var item: ({})
    property string match: ""
    property string meta: ""

    signal clicked

    height: Math.round(96 * s)

    function highlighted(n) {
        if (match === "")
            return n;
        const i = n.toLowerCase().indexOf(match.toLowerCase());
        if (i < 0)
            return n;
        return n.slice(0, i) + "<u><b>" + n.slice(i, i + match.length) + "</b></u>" + n.slice(i + match.length);
    }

    Rectangle {
        anchors.fill: parent
        color: area.armed ? "#dddddd" : "white"
    }

    Label {
        id: kindLabel
        anchors.verticalCenter: parent.verticalCenter
        width: Math.round(100 * row.s)
        s: row.s
        size: 20
        color: "#444444"
        text: row.item.kind || ""
        elide: Text.ElideRight
        wrapMode: Text.NoWrap
    }

    ShapeIcon {
        id: icon
        anchors.left: kindLabel.right
        anchors.verticalCenter: parent.verticalCenter
        shape: row.item.shape || ""
        s: row.s * 0.9
    }

    Column {
        anchors.left: icon.right
        anchors.leftMargin: Math.round(16 * row.s)
        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter

        Text {
            width: parent.width
            text: row.highlighted(row.item.name || "")
            textFormat: Text.StyledText
            elide: Text.ElideMiddle
            font.family: "Noto Mono"
            font.pixelSize: Math.round(28 * row.s)
        }
        Label {
            width: parent.width
            s: row.s
            size: 22
            wrapMode: Text.NoWrap
            elide: Text.ElideRight
            color: "#333333"
            text: [row.item.ns || "", row.item.summary || "", row.meta].filter(p => p !== "").join(" · ")
        }
    }

    Rectangle {
        anchors.bottom: parent.bottom
        width: parent.width
        height: Math.max(1, Math.round(2 * row.s))
        color: "#cccccc"
    }

    TapArea {
        id: area
        anchors.fill: parent
        onTapped: row.clicked()
    }
}
