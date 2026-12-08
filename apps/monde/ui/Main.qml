pragma ComponentBehavior: Bound
import QtQuick 2.15
import Qt.labs.settings 1.0
import net.asivery.AppLoad 1.0
import "scene.js" as S

// Monde: explore a generated world by touch. The backend owns the world
// state, the scene cache and the model calls; this file shows scenes,
// reads gestures and keeps the right-hand rail.
Rectangle {
    id: root

    signal close

    function unloading() {
        if (streaming)
            cancelStream();
    }

    // Overridden by the PC tests.
    property string settingsFile: "/home/root/.config/monde.ini"
    property bool mouseIsPen: true

    readonly property real u: width / 1404
    color: "white"

    // ---- state ----

    // "mondes", "themes", "clavier", "confirmer", "scene", "carte"
    property string screen: "mondes"
    property var worlds: []
    property var themes: []
    property string selectedWorld: ""
    property int selectedTheme: -1
    property string seedText: ""

    property string world: ""
    property string worldName: ""
    property var place: null
    property string sceneKind: "lieu"
    property string objectId: ""
    property string sceneTitle: ""
    property string sceneText: ""
    property string headerOverride: ""

    property bool streaming: false
    property string streamKind: ""
    property string streamKey: ""
    property double streamStart: 0
    property int elapsed: 0
    // What was on screen before a stream cleared it, to restore it.
    property string prevKind: ""
    property string prevObject: ""
    property bool keepStatus: false
    property bool restoring: false
    property bool creating: false

    property string status: ""
    property string capName: ""
    property string capText: ""
    property string capExtra: ""

    property var budget: ({ utilises: 0, limite: 0, cout_micro: 0, scenes: 0 })
    property int lastMs: 0
    property bool online: true
    property var mapCells: []
    property string mapHere: ""

    // Request numbers start at a random value: the backend outlives the
    // window, and a late event from a previous window must not match.
    property int lastN: Math.floor(Math.random() * 1000000) * 1000
    property bool gotAny: false
    property bool started: false
    property bool resumed: false

    readonly property bool budgetOut: budget.limite > 0 && budget.limite - budget.utilises < 12000
    readonly property bool strokesPending: sceneView.hasStrokes
    readonly property bool showHintLines: settings.placesSeen < 3 && capName === "" && capText === ""

    Settings {
        id: settings
        fileName: root.settingsFile
        category: "monde"
        property string lastWorld: ""
        property int placesSeen: 0
    }

    AppLoad {
        id: backend
        applicationID: "monde"
        onMessageReceived: (type, contents) => root.receive(contents)
    }

    // AppLoad drops messages sent before the backend connected: repeat the
    // first request until anything comes back.
    Timer {
        interval: 2000
        repeat: true
        running: !root.gotAny
        onTriggered: root.send("mondes", {})
    }

    Timer {
        interval: 2000
        repeat: true
        running: root.streaming
        onTriggered: {
            root.elapsed = Math.round((Date.now() - root.streamStart) / 1000);
            root.status = root.streamVerb() + " " + root.elapsed + " s";
        }
    }

    function send(op, fields) {
        var m = fields || {};
        lastN += 1;
        m.n = lastN;
        m.op = op;
        backend.sendMessage(1, JSON.stringify(m));
        return lastN;
    }

    function cancelStream() {
        backend.sendMessage(1, JSON.stringify({ n: lastN, op: "annuler" }));
    }

    function streamVerb() {
        if (streamKind === "detail")
            return "On s'approche...";
        if (streamKind === "ajout")
            return "Le monde change...";
        return "Le monde se dessine...";
    }

    function receive(contents) {
        var m;
        try {
            m = JSON.parse(contents);
        } catch (e) {
            return;
        }
        gotAny = true;
        if (m.ev === "ready") {
            if (!started) {
                started = true;
                send("mondes", {});
            }
            return;
        }
        if (m.n !== lastN)
            return;
        if (m.budget)
            budget = m.budget;
        if (m.en_ligne !== undefined)
            online = m.en_ligne;
        switch (m.ev) {
        case "mondes": onWorlds(m); break;
        case "debut": onStart(m); break;
        case "tete": if (m.titre) headerOverride = m.titre; break;
        case "traits": if (m.cle === streamKey) sceneView.addPrims(m.traits); break;
        case "scene": onScene(m); break;
        case "carte": onMap(m); break;
        case "erreur": onError(m); break;
        }
    }

    onScreenChanged: if (screen !== "scene" && screen !== "carte") status = ""

    function onWorlds(m) {
        worlds = m.mondes;
        themes = m.themes;
        if (!resumed) {
            resumed = true;
            for (var i = 0; i < worlds.length; i++) {
                if (worlds[i].id === settings.lastWorld) {
                    openWorld(worlds[i].id);
                    return;
                }
            }
        }
        if (selectedWorld === "" && worlds.length > 0)
            selectedWorld = worlds[0].id;
        if (screen !== "themes" && screen !== "clavier")
            screen = "mondes";
    }

    function onStart(m) {
        streamKey = m.cle;
        if (m.base === 0)
            sceneView.clear();
        screen = "scene";
        if (m.cache)
            return;
        streaming = true;
        streamKind = m.genre;
        streamStart = Date.now();
        elapsed = 0;
        status = streamVerb() + " 0 s";
        capName = "";
        capText = "";
        capExtra = "";
    }

    function onScene(m) {
        restoring = false;
        var wasStreaming = streaming;
        streaming = false;
        creating = false;
        world = m.monde;
        worldName = m.nom_monde;
        settings.lastWorld = m.monde;
        var arrived = !place || place.id !== m.lieu.id || sceneKind !== m.genre;
        if (m.genre === "lieu" && (!place || place.id !== m.lieu.id))
            settings.placesSeen = settings.placesSeen + 1;
        place = m.lieu;
        sceneKind = m.genre;
        objectId = m.objet;
        sceneTitle = m.titre;
        sceneText = m.texte;
        headerOverride = "";
        sceneView.groups = m.groupes;
        var seen = {};
        for (var i = 0; i < m.lieu.objets.length; i++)
            if (m.lieu.objets[i].vu)
                seen[m.lieu.objets[i].id] = true;
        sceneView.seen = seen;
        sceneView.selected = null;
        if (!m.cache && m.stats)
            lastMs = m.stats.total_ms;
        if (m.ajout) {
            sceneView.clearStrokes();
            capName = "Ajouté : " + m.ajout + ".";
            capText = "";
            capExtra = "";
        } else if (arrived || wasStreaming) {
            capName = "";
            capText = "";
            capExtra = "";
        }
        if (keepStatus)
            keepStatus = false;
        else if (wasStreaming)
            status = "Dessiné en " + S.seconds(m.stats.total_ms) + ".";
        else
            status = "";
        if (screen !== "carte")
            screen = "scene";
        else
            screen = "scene";
    }

    function onMap(m) {
        capName = "";
        capText = "";
        capExtra = "";
        mapCells = m.cases;
        mapHere = m.ici;
        worldName = m.nom_monde;
        var visited = 0, unknown = 0;
        for (var i = 0; i < m.cases.length; i++) {
            if (m.cases[i].visite)
                visited++;
            else
                unknown++;
        }
        status = visited + (visited > 1 ? " lieux visités, " : " lieu visité, ") + unknown + (unknown > 1 ? " passages inconnus." : " passage inconnu.");
        screen = "carte";
    }

    function onError(m) {
        var hadStream = streaming;
        // An error answering a restore request ends the restore.
        var wasRestore = restoring;
        restoring = false;
        if (wasRestore)
            keepStatus = false;
        streaming = false;
        status = m.message;
        if (m.code === "budget" || m.code === "hors_ligne" || m.code === "place" || m.code === "cle") {
            capName = m.message;
            capText = "";
            capExtra = "";
        }
        if (creating) {
            creating = false;
            screen = "themes";
            // Set again: leaving the scene screen clears the status line.
            status = m.message;
            return;
        }
        // Show what was there before the stream, once: a restore that
        // fails itself is not restored again.
        if (hadStream && world !== "" && !wasRestore) {
            restoring = true;
            keepStatus = true;
            if (prevKind === "detail")
                send("voir", { monde: world, objet: prevObject });
            else
                send("lieu", { monde: world });
        } else if (world === "" && screen === "scene") {
            screen = "mondes";
        }
    }

    // ---- actions ----

    function remember() {
        prevKind = sceneKind;
        prevObject = objectId;
    }

    function openWorld(id) {
        world = id;
        place = null;
        sceneView.clearStrokes();
        prevKind = "lieu";
        send("ouvrir", { monde: id });
    }

    function createWorld() {
        var fields = {};
        if (selectedTheme >= 0 && selectedTheme < themes.length)
            fields.theme = themes[selectedTheme].id;
        else
            fields.graine = seedText;
        creating = true;
        world = "";
        place = null;
        headerOverride = "Un monde naît...";
        sceneView.clearStrokes();
        send("creer", fields);
    }

    function refusePending() {
        status = "Dessin en attente : Ajouter au monde ou Annuler.";
    }

    function describe(g) {
        if (!g) {
            sceneView.selected = null;
            return;
        }
        sceneView.selected = g;
        capName = g.nom || "";
        capText = g.desc || "";
        capExtra = "";
        if (S.isObject(g) && sceneKind === "lieu" && !sceneView.seen[g.id])
            capExtra = "Toucher pour regarder de près.";
    }

    function onSceneTap(sx, sy) {
        if (streaming)
            return;
        var obj = sceneKind === "lieu" ? S.hitTest(sceneView.groups, sx, sy, true) : null;
        if (obj === null) {
            var g = S.hitTest(sceneView.groups, sx, sy, false);
            if (g !== null)
                describe(g);
            return;
        }
        if (strokesPending) {
            refusePending();
            return;
        }
        describe(obj);
        capExtra = "";
        remember();
        headerOverride = obj.nom || "";
        send("voir", { monde: world, objet: obj.id });
    }

    function onSceneLongPress(sx, sy) {
        if (streaming)
            return;
        describe(S.hitTest(sceneView.groups, sx, sy, false));
    }

    function walk(dir) {
        if (streaming)
            return;
        if (strokesPending) {
            refusePending();
            return;
        }
        if (sceneKind === "detail") {
            if (dir === "s")
                backToPlace();
            return;
        }
        var e = S.exitOf(place, dir);
        if (e === null) {
            status = "Pas de passage vers " + S.article(dir) + ".";
            return;
        }
        remember();
        headerOverride = "Vers " + S.article(dir) + "...";
        send("aller", { monde: world, dir: dir });
    }

    function backToPlace() {
        remember();
        send("lieu", { monde: world });
    }

    function toggleMap() {
        if (streaming)
            return;
        if (screen === "carte") {
            screen = "scene";
            status = "";
            return;
        }
        if (strokesPending) {
            refusePending();
            return;
        }
        send("carte", { monde: world });
    }

    function back() {
        if (streaming) {
            cancelStream();
            return;
        }
        if (screen === "carte") {
            screen = "scene";
            status = "";
        } else if (screen === "scene") {
            if (strokesPending) {
                refusePending();
                return;
            }
            if (sceneKind === "detail") {
                backToPlace();
            } else {
                settings.lastWorld = "";
                world = "";
                status = "";
                send("mondes", {});
            }
        } else if (screen === "themes") {
            screen = "mondes";
        } else if (screen === "clavier") {
            screen = "themes";
        } else if (screen === "confirmer") {
            screen = "mondes";
        }
    }

    function addToWorld() {
        if (!strokesPending || streaming || sceneKind !== "lieu")
            return;
        remember();
        send("ajouter", { monde: world, traits: sceneView.strokes });
    }

    function cancel() {
        if (streaming)
            cancelStream();
        else if (strokesPending) {
            sceneView.clearStrokes();
            status = "";
        }
    }

    function quit() {
        if (streaming)
            cancelStream();
        root.close();
    }

    function frenchDate(iso) {
        var d = new Date(iso);
        var months = ["janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."];
        return d.getDate() + " " + months[d.getMonth()];
    }

    // ---- layout: content column ----

    Item {
        id: content
        x: 0
        y: 0
        width: 1204 * root.u
        height: parent.height

        // Header (system swipe zone, no touch target).
        Text {
            id: header
            x: 24 * root.u
            y: 14 * root.u
            width: parent.width - 48 * root.u
            text: {
                if (root.screen === "mondes" || root.screen === "confirmer")
                    return "Mondes";
                if (root.screen === "themes")
                    return "Choisir une graine";
                if (root.screen === "clavier")
                    return "Votre graine";
                if (root.screen === "carte")
                    return root.worldName;
                if (root.headerOverride !== "")
                    return root.headerOverride;
                if (root.sceneKind === "detail" && root.place)
                    return root.place.titre + " › " + root.sceneTitle;
                return root.sceneTitle;
            }
            font.pixelSize: 44 * root.u
            font.bold: true
            font.family: "Noto Serif"
            elide: Text.ElideRight
        }
        Text {
            x: 24 * root.u
            y: 72 * root.u
            width: parent.width - 48 * root.u
            visible: root.screen === "scene"
            text: root.worldName
            font.pixelSize: 26 * root.u
            font.family: "Noto Sans"
            font.italic: true
            elide: Text.ElideRight
        }

        // North band.
        Text {
            id: northLabel
            y: 124 * root.u
            width: parent.width
            height: 40 * root.u
            visible: root.screen === "scene" && root.sceneKind === "lieu" && root.place !== null && !root.streaming
            text: "↑ Nord : " + S.exitText(root.place, "n")
            color: S.exitOf(root.place, "n") ? "black" : "#909090"
            horizontalAlignment: Text.AlignHCenter
            verticalAlignment: Text.AlignVCenter
            font.pixelSize: 28 * root.u
            font.family: "Noto Sans"
            elide: Text.ElideMiddle
            MouseArea {
                anchors.fill: parent
                pressAndHoldInterval: S.LONG_PRESS_MS
                onPressAndHold: root.capName = S.rumourLine(root.place, "n")
            }
        }

        SceneView {
            id: sceneView
            objectName: "sceneView"
            y: 168 * root.u
            width: parent.width
            height: parent.width
            visible: root.screen === "scene"
            screenScale: 1 / root.u
            mouseIsPen: root.mouseIsPen
            inputEnabled: !root.streaming
            penEnabled: root.sceneKind === "lieu" && root.world !== ""
            onTapped: (sx, sy) => root.onSceneTap(sx, sy)
            onLongPressed: (sx, sy) => root.onSceneLongPress(sx, sy)
            onSwiped: dir => root.walk(dir)
            onPinchedIn: if (!root.streaming && !root.strokesPending) root.toggleMap()
            onStrokeStarted: {
                showHints = false;
                root.status = "Dessin en attente.";
            }
        }

        // Exit ticks on the scene edges.
        Repeater {
            model: root.screen === "scene" && root.sceneKind === "lieu" && !root.streaming ? ["n", "e", "s", "o"] : []
            delegate: Rectangle {
                required property string modelData
                readonly property var exit: S.exitOf(root.place, modelData)
                readonly property bool horizontal: modelData === "n" || modelData === "s"
                visible: exit !== null
                width: (horizontal ? 120 : 10) * root.u
                height: (horizontal ? 10 : 120) * root.u
                x: modelData === "o" ? 0 : modelData === "e" ? content.width - width : (content.width - width) / 2
                y: modelData === "n" ? sceneView.y : modelData === "s" ? sceneView.y + sceneView.height - height : sceneView.y + (sceneView.height - height) / 2
                color: exit && exit.visite ? "black" : "white"
                border.color: "black"
                border.width: 2 * root.u
            }
        }

        MapView {
            id: mapView
            y: 168 * root.u
            width: parent.width
            height: parent.width
            u: root.u
            visible: root.screen === "carte"
            cells: root.mapCells
            here: root.mapHere
            onCellTapped: c => {
                if (c.id === root.mapHere) {
                    root.toggleMap();
                } else if (!c.visite) {
                    root.status = "Lieu inconnu : il faut y aller à pied.";
                } else {
                    root.remember();
                    root.send("sauter", { monde: root.world, lieu: c.id });
                }
            }
            onCellLongPressed: c => {
                root.capName = c.visite ? c.titre : "Lieu inconnu";
                root.capText = c.visite ? "" : "On en parle : " + c.titre;
                root.capExtra = "";
            }
            onPinchedOut: root.toggleMap()
        }

        // South band.
        Row {
            y: 1374 * root.u
            width: parent.width
            height: 44 * root.u
            visible: root.screen === "scene" && root.place !== null && !root.streaming
            Repeater {
                model: root.sceneKind === "lieu" ? ["o", "s", "e"] : ["back"]
                delegate: Text {
                    required property string modelData
                    width: root.sceneKind === "lieu" ? content.width / 3 : content.width
                    height: 44 * root.u
                    text: modelData === "back" ? "↓ Retour au lieu"
                        : modelData === "o" ? "← Ouest : " + S.exitText(root.place, "o")
                        : modelData === "s" ? "↓ Sud : " + S.exitText(root.place, "s")
                        : "Est : " + S.exitText(root.place, "e") + " →"
                    color: modelData === "back" || S.exitOf(root.place, modelData) ? "black" : "#909090"
                    horizontalAlignment: modelData === "o" ? Text.AlignLeft : modelData === "e" ? Text.AlignRight : Text.AlignHCenter
                    verticalAlignment: Text.AlignVCenter
                    leftPadding: 12 * root.u
                    rightPadding: 12 * root.u
                    font.pixelSize: 26 * root.u
                    font.family: "Noto Sans"
                    elide: Text.ElideRight
                    MouseArea {
                        anchors.fill: parent
                        pressAndHoldInterval: S.LONG_PRESS_MS
                        onPressAndHold: if (parent.modelData !== "back") root.capName = S.rumourLine(root.place, parent.modelData)
                    }
                }
            }
        }

        // Caption panel.
        Column {
            x: 24 * root.u
            y: 1430 * root.u
            width: parent.width - 48 * root.u
            height: 270 * root.u
            visible: root.screen === "scene" || root.screen === "carte"
            spacing: 6 * root.u
            Text {
                width: parent.width
                visible: text !== ""
                text: root.capName
                font.pixelSize: 34 * root.u
                font.bold: true
                font.family: "Noto Serif"
                wrapMode: Text.Wrap
                maximumLineCount: 2
                elide: Text.ElideRight
            }
            Text {
                width: parent.width
                visible: text !== ""
                text: root.capName === "" && root.capText === "" ? (root.showHintLines ? "" : root.sceneText) : root.capText
                font.pixelSize: 29 * root.u
                font.family: "Noto Serif"
                wrapMode: Text.Wrap
                maximumLineCount: 5
                elide: Text.ElideRight
                lineHeight: 1.1
            }
            Text {
                width: parent.width
                visible: text !== ""
                text: root.capExtra
                font.pixelSize: 26 * root.u
                font.italic: true
                font.family: "Noto Sans"
            }
            Text {
                width: parent.width
                visible: root.showHintLines && root.screen === "scene"
                text: "Toucher un objet : regarder de près.   Appui long : décrire.\nGlisser : marcher.   Pincer ou Carte : la carte.   Crayon : ajouter au monde."
                font.pixelSize: 25 * root.u
                font.family: "Noto Sans"
                color: "#404040"
                wrapMode: Text.Wrap
            }
        }

        // Status line.
        Text {
            x: 24 * root.u
            y: 1704 * root.u
            width: parent.width - 48 * root.u
            height: 46 * root.u
            text: root.status
            font.pixelSize: 28 * root.u
            font.family: "Noto Sans"
            verticalAlignment: Text.AlignVCenter
            elide: Text.ElideRight
        }

        // ---- world list ----
        Column {
            y: 140 * root.u
            width: parent.width
            visible: root.screen === "mondes"
            Text {
                visible: root.worlds.length === 0
                x: 24 * root.u
                text: "Aucun monde. Appuyez sur Nouveau monde."
                font.pixelSize: 32 * root.u
                font.family: "Noto Sans"
            }
            Repeater {
                model: root.worlds
                delegate: Rectangle {
                    required property var modelData
                    width: content.width
                    height: 180 * root.u
                    color: "white"
                    Rectangle {
                        visible: root.selectedWorld === parent.modelData.id
                        width: 12 * root.u
                        height: parent.height - 20 * root.u
                        y: 10 * root.u
                        color: "black"
                    }
                    Column {
                        x: 36 * root.u
                        y: 20 * root.u
                        width: parent.width - 60 * root.u
                        spacing: 6 * root.u
                        Text {
                            width: parent.width
                            text: parent.parent.modelData.nom
                            font.pixelSize: 40 * root.u
                            font.bold: true
                            font.family: "Noto Serif"
                            elide: Text.ElideRight
                        }
                        Text {
                            width: parent.width
                            text: "Ici : " + (parent.parent.modelData.ici || "?")
                            font.pixelSize: 26 * root.u
                            font.family: "Noto Sans"
                            elide: Text.ElideRight
                        }
                        Text {
                            width: parent.width
                            readonly property var w: parent.parent.modelData
                            text: w.lieux + (w.lieux > 1 ? " lieux visités. " : " lieu visité. ") + "Dernière visite : " + root.frenchDate(w.maj) + ", " + Math.max(1, Math.round(w.octets / 100000) / 10).toString().replace(".", ",") + " Mo."
                            font.pixelSize: 24 * root.u
                            font.family: "Noto Sans"
                            color: "#404040"
                            elide: Text.ElideRight
                        }
                    }
                    Rectangle {
                        width: parent.width
                        height: 1
                        y: parent.height - 1
                        color: "#808080"
                    }
                    MouseArea {
                        anchors.fill: parent
                        onClicked: {
                            if (root.selectedWorld === parent.modelData.id)
                                root.openWorld(parent.modelData.id);
                            else
                                root.selectedWorld = parent.modelData.id;
                        }
                    }
                }
            }
        }

        // ---- delete confirmation ----
        Text {
            x: 24 * root.u
            y: 200 * root.u
            width: parent.width - 48 * root.u
            visible: root.screen === "confirmer"
            readonly property var w: {
                for (var i = 0; i < root.worlds.length; i++)
                    if (root.worlds[i].id === root.selectedWorld)
                        return root.worlds[i];
                return null;
            }
            text: w ? "Supprimer « " + w.nom + " » ? " + w.lieux + (w.lieux > 1 ? " lieux" : " lieu") + " et leurs dessins seront effacés pour de bon." : ""
            font.pixelSize: 36 * root.u
            font.family: "Noto Serif"
            wrapMode: Text.Wrap
        }

        // ---- theme picker ----
        Column {
            y: 140 * root.u
            width: parent.width
            visible: root.screen === "themes"
            Repeater {
                model: root.themes.length + 1
                delegate: Rectangle {
                    required property int index
                    readonly property bool custom: index === root.themes.length
                    width: content.width
                    height: 190 * root.u
                    Rectangle {
                        visible: root.selectedTheme === parent.index
                        width: 12 * root.u
                        height: parent.height - 20 * root.u
                        y: 10 * root.u
                        color: "black"
                    }
                    Column {
                        x: 36 * root.u
                        y: 16 * root.u
                        width: parent.width - 60 * root.u
                        spacing: 4 * root.u
                        Text {
                            width: parent.width
                            text: parent.parent.custom ? "Écrire ma propre graine..." : root.themes[parent.parent.index].nom
                            font.pixelSize: 36 * root.u
                            font.bold: true
                            font.family: "Noto Serif"
                        }
                        Text {
                            width: parent.width
                            text: parent.parent.custom ? (root.seedText !== "" ? root.seedText : "Une phrase de dix lettres au moins.") : root.themes[parent.parent.index].graine
                            font.pixelSize: 24 * root.u
                            font.family: "Noto Sans"
                            color: "#404040"
                            wrapMode: Text.Wrap
                            maximumLineCount: 3
                            elide: Text.ElideRight
                        }
                    }
                    Rectangle {
                        width: parent.width
                        height: 1
                        y: parent.height - 1
                        color: "#808080"
                    }
                    MouseArea {
                        anchors.fill: parent
                        onClicked: {
                            root.selectedTheme = parent.index;
                            if (parent.custom)
                                root.screen = "clavier";
                        }
                    }
                }
            }
        }

        // ---- keyboard ----
        Rectangle {
            x: 24 * root.u
            y: 150 * root.u
            width: parent.width - 48 * root.u
            height: 300 * root.u
            visible: root.screen === "clavier"
            border.color: "black"
            border.width: 2 * root.u
            Text {
                anchors.fill: parent
                anchors.margins: 16 * root.u
                text: keyboard.text + "|"
                font.pixelSize: 38 * root.u
                font.family: "Noto Serif"
                wrapMode: Text.Wrap
            }
        }
        Keyboard {
            id: keyboard
            x: 24 * root.u
            y: 900 * root.u
            u: root.u
            visible: root.screen === "clavier"
            onTextChanged: root.seedText = text
        }
    }

    // ---- rail ----

    Rectangle {
        x: 1204 * root.u
        width: 2
        height: parent.height
        color: "black"
    }

    Item {
        id: rail
        x: 1204 * root.u
        width: 200 * root.u
        height: parent.height

        Column {
            x: 16 * root.u
            y: 136 * root.u
            width: 172 * root.u
            spacing: 4 * root.u
            visible: root.screen === "scene" || root.screen === "carte" || root.screen === "mondes"
            Rectangle {
                width: parent.width
                height: jetons.implicitHeight + 8 * root.u
                color: root.budgetOut ? "black" : "white"
                Text {
                    id: jetons
                    x: 4 * root.u
                    y: 4 * root.u
                    width: parent.width - 8 * root.u
                    text: "Jetons du jour"
                    color: root.budgetOut ? "white" : "black"
                    font.pixelSize: 22 * root.u
                    wrapMode: Text.Wrap
                    font.bold: true
                    font.family: "Noto Sans"
                }
            }
            Text {
                width: parent.width
                text: S.thousands(root.budget.utilises) + "\n/ " + S.thousands(root.budget.limite)
                font.pixelSize: 24 * root.u
                font.family: "Noto Sans"
            }
            Text {
                width: parent.width
                text: "Coût : " + S.cents(root.budget.cout_micro)
                font.pixelSize: 22 * root.u
                font.family: "Noto Sans"
            }
            Text {
                width: parent.width
                text: "Dernière scène :\n" + (root.lastMs > 0 ? S.seconds(root.lastMs) : "-")
                font.pixelSize: 22 * root.u
                font.family: "Noto Sans"
            }
            Text {
                width: parent.width
                text: root.online ? "En ligne" : "Hors ligne"
                font.pixelSize: 22 * root.u
                font.bold: !root.online
                font.family: "Noto Sans"
            }
        }

        readonly property bool inWorld: root.screen === "scene" || root.screen === "carte"

        RailButton {
            u: root.u
            slot: 6
            label: rail.inWorld ? "Ajouter au monde" : root.screen === "confirmer" ? "Oui, supprimer" : " "
            lit: rail.inWorld ? (root.strokesPending && root.sceneKind === "lieu" && !root.streaming && root.screen === "scene" && !root.budgetOut) : root.screen === "confirmer"
            onClicked: {
                if (!lit)
                    return;
                if (rail.inWorld) {
                    root.addToWorld();
                } else {
                    root.send("supprimer", { monde: root.selectedWorld });
                    if (settings.lastWorld === root.selectedWorld)
                        settings.lastWorld = "";
                    root.selectedWorld = "";
                    root.screen = "mondes";
                }
            }
        }
        RailButton {
            u: root.u
            slot: 5
            label: rail.inWorld ? "Annuler" : root.screen === "mondes" ? "Supprimer" : " "
            lit: rail.inWorld ? (root.streaming || root.strokesPending) : (root.screen === "mondes" && root.selectedWorld !== "")
            onClicked: {
                if (!lit)
                    return;
                if (rail.inWorld)
                    root.cancel();
                else
                    root.screen = "confirmer";
            }
        }
        RailButton {
            u: root.u
            slot: 4
            label: rail.inWorld ? "Indices" : root.screen === "mondes" ? "Nouveau monde" : " "
            inverted: sceneView.showHints
            lit: rail.inWorld ? (root.screen === "scene" && !root.streaming) : (root.screen === "mondes" && root.worlds.length < 8)
            onClicked: {
                if (rail.inWorld) {
                    if (!lit)
                        return;
                    sceneView.showHints = !sceneView.showHints;
                    var n = 0, seen = 0;
                    for (var i = 0; i < sceneView.groups.length; i++) {
                        if (S.isObject(sceneView.groups[i])) {
                            n++;
                            if (sceneView.seen[sceneView.groups[i].id])
                                seen++;
                        }
                    }
                    if (sceneView.showHints)
                        root.status = n === 0 ? "Aucun objet ici." : n + (n > 1 ? " objets, " : " objet, ") + seen + " déjà vu" + (seen > 1 ? "s" : "") + " de près.";
                } else if (root.screen === "mondes") {
                    if (!lit) {
                        root.status = "Huit mondes au plus. Supprimez-en un pour en créer un autre.";
                        return;
                    }
                    root.selectedTheme = -1;
                    root.screen = "themes";
                }
            }
        }
        RailButton {
            u: root.u
            slot: 3
            label: rail.inWorld ? "Carte" : root.screen === "mondes" ? "Ouvrir" : (root.screen === "themes" || root.screen === "clavier") ? "Créer" : " "
            inverted: root.screen === "carte"
            lit: {
                if (rail.inWorld)
                    return !root.streaming;
                if (root.screen === "mondes")
                    return root.selectedWorld !== "";
                if (root.screen === "themes")
                    return root.selectedTheme >= 0 && (root.selectedTheme < root.themes.length || root.seedText.length >= 10) && !root.budgetOut;
                if (root.screen === "clavier")
                    return root.seedText.length >= 10 && !root.budgetOut;
                return false;
            }
            onClicked: {
                if (!lit)
                    return;
                if (rail.inWorld)
                    root.toggleMap();
                else if (root.screen === "mondes")
                    root.openWorld(root.selectedWorld);
                else
                    root.createWorld();
            }
        }
        RailButton {
            u: root.u
            slot: 2
            label: "Retour"
            lit: root.screen !== "mondes"
            onClicked: if (lit) root.back()
        }
        RailButton {
            u: root.u
            slot: 1
            label: "Fermer"
            onClicked: root.quit()
        }
    }

    // Close gesture: a finger swipe up from the very bottom edge. The
    // handler only watches (passive grab), so buttons keep their taps.
    PointHandler {
        id: closeSwipe
        acceptedDevices: PointerDevice.TouchScreen
        target: null
        property point from
        onActiveChanged: {
            if (active) {
                from = point.position;
                return;
            }
            if (from.y >= 1752 * root.u && from.y - point.position.y >= 374 * root.u)
                root.quit();
        }
    }
}
