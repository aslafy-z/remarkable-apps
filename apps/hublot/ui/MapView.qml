import QtQuick 2.15

// "Carte": how long, landing when, then where, then the map and figures.
Item {
    id: page

    property real s: 1
    property var info: null
    property var r: null
    property string zoom: "route"
    property real now: 0
    property bool hasRegionData: false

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

        Fact {
            objectName: "leftFact"
            width: (big.width - big.spacing) * 0.45
            s: page.s
            size: 92
            caption: page.info ? page.info.leftCaption : ""
            value: page.info ? page.info.leftValue : ""
        }

        Column {
            width: (big.width - big.spacing) * 0.55

            Fact {
                objectName: "arrivalFact"
                width: parent.width
                s: page.s
                size: 92
                caption: page.info ? page.info.arrCaption : ""
                value: page.info ? page.info.arrValue : ""
            }

            Text {
                width: parent.width
                text: page.info ? page.info.arrDetail : ""
                elide: Text.ElideRight
                font.family: "Noto Sans"
                font.pixelSize: Math.round(24 * page.s)
            }
        }
    }

    Column {
        id: lines
        anchors.top: big.bottom
        anchors.topMargin: Math.round(8 * page.s)
        x: page.pad
        width: parent.width - 2 * page.pad

        Text {
            objectName: "aboveText"
            width: parent.width
            text: page.info ? page.info.above : ""
            elide: Text.ElideRight
            textFormat: Text.PlainText
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(42 * page.s)
        }

        Text {
            width: parent.width
            text: page.info ? page.info.next : ""
            elide: Text.ElideRight
            textFormat: Text.PlainText
            font.family: "Noto Sans"
            font.pixelSize: Math.round(28 * page.s)
        }
    }

    MapCanvas {
        id: canvas
        objectName: "mapCanvas"
        anchors.top: lines.bottom
        anchors.topMargin: Math.round(14 * page.s)
        anchors.bottom: progress.top
        anchors.bottomMargin: Math.round(14 * page.s)
        x: page.pad
        width: parent.width - 2 * page.pad
        s: page.s
        r: page.r
        st: page.info ? page.info.st : null
        zoom: page.zoom
        now: page.now
        hasRegionData: page.hasRegionData
    }

    Text {
        anchors.top: canvas.top
        anchors.left: canvas.left
        anchors.margins: Math.round(12 * page.s)
        text: "position estimée sans GPS" + (page.info && page.info.spread ? " · " + page.info.spread : "")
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

        Row {
            width: parent.width
            spacing: Math.round(14 * page.s)

            Text {
                id: depCode
                anchors.verticalCenter: parent.verticalCenter
                text: page.r ? (page.r.dep.iata || page.r.dep.icao) : ""
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(30 * page.s)
            }

            Rectangle {
                id: bar
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width - depCode.width - arrCode.width - 2 * parent.spacing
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
                id: arrCode
                anchors.verticalCenter: parent.verticalCenter
                text: page.r ? (page.r.arr.iata || page.r.arr.icao) : ""
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(30 * page.s)
            }
        }

        Text {
            width: parent.width
            text: page.info ? page.info.percent + " · " + page.info.flownText + " · " + page.info.remainingText : ""
            font.family: "Noto Sans"
            font.pixelSize: Math.round(26 * page.s)
        }
    }

    Grid {
        id: grid
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Math.round(28 * page.s)
        x: page.pad
        width: parent.width - 2 * page.pad
        columns: 3
        rowSpacing: Math.round(12 * page.s)
        columnSpacing: Math.round(20 * page.s)

        readonly property real cell: (width - 2 * columnSpacing) / 3

        Fact { width: grid.cell; s: page.s; caption: "Écoulé / total"; value: page.info ? page.info.elapsed : "" }
        Fact { width: grid.cell; s: page.s; caption: "Route vraie"; value: page.info ? page.info.course : "" }
        Fact { width: grid.cell; s: page.s; caption: "Vitesse sol moyenne"; value: page.info ? page.info.speed : "" }
        Fact { width: grid.cell; s: page.s; caption: "Phase"; value: page.info ? page.info.phase : "" }
        Fact { width: grid.cell; s: page.s; caption: "Début de descente"; value: page.info ? page.info.tod : "" }
        Fact { width: grid.cell; s: page.s; caption: "Calage"; value: page.info ? page.info.calib : ""; strong: false; size: 24 }
    }
}
