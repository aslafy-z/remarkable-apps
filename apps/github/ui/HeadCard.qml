pragma ComponentBehavior: Bound
import QtQuick 2.15
import "Look.js" as Look

// Top of a document: what it is and where it stands. For a pull request,
// the badges answer "can it go in": state, checks, review, conflicts. A
// release shows its tag, a repository its topics.
// Its height is a whole number of reader lines, so the page grid holds.
Item {
    id: card

    // Layout scale, see main.qml.
    property real s: 1
    property int line: 40
    property var head: ({})

    readonly property bool isThread: head.kind === "pr" || head.kind === "issue"
    readonly property bool isRelease: head.kind === "release"
    readonly property var tags: head.labels || head.topics || []

    height: Math.ceil((content.implicitHeight + line / 2) / line) * line
    visible: head.kind !== undefined

    Column {
        id: content
        width: parent.width
        spacing: Math.round(12 * card.s)

        Text {
            width: parent.width
            text: card.head.title || ""
            textFormat: Text.PlainText
            wrapMode: Text.Wrap
            maximumLineCount: 3
            elide: Text.ElideRight
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(36 * card.s)
        }

        Flow {
            width: parent.width
            spacing: Math.round(10 * card.s)
            visible: card.isThread || card.isRelease || card.tags.length > 0

            Badge {
                s: card.s
                textSize: 22
                label: card.isThread || card.isRelease ? Look.typeLabel(card.head.kind) : ""
            }

            Badge {
                objectName: "tagBadge"
                s: card.s
                textSize: 22
                filled: true
                label: card.isRelease ? (card.head.tag || "") : ""
            }

            Badge {
                s: card.s
                textSize: 22
                label: Look.stateLabel(card.head.state)
                filled: Look.stateFilled(card.head.state)
                muted: Look.stateMuted(card.head.state)
            }

            Badge {
                s: card.s
                textSize: 22
                label: Look.checksLabel(card.head.checks)
                filled: card.head.checks === "FAILURE" || card.head.checks === "ERROR"
            }

            Badge {
                s: card.s
                textSize: 22
                label: Look.reviewLabel(card.head.review)
                filled: card.head.review === "CHANGES_REQUESTED"
            }

            Badge {
                s: card.s
                textSize: 22
                label: Look.mergeableLabel(card.head.mergeable)
                filled: true
            }

            Repeater {
                model: card.tags

                Badge {
                    required property string modelData
                    s: card.s
                    textSize: 20
                    muted: true
                    label: modelData
                }
            }
        }

        Text {
            objectName: "headLine"
            width: parent.width
            text: {
                const h = card.head;
                const parts = [];
                if (card.isThread) {
                    parts.push(h.repo + "#" + h.number);
                    parts.push(h.author + " opened " + h.created);
                    parts.push(h.comments === 1 ? "1 comment" : h.comments + " comments");
                } else if (h.kind === "files") {
                    parts.push(h.repo + "#" + h.number);
                    parts.push(h.diffstat);
                } else if (h.kind === "repo") {
                    if (h.description)
                        parts.push(h.description);
                } else if (card.isRelease) {
                    parts.push(h.repo || "", h.author || "", h.published || "");
                }
                return parts.filter(x => x !== "").join(" · ");
            }
            textFormat: Text.PlainText
            wrapMode: Text.Wrap
            font.family: "Noto Sans"
            font.pixelSize: Math.round(24 * card.s)
        }

        Text {
            width: parent.width
            visible: text !== ""
            text: {
                const h = card.head;
                if (h.kind === "pr")
                    return [h.branches, h.diffstat, h.checksLine].filter(x => !!x).join(" · ");
                if (h.kind === "repo")
                    return h.meta || "";
                return "";
            }
            textFormat: Text.PlainText
            wrapMode: Text.Wrap
            font.family: "Noto Sans"
            font.pixelSize: Math.round(22 * card.s)
            color: "#333333"
        }
    }
}
