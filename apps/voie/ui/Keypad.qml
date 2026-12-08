pragma ComponentBehavior: Bound
import QtQuick 2.15

// Full-screen entry of a time or a duration as four digits, HHMM. The keys
// sit next to the rail, under the right thumb.
Rectangle {
    id: keypad

    property real s: 1
    property string title: ""
    property string draft: ""
    // Line under the digits, recomputed from the draft by the caller.
    property var hint: function (draft) { return ""; }
    // Accept by itself once four valid digits are typed.
    property bool autoAccept: false
    // Digits for "Maintenant"; empty to hide the button.
    property string nowDigits: ""
    // Offer "Sans calage" (undo a recalibration).
    property bool canReset: false
    property bool isDuration: false
    // Free digits instead of HHMM (a train number, minutes of delay).
    property bool isNumber: false
    property int maxDigits: isNumber ? 6 : 4
    // Label of the reset button.
    property string resetLabel: "Sans calage"

    readonly property real pad: Math.round(40 * s)
    readonly property bool valid: {
        if (isNumber)
            return draft.length > 0;
        if (draft.length !== 4)
            return false;
        var h = parseInt(draft.slice(0, 2), 10), m = parseInt(draft.slice(2), 10);
        return m < 60 && (isDuration ? h + m > 0 : h < 24);
    }

    signal accepted(string digits)
    signal reset
    signal cancelled

    function type(d) {
        if (draft.length >= maxDigits)
            return;
        draft += d;
        if (autoAccept && valid && draft.length === maxDigits)
            accepted(draft);
    }

    function stepMinutes(n) {
        if (!valid)
            return;
        var h = parseInt(draft.slice(0, 2), 10), m = parseInt(draft.slice(2), 10);
        var t = (h * 60 + m + n + 1440) % 1440;
        draft = ("0" + Math.floor(t / 60)).slice(-2) + ("0" + t % 60).slice(-2);
    }

    color: "white"

    MouseArea {
        anchors.fill: parent
    }

    Item {
        id: pane
        anchors.left: parent.left
        anchors.right: rail.left
        height: parent.height

        Text {
            id: caption
            x: keypad.pad
            y: Math.round(30 * keypad.s)
            width: parent.width - 2 * keypad.pad
            text: keypad.title
            wrapMode: Text.WordWrap
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(34 * keypad.s)
        }

        Text {
            id: digits
            objectName: "keypadDigits"
            anchors.top: caption.bottom
            anchors.topMargin: Math.round(30 * keypad.s)
            x: keypad.pad
            text: {
                if (keypad.isNumber)
                    return keypad.draft === "" ? "_" : keypad.draft;
                var d = (keypad.draft + "____").slice(0, 4);
                return keypad.isDuration ? d.slice(0, 2) + " h " + d.slice(2) : d.slice(0, 2) + ":" + d.slice(2);
            }
            font.family: "Noto Mono"
            font.pixelSize: Math.round(150 * keypad.s)
        }

        Text {
            objectName: "keypadHint"
            anchors.top: digits.bottom
            anchors.topMargin: Math.round(10 * keypad.s)
            x: keypad.pad
            width: parent.width - 2 * keypad.pad
            text: keypad.hint(keypad.draft)
            wrapMode: Text.WordWrap
            font.family: "Noto Sans"
            font.pixelSize: Math.round(30 * keypad.s)
        }

        Grid {
            id: grid
            anchors.right: parent.right
            anchors.rightMargin: keypad.pad
            anchors.bottom: parent.bottom
            anchors.bottomMargin: Math.round(40 * keypad.s)
            columns: 3
            spacing: Math.round(16 * keypad.s)

            Repeater {
                model: ["1", "2", "3", "4", "5", "6", "7", "8", "9", "", "0", ""]

                Item {
                    id: slot
                    required property string modelData
                    width: Math.round(220 * keypad.s)
                    height: Math.round(150 * keypad.s)

                    KButton {
                        anchors.fill: parent
                        visible: slot.modelData !== ""
                        objectName: "digit-" + slot.modelData
                        s: keypad.s
                        radius: Math.round(24 * keypad.s)
                        textSize: 60
                        text: slot.modelData
                        enabled: keypad.draft.length < keypad.maxDigits
                        onClicked: keypad.type(slot.modelData)
                    }
                }
            }
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: keypad.s

        RailButton {
            s: keypad.s
            text: keypad.resetLabel
            visible: keypad.canReset
            onClicked: keypad.reset()
        }
        RailButton {
            s: keypad.s
            text: "Maintenant"
            visible: keypad.nowDigits !== ""
            onClicked: keypad.draft = keypad.nowDigits
        }
        RailButton {
            s: keypad.s
            text: "− 5 min"
            visible: keypad.nowDigits !== ""
            enabled: keypad.valid
            onClicked: keypad.stepMinutes(-5)
        }
        RailButton {
            s: keypad.s
            text: "− 1 min"
            visible: keypad.nowDigits !== ""
            enabled: keypad.valid
            onClicked: keypad.stepMinutes(-1)
        }
        RailButton {
            objectName: "keypadBackspace"
            s: keypad.s
            textSize: 36
            text: "←"
            enabled: keypad.draft !== ""
            onClicked: keypad.draft = keypad.draft.slice(0, -1)
        }
        RailButton {
            objectName: "keypadOk"
            s: keypad.s
            text: "OK"
            selected: true
            enabled: keypad.valid
            onClicked: keypad.accepted(keypad.draft)
        }
        RailButton {
            objectName: "keypadCancel"
            s: keypad.s
            text: "Annuler"
            onClicked: keypad.cancelled()
        }
    }
}
