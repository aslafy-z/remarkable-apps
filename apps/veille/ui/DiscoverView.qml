pragma ComponentBehavior: Bound
import QtQuick 2.15
import "Fmt.js" as Fmt

// "Découvrir des sources": candidates mined from 12 months of Hacker News
// and Lobsters, with an Ajouter button each, and the followed sources.
Item {
    id: view

    property real s: 1
    // "candidates" or "followed".
    property string tab: "candidates"
    property var candidates: []
    property var followed: []
    // Sites added from the candidates, and per-site notes ("flux
    // introuvable").
    property var added: ({})
    property var notes: ({})
    property real minedAt: 0
    property int posts: 0
    property bool mining: false
    property string mineMsg: ""
    property string filter: ""
    property string sync: ""
    property bool syncBold: false
    property string message: ""
    property int page: 0
    property bool loading: false

    readonly property var shownCandidates: filter === "" ? candidates : candidates.filter(c => c.section === filter)
    readonly property int candPerPage: 16
    readonly property int followedPerPage: 26
    readonly property int perPage: tab === "candidates" ? candPerPage : followedPerPage
    readonly property int count: tab === "candidates" ? shownCandidates.length : followed.length
    readonly property int pageCount: Math.max(1, Math.ceil(count / perPage))

    signal addRequested(string site, bool on)
    signal candidateOpened(var candidate)
    signal sourceOpened(var source)
    signal filterRequested
    signal mineRequested
    signal backRequested
    signal closeRequested

    onTabChanged: page = 0
    onFilterChanged: page = 0
    onPageCountChanged: {
        if (page >= pageCount)
            page = pageCount - 1;
    }

    function swipe(direction) {
        if (direction === "left" || direction === "up") {
            if (page + 1 < pageCount)
                page += 1;
        } else if (direction === "right" && page === 0) {
            backRequested();
        } else if (page > 0) {
            page -= 1;
        }
    }

    function failedCount() {
        return followed.filter(f => f.error).length;
    }

    Header {
        s: view.s
        title: "Découvrir"
        sync: view.sync
        syncBold: view.syncBold
        context: {
            if (view.tab === "followed")
                return "Sources · " + view.followed.length + " suivies · " + view.failedCount() + " en échec · " + view.followed.filter(f => f.muted).length + " en sourdine";
            if (view.mining)
                return view.mineMsg;
            return view.candidates.length + " candidats · 12 mois de HN et Lobsters · " + view.posts + " liens · calculé le " + (view.minedAt ? Fmt.dateLong(new Date(view.minedAt * 1000)) : "?");
        }
    }

    Item {
        id: body
        y: Math.round(96 * view.s)
        width: Math.round(1204 * view.s)
        height: Math.round(1736 * view.s)

        TapArea {
            anchors.fill: parent
            s: view.s
            onSwiped: direction => view.swipe(direction)
        }

        // Column titles.
        Item {
            width: parent.width
            height: Math.round(44 * view.s)

            Repeater {
                model: view.tab === "candidates"
                    ? [{ t: "Source", x: 36, r: false }, { t: "Posts", x: 590, r: true }, { t: "Méd.", x: 700, r: true }, { t: "Mois", x: 800, r: true }, { t: "Rubrique", x: 824, r: false }]
                    : [{ t: "Source", x: 36, r: false }, { t: "Niveau", x: 540, r: false }, { t: "Rubrique", x: 640, r: false }, { t: "Articles", x: 900, r: true }, { t: "État", x: 920, r: false }]
                Text {
                    required property var modelData
                    x: Math.round((modelData.r ? modelData.x - 120 : modelData.x) * view.s)
                    width: Math.round(120 * view.s)
                    horizontalAlignment: modelData.r ? Text.AlignRight : Text.AlignLeft
                    y: Math.round(10 * view.s)
                    text: modelData.t
                    color: "#555555"
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(20 * view.s)
                }
            }

            Rectangle {
                x: Math.round(36 * view.s)
                anchors.bottom: parent.bottom
                width: Math.round(1144 * view.s)
                height: Math.max(1, Math.round(2 * view.s))
                color: "black"
            }
        }

        Column {
            y: Math.round(44 * view.s)
            visible: view.tab === "candidates"

            Repeater {
                model: view.tab === "candidates" ? view.shownCandidates.slice(view.page * view.candPerPage, (view.page + 1) * view.candPerPage) : []

                Item {
                    id: cand
                    required property var modelData
                    readonly property bool isAdded: !!view.added[modelData.site]
                    readonly property string note: view.notes[modelData.site] || ""
                    objectName: "cand-" + modelData.site
                    width: Math.round(1204 * view.s)
                    height: Math.round(100 * view.s)

                    TapArea {
                        anchors.fill: parent
                        s: view.s
                        onTapped: view.candidateOpened(cand.modelData)
                        onLongPressed: view.candidateOpened(cand.modelData)
                        onSwiped: direction => view.swipe(direction)
                    }

                    Text {
                        x: Math.round(36 * view.s)
                        y: Math.round(10 * view.s)
                        width: Math.round(440 * view.s)
                        text: cand.modelData.name !== cand.modelData.site ? cand.modelData.name : cand.modelData.site
                        textFormat: Text.PlainText
                        elide: Text.ElideRight
                        font.family: "Noto Sans"
                        font.bold: true
                        font.pixelSize: Math.round(28 * view.s)
                    }

                    Repeater {
                        model: [{ v: cand.modelData.posts, x: 590 }, { v: cand.modelData.medHN || ("L" + cand.modelData.medLob), x: 700 }, { v: cand.modelData.months + "/12", x: 800 }]
                        Text {
                            required property var modelData
                            x: Math.round((modelData.x - 110) * view.s)
                            width: Math.round(110 * view.s)
                            y: Math.round(14 * view.s)
                            horizontalAlignment: Text.AlignRight
                            text: String(modelData.v)
                            font.family: "Noto Mono"
                            font.pixelSize: Math.round(24 * view.s)
                        }
                    }

                    Text {
                        x: Math.round(824 * view.s)
                        y: Math.round(14 * view.s)
                        width: Math.round(176 * view.s)
                        text: Fmt.sectionShort[cand.modelData.section] || "?"
                        elide: Text.ElideRight
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(22 * view.s)
                    }

                    Text {
                        x: Math.round(36 * view.s)
                        y: Math.round(56 * view.s)
                        width: Math.round(964 * view.s)
                        readonly property var best: cand.modelData.top && cand.modelData.top.length > 0 ? cand.modelData.top[0] : null
                        text: {
                            if (cand.note !== "")
                                return cand.note;
                            if (cand.isAdded)
                                return "ajoutée · niveau 3, à l'essai · premiers articles à la prochaine synchro";
                            return best ? "« " + best.title + " » · " + best.points + (best.where === "Lobsters" ? " Lob" : "") : "";
                        }
                        textFormat: Text.PlainText
                        elide: Text.ElideRight
                        color: cand.isAdded || cand.note !== "" ? "black" : "#555555"
                        font.bold: cand.note !== ""
                        font.family: cand.isAdded || cand.note !== "" ? "Noto Sans" : "Noto Serif"
                        font.pixelSize: Math.round(22 * view.s)
                    }

                    HnButton {
                        objectName: "addButton"
                        x: Math.round(1016 * view.s)
                        y: Math.round(14 * view.s)
                        s: view.s
                        fixedWidth: Math.round(164 * view.s)
                        height: Math.round(72 * view.s)
                        text: cand.isAdded ? "Ajoutée" : "Ajouter"
                        selected: cand.isAdded
                        onClicked: view.addRequested(cand.modelData.site, !cand.isAdded)
                    }

                    Rectangle {
                        x: Math.round(36 * view.s)
                        anchors.bottom: parent.bottom
                        width: Math.round(1144 * view.s)
                        height: 1
                        color: "#cccccc"
                    }
                }
            }
        }

        Column {
            y: Math.round(44 * view.s)
            visible: view.tab === "followed"

            Repeater {
                model: view.tab === "followed" ? view.followed.slice(view.page * view.followedPerPage, (view.page + 1) * view.followedPerPage) : []

                Item {
                    id: src
                    required property var modelData
                    readonly property color ink: modelData.muted || modelData.hidden ? "#888888" : "black"
                    width: Math.round(1204 * view.s)
                    height: Math.round(64 * view.s)

                    TapArea {
                        anchors.fill: parent
                        s: view.s
                        onTapped: view.sourceOpened(src.modelData)
                        onLongPressed: view.sourceOpened(src.modelData)
                        onSwiped: direction => view.swipe(direction)
                    }

                    Text {
                        x: Math.round(36 * view.s)
                        width: Math.round(484 * view.s)
                        anchors.verticalCenter: parent.verticalCenter
                        text: src.modelData.name
                        textFormat: Text.PlainText
                        elide: Text.ElideRight
                        color: src.ink
                        font.bold: !!src.modelData.error
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(26 * view.s)
                    }

                    Text {
                        x: Math.round(540 * view.s)
                        anchors.verticalCenter: parent.verticalCenter
                        text: "N" + src.modelData.tier
                        color: src.ink
                        font.family: "Noto Mono"
                        font.pixelSize: Math.round(24 * view.s)
                    }

                    Text {
                        x: Math.round(640 * view.s)
                        width: Math.round(150 * view.s)
                        anchors.verticalCenter: parent.verticalCenter
                        text: Fmt.sectionShort[src.modelData.section] || ""
                        color: src.ink
                        elide: Text.ElideRight
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(22 * view.s)
                    }

                    Text {
                        x: Math.round(780 * view.s)
                        width: Math.round(120 * view.s)
                        anchors.verticalCenter: parent.verticalCenter
                        horizontalAlignment: Text.AlignRight
                        text: String(src.modelData.items)
                        color: src.ink
                        font.family: "Noto Mono"
                        font.pixelSize: Math.round(22 * view.s)
                    }

                    Text {
                        x: Math.round(920 * view.s)
                        width: Math.round(260 * view.s)
                        anchors.verticalCenter: parent.verticalCenter
                        text: {
                            const f = src.modelData;
                            if (f.hidden)
                                return "masquée";
                            if (f.muted)
                                return "en sourdine";
                            if (f.error)
                                return "échec · " + f.error;
                            return f.origin === "discovered" ? "ok · ajoutée" : "ok";
                        }
                        textFormat: Text.PlainText
                        elide: Text.ElideRight
                        color: src.ink
                        font.bold: !!src.modelData.error
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(22 * view.s)
                    }

                    Rectangle {
                        x: Math.round(36 * view.s)
                        anchors.bottom: parent.bottom
                        width: Math.round(1144 * view.s)
                        height: 1
                        color: "#cccccc"
                    }
                }
            }
        }

        Text {
            anchors.centerIn: parent
            width: Math.round(1000 * view.s)
            visible: view.count === 0
            horizontalAlignment: Text.AlignHCenter
            wrapMode: Text.Wrap
            text: view.loading ? "Chargement…" : view.tab === "followed" ? "Aucune source. Ajoutez-en depuis Candidats." : view.filter !== "" ? "Aucun candidat dans cette rubrique." : "Plus de candidat : tout est ajouté ou écarté."
            font.family: "Noto Sans"
            font.pixelSize: Math.round(30 * view.s)
        }
    }

    Footer {
        y: Math.round(1832 * view.s)
        s: view.s
        message: view.message
        page: (view.page + 1) + " / " + view.pageCount
    }

    Rail {
        anchors.right: parent.right
        height: parent.height
        s: view.s

        RailButton {
            objectName: "mineButton"
            s: view.s
            caption: "Analyse"
            text: view.mining ? "en cours" : "Relancer"
            enabled: !view.mining
            onClicked: view.mineRequested()
        }

        RailButton {
            objectName: "filterButton"
            s: view.s
            visible: view.tab === "candidates"
            caption: "Rubrique"
            text: view.filter === "" ? "Toutes" : (Fmt.sectionShort[view.filter] || view.filter)
            onClicked: view.filterRequested()
        }

        RailButton {
            objectName: "followedTab"
            s: view.s
            text: "Suivies"
            selected: view.tab === "followed"
            onClicked: view.tab = "followed"
        }

        RailButton {
            objectName: "candidatesTab"
            s: view.s
            text: "Candidats"
            selected: view.tab === "candidates"
            onClicked: view.tab = "candidates"
        }

        RailButton {
            objectName: "previousPage"
            s: view.s
            text: "Précédent"
            enabled: view.page > 0
            onClicked: view.page -= 1
        }

        RailButton {
            objectName: "nextPage"
            s: view.s
            text: "Suivant"
            enabled: view.page + 1 < view.pageCount
            onClicked: view.page += 1
        }

        RailButton {
            objectName: "backButton"
            s: view.s
            text: "Retour"
            onClicked: view.backRequested()
        }

        RailButton {
            objectName: "closeButton"
            s: view.s
            text: "Fermer"
            onClicked: view.closeRequested()
        }
    }
}
