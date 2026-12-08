pragma ComponentBehavior: Bound
import QtQuick 2.15

// Table of contents of the article in the reader: its headings, indented
// by level, with the page each starts on. The section being read is
// inverted. A tap turns the reader to that page.
Item {
    id: view

    // Layout scale, see main.qml.
    property real s: 1
    property string title: ""
    // {index, text, level, page} for every heading.
    property var headings: []
    property int currentPage: 0
    property string status: ""
    property int page: 0

    readonly property int rowHeight: Math.round(72 * s)
    readonly property int perPage: Math.max(1, Math.floor(list.height / rowHeight))
    readonly property int pageCount: Math.max(1, Math.ceil(headings.length / perPage))
    // Heading of the section on the reader's page.
    readonly property int currentHeading: {
        let found = -1;
        for (let i = 0; i < headings.length; i++) {
            if (headings[i].page <= currentPage)
                found = i;
        }
        return found;
    }

    signal pageChosen(int page)
    signal backRequested
    signal closeRequested

    function nextPage() {
        if (page + 1 < pageCount)
            page += 1;
    }

    function previousPage() {
        if (page > 0)
            page -= 1;
    }

    // Opens on the page of the list that holds the current section.
    onHeadingsChanged: page = Math.max(0, Math.floor(Math.max(0, currentHeading) / perPage))

    Header {
        id: header
        anchors.left: parent.left
        anchors.right: rail.left
        s: view.s
        title: "Sommaire"
        subtitle: view.title
    }

    Item {
        id: list
        anchors.top: header.bottom
        anchors.topMargin: Math.round(10 * view.s)
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Math.round(20 * view.s)
        anchors.left: parent.left
        anchors.right: rail.left

        Text {
            anchors.centerIn: parent
            visible: view.headings.length === 0
            text: "Cet article n'a pas de sections."
            font.family: "Noto Sans"
            font.pixelSize: Math.round(30 * view.s)
        }

        Column {
            width: parent.width

            Repeater {
                model: Math.max(0, Math.min(view.perPage, view.headings.length - view.page * view.perPage))

                Item {
                    id: row

                    required property int index
                    readonly property int position: view.page * view.perPage + index
                    readonly property var heading: view.headings[position]
                    readonly property bool inverted: tap.armed || position === view.currentHeading

                    objectName: "heading-" + position
                    width: list.width
                    height: view.rowHeight

                    Rectangle {
                        anchors.fill: parent
                        anchors.leftMargin: Math.round(20 * view.s)
                        anchors.rightMargin: Math.round(20 * view.s)
                        anchors.topMargin: Math.round(4 * view.s)
                        anchors.bottomMargin: Math.round(4 * view.s)
                        radius: Math.round(12 * view.s)
                        color: row.inverted ? "black" : "white"
                    }

                    Text {
                        anchors.left: parent.left
                        anchors.leftMargin: Math.round(40 * view.s) + Math.max(0, (row.heading ? row.heading.level : 2) - 2) * Math.round(44 * view.s)
                        anchors.right: pageNumber.left
                        anchors.rightMargin: Math.round(20 * view.s)
                        anchors.verticalCenter: parent.verticalCenter
                        text: row.heading ? row.heading.text : ""
                        textFormat: Text.StyledText
                        elide: Text.ElideRight
                        color: row.inverted ? "white" : "black"
                        font.family: "Noto Sans"
                        font.bold: row.heading && row.heading.level <= 2
                        font.pixelSize: Math.round(30 * view.s)
                    }

                    Text {
                        id: pageNumber
                        anchors.right: parent.right
                        anchors.rightMargin: Math.round(40 * view.s)
                        anchors.verticalCenter: parent.verticalCenter
                        text: row.heading ? "p. " + (row.heading.page + 1) : ""
                        color: row.inverted ? "white" : "black"
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(26 * view.s)
                    }

                    TapArea {
                        id: tap
                        anchors.fill: parent
                        slop: Math.round(40 * view.s)
                        onTapped: {
                            if (row.heading)
                                view.pageChosen(row.heading.page);
                        }
                    }
                }
            }
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: view.s
        status: view.status

        PageButtons {
            s: view.s
            canPrevious: view.page > 0
            canNext: view.page + 1 < view.pageCount
            onPrevious: view.previousPage()
            onNext: view.nextPage()
            onBack: view.backRequested()
            onCloseRequested: view.closeRequested()
        }
    }
}
