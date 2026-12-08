import QtQuick 2.15

// "Trajet": when the passenger arrives (or leaves), the next stop, the
// map, then figures.
Item {
    id: page

    property real s: 1
    property var info: null
    property var jn: null
    property var rec: null
    property string zoom: "trajet"
    property bool areaReady: false

    readonly property real pad: Math.round(32 * s)

    Header {
        id: header
        width: parent.width
        s: page.s
        title: page.info ? page.info.title : ""
        status: page.info ? page.info.status : ""
    }

    Row {
        id: big
        anchors.top: header.bottom
        anchors.topMargin: Math.round(12 * page.s)
        x: page.pad
        width: parent.width - 2 * page.pad
        spacing: Math.round(24 * page.s)

        Column {
            width: (big.width - big.spacing) * 0.68

            Fact {
                objectName: "mainFact"
                width: parent.width
                s: page.s
                size: 92
                caption: page.info ? page.info.mainCaption : ""
                value: page.info ? page.info.mainValue : ""
            }
            Text {
                width: parent.width
                text: page.info ? page.info.mainDetail : ""
                elide: Text.ElideRight
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(34 * page.s)
            }
        }

        Column {
            width: (big.width - big.spacing) * 0.32

            Fact {
                objectName: "delayFact"
                width: parent.width
                s: page.s
                size: 60
                caption: "Retard"
                value: page.info ? (page.info.delay === 0 ? "à l'heure" : (page.info.delay > 0 ? "+" : "−") + Math.abs(page.info.delay) + " min") : ""
            }
            Text {
                width: parent.width
                text: page.info ? page.info.calib : ""
                wrapMode: Text.WordWrap
                maximumLineCount: 2
                elide: Text.ElideRight
                font.family: "Noto Sans"
                font.pixelSize: Math.round(22 * page.s)
            }
        }
    }

    Column {
        id: lines
        anchors.top: big.bottom
        anchors.topMargin: Math.round(10 * page.s)
        x: page.pad
        width: parent.width - 2 * page.pad

        Text {
            objectName: "nextText"
            width: parent.width
            text: page.info ? page.info.next : ""
            wrapMode: Text.WordWrap
            maximumLineCount: 2
            elide: Text.ElideRight
            textFormat: Text.PlainText
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(38 * page.s)
        }
        Text {
            width: parent.width
            visible: text !== ""
            text: page.info ? page.info.then : ""
            elide: Text.ElideRight
            textFormat: Text.PlainText
            font.family: "Noto Sans"
            font.pixelSize: Math.round(28 * page.s)
        }
    }

    Rectangle {
        id: banner
        objectName: "banner"
        anchors.top: lines.bottom
        anchors.topMargin: visible ? Math.round(10 * page.s) : 0
        x: page.pad
        width: parent.width - 2 * page.pad
        height: visible ? Math.round(72 * page.s) : 0
        visible: page.info !== null && page.info.banner !== ""
        color: "black"
        radius: Math.round(12 * page.s)

        Text {
            anchors.centerIn: parent
            width: parent.width - Math.round(32 * page.s)
            horizontalAlignment: Text.AlignHCenter
            text: page.info ? page.info.banner : ""
            color: "white"
            elide: Text.ElideRight
            textFormat: Text.PlainText
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(36 * page.s)
        }
    }

    MapCanvas {
        id: canvas
        objectName: "mapCanvas"
        anchors.top: banner.bottom
        anchors.topMargin: Math.round(14 * page.s)
        anchors.bottom: progress.top
        anchors.bottomMargin: Math.round(14 * page.s)
        x: page.pad
        width: parent.width - 2 * page.pad
        s: page.s
        jn: page.jn
        rec: page.rec
        st: page.info ? page.info.st : null
        zoom: page.zoom
        ready: page.areaReady
    }

    Text {
        anchors.top: canvas.top
        anchors.left: canvas.left
        anchors.margins: Math.round(12 * page.s)
        text: "position estimée d'après l'horaire" + (page.info && page.info.approx ? " · tracé approché" : "")
        style: Text.Outline
        styleColor: "white"
        font.family: "Noto Sans"
        font.pixelSize: Math.round(22 * page.s)
    }

    Column {
        id: progress
        anchors.bottom: grid.top
        anchors.bottomMargin: Math.round(18 * page.s)
        x: page.pad
        width: parent.width - 2 * page.pad
        spacing: Math.round(6 * page.s)

        Rectangle {
            width: parent.width
            height: Math.round(30 * page.s)
            radius: height / 2
            border.width: Math.max(2, Math.round(3 * page.s))
            border.color: "black"

            Rectangle {
                objectName: "progressFill"
                height: parent.height
                radius: parent.radius
                width: Math.max(height, parent.width * (page.info ? page.info.progress : 0))
                color: "black"
                visible: page.info !== null && page.info.progress > 0
            }
        }

        Text {
            width: parent.width
            text: page.info ? page.info.percent + " · " + page.info.flown + " · " + page.info.remaining : ""
            font.family: "Noto Sans"
            font.pixelSize: Math.round(26 * page.s)
        }
    }

    Column {
        id: grid
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Math.round(28 * page.s)
        x: page.pad
        width: parent.width - 2 * page.pad
        spacing: Math.round(12 * page.s)

        readonly property real gap: Math.round(20 * page.s)
        readonly property real cell: (width - 2 * gap) / 3

        Row {
            spacing: grid.gap
            Fact { width: grid.cell; s: page.s; caption: "Vitesse estimée"; value: page.info ? page.info.speed : "" }
            Fact { width: grid.cell; s: page.s; caption: "Département"; value: page.info ? page.info.area : ""; size: 26 }
            Fact { width: grid.cell; s: page.s; caption: "Voiture, place"; value: page.info ? page.info.seat : "" }
        }
        Row {
            spacing: grid.gap
            Fact { width: grid.cell; s: page.s; caption: "Horloge"; value: page.info ? page.info.clock : ""; size: 26 }
            Fact { width: grid.cell * 2 + grid.gap; s: page.s; caption: "Données"; value: "horaires SNCF du " + page.feedDate + ", sans temps réel"; strong: false; size: 24 }
        }
    }

    property string feedDate: ""
}
