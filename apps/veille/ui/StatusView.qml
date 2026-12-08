pragma ComponentBehavior: Bound
import QtQuick 2.15
import "Fmt.js" as Fmt

// "État": last fetch, sources, offline readiness, LLM budget and the
// failing sources, on one page.
Item {
    id: view

    property real s: 1
    property var status: ({})
    property string sync: ""
    property bool syncBold: false
    property string message: ""

    signal refreshRequested
    signal prefetchRequested
    signal sourcesRequested
    signal backRequested
    signal closeRequested

    readonly property var lines: {
        const st = status || {};
        const out = [];
        const group = t => out.push({ kind: "group", label: t });
        const kv = (k, v, bold) => out.push({ kind: "kv", key: k, value: v, bold: !!bold });
        group("Synchro");
        kv("Dernière récupération", st.lastSync ? Fmt.dateLong(new Date(st.lastSync * 1000)) + " " + Fmt.hhmm(st.lastSync) : "jamais");
        kv("Réseau", st.offline ? "hors ligne" : "en ligne", st.offline);
        if (st.syncing)
            kv("Synchro en cours", st.syncDone + " / " + st.syncTotal);
        if (st.lastError)
            kv("Dernière erreur", st.lastError, true);
        group("Sources");
        kv("Récupérées", (st.sourcesOk || 0) + " / " + (st.sources || 0));
        kv("En échec", String((st.failed || []).length), (st.failed || []).length > 0);
        for (const e of st.voteErrors || [])
            kv("Votes", e, true);
        group("Hors ligne");
        kv("La Une", (st.uneStored || 0) + " / " + (st.uneTotal || 0) + " articles", st.uneStored < st.uneTotal);
        kv("À lire", (st.savedStored || 0) + " / " + (st.savedTotal || 0));
        kv("Discussions", (st.discStored || 0) + " / " + (st.discTotal || 0));
        kv("Stockage", Fmt.megabytes(st.cacheBytes || 0) + " / 200 Mo");
        if (st.prefetching)
            kv("Stockage en cours", st.preDone + " / " + st.preTotal);
        group("Résumés (IA)");
        if (!st.llm) {
            kv("Résumés", "désactivés (extraits des flux)");
        } else {
            kv("Budget du jour, entrée", Math.round((st.llmIn || 0) / 1000) + " k / " + Math.round((st.llmInMax || 0) / 1000) + " k jetons", st.llmIn >= st.llmInMax);
            kv("Budget du jour, sortie", Math.round((st.llmOut || 0) / 1000) + " k / " + Math.round((st.llmOutMax || 0) / 1000) + " k jetons", st.llmOut >= st.llmOutMax);
            kv("Résumés de La Une", (st.llmNotes || 0) + " / " + (st.uneTotal || 0));
            if (st.llmError)
                kv("Erreur", st.llmError, true);
        }
        const failed = st.failed || [];
        if (failed.length > 0) {
            group("Sources en échec");
            for (let i = 0; i < Math.min(8, failed.length); i++)
                kv(failed[i].name, failed[i].error + " · depuis " + (Fmt.day(failed[i].since, Date.now()) || "auj."), false);
            if (failed.length > 8)
                kv("et " + (failed.length - 8) + " autres", "");
        }
        return out;
    }

    Header {
        s: view.s
        title: "État"
        sync: view.sync
        syncBold: view.syncBold
        context: "Synchro, sources, stockage et résumés"
    }

    TapArea {
        y: Math.round(96 * view.s)
        width: Math.round(1204 * view.s)
        height: Math.round(1736 * view.s)
        s: view.s
        onSwiped: direction => {
            if (direction === "right")
                view.backRequested();
        }
    }

    Column {
        y: Math.round(96 * view.s)

        Repeater {
            model: view.lines

            Loader {
                id: line
                required property var modelData
                width: Math.round(1204 * view.s)
                sourceComponent: modelData.kind === "group" ? groupComponent : kvComponent

                Component {
                    id: groupComponent
                    SectionHeader {
                        s: view.s
                        width: Math.round(1204 * view.s)
                        label: line.modelData.label
                        tappable: false
                    }
                }

                Component {
                    id: kvComponent
                    Item {
                        width: Math.round(1204 * view.s)
                        height: Math.round(56 * view.s)

                        Text {
                            x: Math.round(36 * view.s)
                            width: Math.round(560 * view.s)
                            anchors.verticalCenter: parent.verticalCenter
                            text: line.modelData.key
                            textFormat: Text.PlainText
                            elide: Text.ElideRight
                            font.bold: line.modelData.bold
                            font.family: "Noto Sans"
                            font.pixelSize: Math.round(26 * view.s)
                        }

                        Text {
                            x: Math.round(600 * view.s)
                            width: Math.round(580 * view.s)
                            anchors.verticalCenter: parent.verticalCenter
                            horizontalAlignment: Text.AlignRight
                            text: line.modelData.value
                            textFormat: Text.PlainText
                            elide: Text.ElideLeft
                            font.bold: true
                            font.family: "Noto Sans"
                            font.pixelSize: Math.round(26 * view.s)
                        }
                    }
                }
            }
        }
    }

    Footer {
        y: Math.round(1832 * view.s)
        s: view.s
        message: view.message
        page: "1 / 1"
    }

    Rail {
        anchors.right: parent.right
        height: parent.height
        s: view.s

        RailButton {
            s: view.s
            text: "Sources"
            onClicked: view.sourcesRequested()
        }

        RailButton {
            objectName: "prefetchButton"
            s: view.s
            caption: "Hors ligne"
            text: view.status.prefetching ? view.status.preDone + "/" + view.status.preTotal : (view.status.uneStored || 0) + "/" + (view.status.uneTotal || 0)
            enabled: !view.status.offline && !view.status.prefetching
            onClicked: view.prefetchRequested()
        }

        RailButton {
            s: view.s
            text: view.status.syncing ? "Synchro…" : "Actualiser"
            enabled: !view.status.syncing
            onClicked: view.refreshRequested()
        }

        RailButton {
            s: view.s
            text: "Précédent"
            enabled: false
        }

        RailButton {
            s: view.s
            text: "Suivant"
            enabled: false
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
