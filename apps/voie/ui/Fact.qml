import QtQuick 2.15

// A small caption over a value, for the dense grids of figures.
Column {
    id: fact

    property real s: 1
    property string caption: ""
    property string value: ""
    property int size: 30
    property bool strong: true

    spacing: Math.round(2 * s)

    Text {
        width: parent.width
        text: fact.caption
        elide: Text.ElideRight
        font.family: "Noto Sans"
        font.pixelSize: Math.round(22 * fact.s)
    }

    Text {
        width: parent.width
        text: fact.value
        elide: Text.ElideRight
        textFormat: Text.PlainText
        font.family: "Noto Sans"
        font.bold: fact.strong
        font.pixelSize: Math.round(fact.size * fact.s)
    }
}
