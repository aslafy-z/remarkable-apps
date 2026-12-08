pragma ComponentBehavior: Bound
import QtQuick 2.15

// Title search. The keyboard sits at the bottom, the query field right
// above it and the results above the field, so the thumb never travels
// far. Results follow every key; case and accents do not matter.
Item {
    id: view

    // Layout scale, see main.qml.
    property real s: 1
    property string query: ""
    // Book searched, "" for all; scopeLabel names it.
    property string scope: ""
    property string scopeLabel: "Tout"
    property var results: []
    property bool busy: false
    property string error: ""
    property string status: ""
    property int page: 0

    readonly property int margin: Math.round(40 * s)
    readonly property int rowHeight: Math.round(100 * s)
    readonly property int perPage: Math.max(1, Math.floor(resultArea.height / rowHeight))
    readonly property int pageCount: Math.max(1, Math.ceil(results.length / perPage))
    readonly property var keyRows: ["1234567890", "azertyuiop", "qsdfghjklm", "wxcvbn'-."]

    signal edited(string query)
    signal openResult(var result)
    signal scopeRequested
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

    onResultsChanged: page = 0

    Header {
        id: header
        anchors.left: parent.left
        anchors.right: rail.left
        s: view.s
        title: "Rechercher"
        subtitle: "dans : " + view.scopeLabel + " · titres, sans accents ni majuscules"
    }

    Item {
        id: resultArea
        anchors.top: header.bottom
        anchors.topMargin: Math.round(10 * view.s)
        anchors.bottom: field.top
        anchors.bottomMargin: Math.round(20 * view.s)
        anchors.left: parent.left
        anchors.right: rail.left

        Text {
            objectName: "searchStatus"
            anchors.centerIn: parent
            width: parent.width - 2 * view.margin
            visible: text !== ""
            horizontalAlignment: Text.AlignHCenter
            wrapMode: Text.Wrap
            textFormat: Text.PlainText
            text: {
                if (view.error !== "")
                    return view.error;
                if (view.query.trim() === "")
                    return "Tapez le début d'un titre.";
                if (view.results.length === 0)
                    return view.busy ? "Recherche…" : "Aucun titre ne commence ainsi.";
                return "";
            }
            font.family: "Noto Sans"
            font.pixelSize: Math.round(30 * view.s)
        }

        Column {
            anchors.bottom: parent.bottom
            width: parent.width

            Repeater {
                model: Math.max(0, Math.min(view.perPage, view.results.length - view.page * view.perPage))

                Item {
                    id: row

                    required property int index
                    readonly property var result: view.results[view.page * view.perPage + index]

                    objectName: "result-" + index
                    width: resultArea.width
                    height: view.rowHeight

                    Rectangle {
                        anchors.fill: parent
                        anchors.leftMargin: Math.round(20 * view.s)
                        anchors.rightMargin: Math.round(20 * view.s)
                        color: tap.armed ? "black" : "white"
                    }

                    Column {
                        x: view.margin
                        width: parent.width - 2 * view.margin
                        anchors.verticalCenter: parent.verticalCenter

                        Text {
                            width: parent.width
                            text: row.result ? row.result.title : ""
                            textFormat: Text.PlainText
                            elide: Text.ElideRight
                            color: tap.armed ? "white" : "black"
                            font.family: "Noto Sans"
                            font.bold: true
                            font.pixelSize: Math.round(32 * view.s)
                        }

                        Text {
                            width: parent.width
                            text: row.result ? row.result.source + (row.result.to ? " · → " + row.result.to : "") : ""
                            textFormat: Text.PlainText
                            elide: Text.ElideRight
                            color: tap.armed ? "white" : "black"
                            font.family: "Noto Sans"
                            font.pixelSize: Math.round(24 * view.s)
                        }
                    }

                    Rectangle {
                        anchors.bottom: parent.bottom
                        x: view.margin
                        width: parent.width - 2 * view.margin
                        height: 1
                        color: "black"
                    }

                    TapArea {
                        id: tap
                        anchors.fill: parent
                        slop: Math.round(40 * view.s)
                        onTapped: {
                            if (row.result)
                                view.openResult(row.result);
                        }
                    }
                }
            }
        }
    }

    Rectangle {
        id: field
        anchors.bottom: keys.top
        anchors.bottomMargin: Math.round(24 * view.s)
        x: view.margin
        width: rail.x - 2 * view.margin
        height: Math.round(104 * view.s)
        radius: Math.round(24 * view.s)
        border.color: "black"
        border.width: Math.max(2, Math.round(3 * view.s))

        Text {
            objectName: "queryText"
            x: Math.round(32 * view.s)
            width: parent.width - 2 * x
            anchors.verticalCenter: parent.verticalCenter
            text: view.query + "|"
            elide: Text.ElideLeft
            textFormat: Text.PlainText
            font.family: "Noto Sans"
            font.pixelSize: Math.round(44 * view.s)
        }
    }

    Column {
        id: keys
        x: view.margin
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Math.round(36 * view.s)
        spacing: Math.round(12 * view.s)

        readonly property int keyWidth: Math.floor((rail.x - 2 * view.margin - 9 * Math.round(10 * view.s)) / 10)

        Repeater {
            model: view.keyRows

            Row {
                id: keyRow
                required property string modelData
                spacing: Math.round(10 * view.s)

                Repeater {
                    model: keyRow.modelData.length

                    KButton {
                        required property int index
                        readonly property string sign: keyRow.modelData.charAt(index)

                        objectName: "key-" + sign
                        s: view.s
                        width: keys.keyWidth
                        height: Math.round(104 * view.s)
                        radius: Math.round(20 * view.s)
                        textSize: 38
                        text: sign
                        onClicked: view.edited(view.query + sign)
                    }
                }
            }
        }

        KButton {
            objectName: "key-space"
            s: view.s
            width: rail.x - 2 * view.margin
            height: Math.round(96 * view.s)
            radius: Math.round(20 * view.s)
            text: "espace"
            onClicked: view.edited(view.query + " ")
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: view.s
        status: view.status

        RailButton {
            objectName: "scopeButton"
            s: view.s
            caption: "Dans"
            value: view.scopeLabel
            onClicked: view.scopeRequested()
        }

        RailButton {
            objectName: "keyBackspace"
            s: view.s
            textSize: 40
            text: "←"
            enabled: view.query !== ""
            onClicked: view.edited(view.query.slice(0, -1))
        }

        RailButton {
            objectName: "keyClear"
            s: view.s
            text: "Effacer"
            enabled: view.query !== ""
            onClicked: view.edited("")
        }

        RailButton {
            objectName: "openFirst"
            s: view.s
            text: "Ouvrir"
            selected: enabled
            enabled: view.results.length > 0
            onClicked: view.openResult(view.results[view.page * view.perPage])
        }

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
