pragma ComponentBehavior: Bound
import QtQuick 2.15

// Writes a comment, or a review of a pull request like GitHub's "Review
// changes" sheet: the same text is sent as a comment, an approval or a
// change request. Quick replies cover the usual short answers, so the
// keys are only needed for the rest. The layout is the tablet's AZERTY.
// It also edits a draft (mode "draft"): the text and, on a pull request
// someone else opened, the verdict. Offline, sending keeps a draft.
Rectangle {
    id: compose

    // Layout scale, see main.qml.
    property real s: 1
    property string title: ""
    // A pull request someone else opened can be approved or sent back.
    property bool canReview: false
    property string draft: ""
    property bool busy: false
    property string error: ""
    property bool shift: false
    // "write" for a comment or a review, "search" for a search query,
    // "draft" to edit a draft.
    property string mode: "write"
    readonly property bool searching: mode === "search"
    readonly property bool editing: mode === "draft"
    // GitHub is out of reach: what is sent becomes a draft.
    property bool offline: false
    // Draft mode: comment, approve or request.
    property string draftAction: "comment"

    readonly property int margin: Math.round(36 * s)
    readonly property var keyRows: ["1234567890", "azertyuiop", "qsdfghjklm", "wxcvbn,.?!", "@#'-_()/:`"]
    readonly property var quick: ["LGTM", "Thanks!", "+1", "Looks good to me.", "Could you rebase on main?", "Fixed, thanks.", "Closing as resolved."]

    // action is comment, approve, request, search, draft (keep as a
    // draft), or in draft mode save and delete.
    signal sent(string action, string body)

    // Verdict of a draft, short enough for the rail.
    function actionLabel(action) {
        switch (action) {
        case "approve": return "Approuver";
        case "request": return "Changements";
        }
        return "Commenter";
    }
    signal cancelled

    function type(sign) {
        draft += shift ? sign.toUpperCase() : sign;
        shift = false;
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

        TitleBar {
            id: bar
            width: parent.width
            s: compose.s
            title: compose.searching ? "Search repositories" : (compose.editing ? "Brouillon" : (compose.canReview ? "Review" : "Comment"))
            subtitle: compose.title
            aside: compose.busy ? "Sending…" : (compose.offline && !compose.searching && !compose.editing ? "hors ligne : gardé en brouillon" : "")
        }

        Flow {
            id: chips
            visible: !compose.searching
            height: visible ? implicitHeight : 0
            anchors.top: bar.bottom
            anchors.topMargin: Math.round(24 * compose.s)
            x: compose.margin
            width: parent.width - 2 * compose.margin
            spacing: Math.round(12 * compose.s)

            Repeater {
                model: compose.quick

                KButton {
                    required property string modelData
                    s: compose.s
                    textSize: 24
                    implicitHeight: Math.round(64 * compose.s)
                    text: modelData
                    onClicked: compose.draft += (compose.draft === "" || compose.draft.endsWith("\n") || compose.draft.endsWith(" ") ? "" : " ") + modelData
                }
            }
        }

        Rectangle {
            anchors.top: chips.bottom
            anchors.topMargin: Math.round(24 * compose.s)
            anchors.bottom: compose.searching ? undefined : keys.top
            anchors.bottomMargin: Math.round(28 * compose.s)
            height: compose.searching ? Math.round(110 * compose.s) : undefined
            x: compose.margin
            width: parent.width - 2 * compose.margin
            radius: Math.round(20 * compose.s)
            border.color: "black"
            border.width: Math.max(2, Math.round(3 * compose.s))
            clip: true

            Text {
                objectName: "draftText"
                x: Math.round(24 * compose.s)
                width: parent.width - 2 * x
                // The end of a long draft stays in view.
                y: Math.min(Math.round(20 * compose.s), parent.height - height - Math.round(20 * compose.s))
                text: compose.draft + "|"
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
                font.family: "Noto Serif"
                font.pixelSize: Math.round(32 * compose.s)
            }

            Text {
                anchors.bottom: parent.bottom
                anchors.bottomMargin: Math.round(12 * compose.s)
                x: Math.round(24 * compose.s)
                width: parent.width - 2 * x
                visible: compose.error !== ""
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
                text: compose.error
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(26 * compose.s)
            }
        }

        Column {
            id: keys
            x: compose.margin
            anchors.bottom: parent.bottom
            anchors.bottomMargin: Math.round(40 * compose.s)
            spacing: Math.round(10 * compose.s)

            Repeater {
                model: compose.keyRows

                Row {
                    id: keyRow
                    required property string modelData
                    spacing: Math.round(8 * compose.s)

                    Repeater {
                        model: keyRow.modelData.length

                        KButton {
                            required property int index
                            readonly property string sign: keyRow.modelData.charAt(index)

                            objectName: "key-" + sign
                            s: compose.s
                            width: Math.floor((pane.width - 2 * compose.margin - 9 * keyRow.spacing) / 10)
                            height: Math.round(96 * compose.s)
                            radius: Math.round(18 * compose.s)
                            textSize: 34
                            text: compose.shift ? sign.toUpperCase() : sign
                            onClicked: compose.type(sign)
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
        s: compose.s

        RailButton {
            objectName: "draftSave"
            visible: compose.editing
            s: compose.s
            selected: true
            text: "Enregistrer"
            textSize: 24
            enabled: !compose.busy && (compose.draftAction === "approve" || compose.draft.trim() !== "")
            onClicked: compose.sent("save", compose.draft)
        }

        RailButton {
            objectName: "draftType"
            visible: compose.editing
            s: compose.s
            caption: "Type"
            valueSize: 20
            value: compose.actionLabel(compose.draftAction)
            enabled: compose.canReview && !compose.busy
            onClicked: compose.draftAction = compose.draftAction === "comment" ? "approve" : (compose.draftAction === "approve" ? "request" : "comment")
        }

        RailButton {
            objectName: "draftDelete"
            visible: compose.editing
            s: compose.s
            text: "Supprimer"
            textSize: 24
            enabled: !compose.busy
            onClicked: compose.sent("delete", "")
        }

        RailButton {
            objectName: "sendApprove"
            visible: compose.canReview && !compose.searching && !compose.editing
            s: compose.s
            text: "Approve"
            enabled: !compose.busy
            onClicked: compose.sent("approve", compose.draft)
        }

        RailButton {
            objectName: "sendRequest"
            visible: compose.canReview && !compose.editing && !compose.searching
            s: compose.s
            textSize: 22
            text: "Changes"
            enabled: !compose.busy && compose.draft.trim() !== ""
            onClicked: compose.sent("request", compose.draft)
        }

        RailButton {
            objectName: "sendComment"
            visible: !compose.editing
            s: compose.s
            selected: true
            text: compose.searching ? "Search" : "Comment"
            enabled: !compose.busy && compose.draft.trim() !== ""
            onClicked: compose.sent(compose.searching ? "search" : "comment", compose.draft)
        }

        RailButton {
            objectName: "keepDraft"
            visible: !compose.searching && !compose.editing
            s: compose.s
            text: "Brouillon"
            textSize: 24
            enabled: !compose.busy && compose.draft.trim() !== ""
            onClicked: compose.sent("draft", compose.draft)
        }

        RailButton {
            objectName: "keyShift"
            s: compose.s
            text: "Shift"
            selected: compose.shift
            onClicked: compose.shift = !compose.shift
        }

        RailButton {
            objectName: "keyNewline"
            visible: !compose.searching
            s: compose.s
            text: "New line"
            onClicked: compose.draft += "\n"
        }

        RailButton {
            objectName: "keySpace"
            s: compose.s
            text: "Space"
            onClicked: compose.draft += " "
        }

        RailButton {
            objectName: "keyBackspace"
            s: compose.s
            text: "Delete"
            enabled: compose.draft !== ""
            onClicked: compose.draft = compose.draft.slice(0, -1)
        }

        RailButton {
            objectName: "composeCancel"
            s: compose.s
            text: "Cancel"
            onClicked: compose.cancelled()
        }
    }
}
