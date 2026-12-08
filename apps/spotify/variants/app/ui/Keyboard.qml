pragma ComponentBehavior: Bound
import QtQuick 2.15

// On-screen AZERTY keyboard (the tablet is set to fr_FR), large keys, no
// shift: search ignores case. Keys answer on release like every control.
Rectangle {
    id: kb

    property real s: 1

    signal typed(string text)
    signal erased
    signal submitted
    signal hidden

    readonly property var rows: [
        ["1", "2", "3", "4", "5", "6", "7", "8", "9", "0"],
        ["a", "z", "e", "r", "t", "y", "u", "i", "o", "p"],
        ["q", "s", "d", "f", "g", "h", "j", "k", "l", "m"],
        ["w", "x", "c", "v", "b", "n", "'", "-", "&", "⌫"],
        ["é", "è", "à", "ç", " ", "ok", "hide"]
    ]
    readonly property real gap: Math.round(10 * s)
    readonly property real keyW: Math.floor((width - 2 * Math.round(16 * s) - 9 * gap) / 10)
    readonly property real keyH: Math.round(104 * s)

    height: rows.length * (keyH + gap) + Math.round(32 * s)
    color: "#e8e8e8"

    Column {
        anchors.centerIn: parent
        spacing: kb.gap

        Repeater {
            model: kb.rows

            Row {
                id: keyRow

                required property var modelData
                anchors.horizontalCenter: parent.horizontalCenter
                spacing: kb.gap

                Repeater {
                    model: keyRow.modelData

                    Rectangle {
                        id: key

                        required property string modelData
                        readonly property bool wide: modelData === " " || modelData === "ok" || modelData === "hide"

                        objectName: "key-" + (modelData === " " ? "space" : modelData)
                        width: modelData === " " ? kb.keyW * 3 + 2 * kb.gap : (wide ? kb.keyW * 1.5 + kb.gap / 2 : kb.keyW)
                        height: kb.keyH
                        radius: Math.round(14 * kb.s)
                        color: keyArea.armed || modelData === "ok" ? "black" : "white"
                        border.color: "#808080"
                        border.width: 1

                        Text {
                            anchors.centerIn: parent
                            text: {
                                switch (key.modelData) {
                                case " ":
                                    return "espace";
                                case "ok":
                                    return "Rechercher";
                                case "hide":
                                    return "Masquer";
                                case "⌫":
                                    return "←";
                                }
                                return key.modelData;
                            }
                            color: keyArea.armed || key.modelData === "ok" ? "white" : "black"
                            font.family: "Noto Sans"
                            font.bold: key.wide
                            font.pixelSize: Math.round((key.wide ? 26 : 38) * kb.s)
                        }

                        TapArea {
                            id: keyArea
                            anchors.fill: parent
                            slop: Math.round(30 * kb.s)
                            onTapped: {
                                switch (key.modelData) {
                                case "⌫":
                                    kb.erased();
                                    break;
                                case "ok":
                                    kb.submitted();
                                    break;
                                case "hide":
                                    kb.hidden();
                                    break;
                                default:
                                    kb.typed(key.modelData);
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}
