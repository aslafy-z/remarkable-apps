import QtQuick 2.15

// An event or a firing alert: shape, reason, object and when. Compact rows
// fit on one line for the home page.
Item {
    id: row

    property real s: 1
    property var item: ({})
    property bool compact: false

    signal clicked

    height: body.implicitHeight + Math.round(20 * s)

    Rectangle {
        anchors.fill: parent
        color: area.armed ? "#dddddd" : "white"
    }

    Row {
        id: body
        y: Math.round(10 * row.s)
        width: parent.width
        spacing: Math.round(16 * row.s)

        Label {
            visible: row.compact
            s: row.s
            size: 22
            color: "#444444"
            width: Math.round(70 * row.s)
            text: row.item.time || ""
        }

        ShapeIcon {
            y: Math.round(4 * row.s)
            shape: row.item.shape || ""
            s: row.s * 0.9
        }

        Column {
            width: parent.width - Math.round((row.compact ? 130 : 150) * row.s) - (row.compact ? 0 : when.width)
            spacing: Math.round(2 * row.s)

            Flow {
                width: parent.width
                spacing: Math.round(10 * row.s)

                Label {
                    s: row.s
                    size: row.compact ? 24 : 26
                    font.bold: true
                    wrapMode: Text.NoWrap
                    text: row.item.reason || ""
                }
                Chip {
                    visible: !!row.item.talos && (row.item.object || "") !== ""
                    s: row.s * 0.8
                    talos: true
                    name: row.item.object || ""
                }
                Label {
                    visible: !row.item.talos
                    s: row.s
                    mono: true
                    size: row.compact ? 22 : 24
                    width: Math.min(implicitWidth, parent.width)
                    elide: Text.ElideMiddle
                    wrapMode: Text.NoWrap
                    text: row.item.object || ""
                }
            }

            Label {
                s: row.s
                width: parent.width
                size: row.compact ? 22 : 24
                maximumLineCount: row.compact ? 1 : 2
                elide: Text.ElideRight
                text: {
                    const parts = [row.item.message || ""];
                    if (row.item.count > 1)
                        parts.push("×" + row.item.count + (row.item.span ? " " + row.item.span : ""));
                    else if (row.item.span)
                        parts.push(row.item.span);
                    if (!row.compact && row.item.ns)
                        parts.push(row.item.ns);
                    return parts.filter(p => p !== "").join(" · ");
                }
            }
        }

        Label {
            id: when
            visible: !row.compact
            s: row.s
            size: 22
            color: "#444444"
            text: (row.item.time || "") + (row.item.source === "vmalert" ? "\nvmalert" : "")
            horizontalAlignment: Text.AlignRight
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
        enabled: !!row.item.kind
        onTapped: row.clicked()
    }
}
