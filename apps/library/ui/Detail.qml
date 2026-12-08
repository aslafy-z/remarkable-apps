import QtQuick 2.15

// Book panel under the list: cover, metadata, summary and the actions.
Rectangle {
    id: panel
    property real u: 1
    property var book: null
    property string cover: ""
    property string place: ""
    property string state_: ""
    property int shift: 0
    signal download(var format)
    signal byAuthor(string name)

    readonly property real pad: 24 * u
    readonly property bool scrollable: summary.implicitHeight > summaryBox.height
    readonly property int lineStep: Math.max(1, Math.floor(summaryBox.height / (31 * u)) - 1)

    function scroll(delta) {
        var max = Math.max(0, summary.implicitHeight - summaryBox.height);
        var y = Math.max(0, Math.min(max, -summary.y + delta * lineStep * 31 * u));
        summary.y = -y;
    }
    onBookChanged: summary.y = 0

    color: "white"
    Rectangle { width: parent.width; height: 3 * panel.u; color: "black" }

    readonly property var facts: {
        var b = book, out = [];
        if (!b) return out;
        if (b.series) out.push(["Series", b.series + (b.position ? "  #" + b.position : "")]);
        if (b.published) out.push(["Published", String(b.published).slice(0, 10)]);
        if (b.publisher) out.push(["Publisher", b.publisher]);
        if (b.language) out.push(["Language", b.language]);
        if (b.subjects && b.subjects.length) out.push(["Subjects", b.subjects.slice(0, 6).join(", ")]);
        var f = [];
        for (var i = 0; b.formats && i < b.formats.length; i++) f.push(b.formats[i].label);
        if (f.length) out.push(["Files", f.join(", ")]);
        return out;
    }
    readonly property var actions: {
        var b = book, out = [];
        if (!b) return out;
        for (var i = 0; b.formats && i < b.formats.length; i++) {
            var f = b.formats[i];
            var ok = f.type === "application/epub+zip" || f.type === "application/pdf";
            if (ok) out.push({ label: "Get " + f.label, format: f, main: true });
        }
        for (var j = 0; b.authors && j < Math.min(2, b.authors.length); j++)
            out.push({ label: "More by " + b.authors[j], author: b.authors[j] });
        return out;
    }

    Rectangle {
        id: coverBox
        x: panel.pad
        y: 24 * panel.u
        width: 300 * panel.u
        height: 450 * panel.u
        color: "white"
        border.width: 2 * panel.u
        border.color: "black"
        Image {
            anchors.fill: parent
            anchors.margins: 2 * panel.u
            fillMode: Image.PreserveAspectFit
            asynchronous: true
            cache: false
            source: panel.cover !== "" ? "file://" + panel.cover : ""
        }
        Text {
            anchors.centerIn: parent
            visible: panel.cover === ""
            text: panel.book && panel.book.cover ? "Loading cover…" : "No cover"
            color: "#555"
            font.family: "Noto Serif"
            font.italic: true
            font.pixelSize: 20 * panel.u
        }
    }

    Text {
        x: panel.pad
        y: coverBox.y + coverBox.height + 14 * panel.u
        width: coverBox.width
        wrapMode: Text.WordWrap
        text: panel.place
        color: "#333"
        font.family: "Noto Mono"
        font.pixelSize: 16 * panel.u
    }

    Column {
        id: info
        x: coverBox.x + coverBox.width + 30 * panel.u
        y: 20 * panel.u
        width: panel.width - x - panel.pad
        spacing: 6 * panel.u
        Text {
            width: parent.width
            wrapMode: Text.WordWrap
            maximumLineCount: 2
            elide: Text.ElideRight
            text: panel.book ? panel.book.title : ""
            color: "black"
            font.family: "Noto Serif"
            font.bold: true
            font.pixelSize: 34 * panel.u
        }
        Text {
            width: parent.width
            elide: Text.ElideRight
            text: panel.book && panel.book.authors ? panel.book.authors.join(", ") : ""
            color: "black"
            font.family: "Noto Sans"
            font.pixelSize: 24 * panel.u
        }
        Item { width: 1; height: 4 * panel.u }
        Repeater {
            model: panel.facts
            Item {
                width: info.width
                height: 34 * panel.u
                Text {
                    anchors.verticalCenter: parent.verticalCenter
                    text: modelData[0].toUpperCase()
                    color: "#333"
                    font.family: "Noto Mono"
                    font.pixelSize: 15 * panel.u
                    font.letterSpacing: 1 * panel.u
                }
                Text {
                    x: 150 * panel.u
                    width: parent.width - x
                    anchors.verticalCenter: parent.verticalCenter
                    elide: Text.ElideRight
                    text: modelData[1]
                    color: "black"
                    font.family: "Noto Sans"
                    font.pixelSize: 21 * panel.u
                }
                Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: "#bbb" }
            }
        }
        Text {
            width: parent.width
            visible: panel.state_ !== ""
            wrapMode: Text.WordWrap
            text: panel.state_
            color: "black"
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: 21 * panel.u
        }
    }

    Item {
        id: summaryBox
        x: info.x
        anchors.top: info.bottom
        anchors.topMargin: 14 * panel.u
        anchors.bottom: actionRow.top
        anchors.bottomMargin: 14 * panel.u
        width: info.width
        clip: true
        Text {
            id: summary
            width: parent.width
            wrapMode: Text.WordWrap
            lineHeightMode: Text.FixedHeight
            lineHeight: 31 * panel.u
            textFormat: Text.PlainText
            text: panel.book && panel.book.summary ? panel.book.summary : (panel.book ? "No summary." : "")
            color: "black"
            font.family: "Noto Serif"
            font.italic: !(panel.book && panel.book.summary)
            font.pixelSize: 22 * panel.u
        }
    }

    Flow {
        id: actionRow
        anchors.bottom: parent.bottom
        anchors.bottomMargin: 18 * panel.u
        x: panel.pad
        width: panel.width - 2 * panel.pad
        spacing: 10 * panel.u
        Repeater {
            model: panel.actions
            Btn {
                unit: panel.u
                size: 21
                height: 60 * panel.u
                label: modelData.label.length > 34 ? modelData.label.slice(0, 33) + "…" : modelData.label
                active: modelData.main === true
                onTapped: {
                    if (modelData.format) panel.download(modelData.format);
                    else if (modelData.author) panel.byAuthor(modelData.author);
                }
            }
        }
        Text {
            visible: panel.book !== null && panel.book.formats && panel.actions.length > 0 && !panel.actions[0].main
            height: 60 * panel.u
            verticalAlignment: Text.AlignVCenter
            text: "No EPUB or PDF file for this book."
            color: "black"
            font.family: "Noto Serif"
            font.italic: true
            font.pixelSize: 21 * panel.u
        }
    }
}
