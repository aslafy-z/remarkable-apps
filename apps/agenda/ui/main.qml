pragma ComponentBehavior: Bound
import QtQuick 2.15
import net.asivery.AppLoad 1.0
import "Dates.js" as D

// Agenda for AppLoad: the user's Google calendars, read from their secret
// iCal addresses by the backend, which keeps a copy for offline use.
//
// Views: month, week, day, list, and cals (subscriptions and the QR code
// of the phone page that adds calendars). An event opens in a panel over
// the lower part of the view. Every control is in the rail on the right
// edge, stacked from the bottom; swipes turn periods, a swipe up from the
// bottom edge closes the app.
//
// Messages are JSON objects of AppLoad type 1. Requests carry "op" and a
// "req" number that the answer echoes. Events carry "ev": ready, state
// (also pushed with req 0 after a download), range, detail, pair, paired,
// error.
Rectangle {
    id: root

    // AppLoad contract: emitting close() closes the application, and
    // unloading() is called before the frontend is destroyed.
    signal close

    function unloading() {
        watchdog.stop();
        noticeTimer.stop();
        clock.stop();
    }

    // Layout scale, 1 on the 1404 px wide screen of the rM2.
    readonly property real s: width > 0 ? Math.max(0.3, width / 1404) : 1

    property alias endpoint: appload

    property string view: "month"
    // The calendar view to come back to from cals.
    property string mainView: "month"
    // Views left by opening a day, for Back.
    property var trail: []
    property var cursor: D.midnight(new Date())
    property var now: new Date()
    readonly property string today: D.iso(now)

    property int requestId: 0
    property bool backendSeen: false

    property var cals: []
    property bool syncing: false
    property int gen: -1
    property bool stateSeen: false

    property var days: []
    property string daysFrom: ""
    property int rangeReq: 0
    property bool loaded: false
    property int listPage: 0
    property bool wantLastPage: false

    property bool detailOpen: false
    property var detail: null
    property int detailReq: 0
    property int detailPage: 0

    property string pairUrl: ""
    property string pairError: ""
    property int pairReq: 0
    property bool firstPairing: false

    property string notice: ""

    readonly property bool calendarView: view !== "cals"
    readonly property int shownCals: cals.filter(c => !c.hidden).length
    readonly property bool markers: shownCals > 1
    readonly property var period: D.period(view === "cals" ? mainView : view, cursor)
    readonly property bool current: loaded && daysFrom === D.iso(period.from) && days.length === period.days
    readonly property int listRowsFit: Math.max(4, Math.floor((height - Math.round(120 * s)) / Math.round(60 * s)))
    readonly property var listPages: D.paginate(view === "list" && current ? D.listRows(days) : [], listRowsFit)
    readonly property int detailPages: detailPanel.pageCount

    anchors.fill: parent
    color: "white"

    function send(payload) {
        requestId += 1;
        payload.req = requestId;
        appload.sendMessage(1, JSON.stringify(payload));
        return requestId;
    }

    function askState() {
        send({ op: "state" });
    }

    function requestRange() {
        const p = period;
        rangeReq = send({ op: "range", from: D.iso(p.from), days: p.days });
    }

    function showNotice(text) {
        notice = text;
        noticeTimer.restart();
    }

    function handleMessage(type, contents) {
        if (type !== 1)
            return;
        let ev;
        try {
            ev = JSON.parse(contents);
        } catch (e) {
            return;
        }
        backendSeen = true;
        switch (ev.ev) {
        case "ready":
            askState();
            break;
        case "state":
            onState(ev);
            break;
        case "range":
            onRange(ev);
            break;
        case "detail":
            if (ev.req === detailReq)
                detail = ev.detail;
            break;
        case "pair":
            if (ev.req === pairReq) {
                pairUrl = ev.url;
                pairError = "";
                pairReq = 0;
            }
            break;
        case "paired":
            showNotice("Ajouté : " + (ev.added || []).join(", "));
            if (firstPairing) {
                firstPairing = false;
                setView("month");
            }
            break;
        case "error":
            onError(ev);
            break;
        }
    }

    function onState(ev) {
        const first = !stateSeen;
        stateSeen = true;
        cals = ev.cals || [];
        syncing = ev.syncing === true;
        if (ev.gen !== gen || !loaded) {
            gen = ev.gen;
            requestRange();
        }
        if (first && cals.length === 0) {
            firstPairing = true;
            view = "cals";
            addCalendars();
        }
    }

    function onRange(ev) {
        if (ev.req !== rangeReq)
            return;
        days = ev.days || [];
        daysFrom = ev.from;
        loaded = true;
        if (wantLastPage) {
            wantLastPage = false;
            listPage = listPages.length - 1;
        } else if (listPage >= listPages.length) {
            listPage = 0;
        }
    }

    function onError(ev) {
        if (ev.op === "pair" && ev.req === pairReq) {
            pairError = "Impossible d'ouvrir la page : " + ev.message;
            pairReq = 0;
            return;
        }
        if (ev.op === "detail" && ev.req === detailReq) {
            closeDetail();
        }
        showNotice(ev.message);
    }

    // Navigation.

    function setView(v) {
        closeDetail();
        trail = [];
        listPage = 0;
        if (v !== "cals")
            mainView = v;
        view = v;
        if (v !== "cals")
            requestRange();
    }

    function go(n) {
        closeDetail();
        cursor = D.step(view, cursor, n);
        listPage = 0;
        requestRange();
    }

    function goToday() {
        closeDetail();
        cursor = D.midnight(new Date());
        listPage = 0;
        if (view === "cals")
            setView(mainView);
        else
            requestRange();
    }

    function openDay(iso) {
        closeDetail();
        trail = trail.concat([view]);
        cursor = D.parse(iso);
        view = "day";
        mainView = "day";
        requestRange();
    }

    function next() {
        if (detailOpen) {
            if (detailPage + 1 < detailPages)
                detailPage += 1;
            return;
        }
        if (view === "cals")
            return;
        if (view === "list" && listPage + 1 < listPages.length) {
            listPage += 1;
            return;
        }
        go(1);
    }

    function previous() {
        if (detailOpen) {
            if (detailPage > 0)
                detailPage -= 1;
            return;
        }
        if (view === "cals")
            return;
        if (view === "list" && listPage > 0) {
            listPage -= 1;
            return;
        }
        if (view === "list")
            wantLastPage = true;
        go(-1);
    }

    readonly property bool canBack: detailOpen || view === "cals" || trail.length > 0
    readonly property bool canPrevious: view !== "cals" && (!detailOpen || detailPage > 0)
    readonly property bool canNext: view !== "cals" && (!detailOpen || detailPage + 1 < detailPages)

    function back() {
        if (detailOpen) {
            closeDetail();
            return;
        }
        if (view === "cals") {
            setView(mainView);
            return;
        }
        if (trail.length > 0) {
            const v = trail[trail.length - 1];
            trail = trail.slice(0, -1);
            mainView = v;
            view = v;
            listPage = 0;
            requestRange();
        }
    }

    function openEvent(key) {
        detail = null;
        detailPage = 0;
        detailOpen = true;
        detailReq = send({ op: "detail", k: key });
    }

    function closeDetail() {
        detailOpen = false;
        detail = null;
        detailReq = 0;
        detailPage = 0;
    }

    function openCals() {
        closeDetail();
        trail = [];
        view = "cals";
        askState();
    }

    function addCalendars() {
        pairError = "";
        pairReq = send({ op: "pair" });
    }

    function refresh() {
        send({ op: "sync" });
    }

    AppLoad {
        id: appload
        applicationID: "agenda"
        onMessageReceived: (type, contents) => root.handleMessage(type, contents)
    }

    // AppLoad drops what the frontend sends before the backend connected:
    // ask again until something comes back.
    Timer {
        id: watchdog
        interval: 2000
        repeat: true
        running: !root.backendSeen
        onTriggered: root.askState()
    }

    Timer {
        id: noticeTimer
        interval: 6000
        onTriggered: root.notice = ""
    }

    // Moves "today" at midnight; nothing on screen depends on the minute.
    Timer {
        id: clock
        interval: 60000
        repeat: true
        running: true
        onTriggered: {
            const n = new Date();
            if (!D.sameDay(n, root.now))
                root.now = n;
        }
    }

    Item {
        id: content
        anchors.left: parent.left
        anchors.right: rail.left
        height: parent.height

        TitleBar {
            id: bar
            width: parent.width
            s: root.s
            title: root.view === "cals" ? "Agendas" : D.title(root.view, root.cursor)
            subtitle: root.syncLine()
            aside: {
                if (root.view !== "cals" && !root.current)
                    return "Chargement…";
                if (root.view === "list" && root.listPages.length > 1)
                    return "Page " + (root.listPage + 1) + " / " + root.listPages.length;
                return "";
            }
        }

        Item {
            id: body
            anchors.top: bar.bottom
            anchors.bottom: parent.bottom
            width: parent.width

            MonthView {
                objectName: "monthView"
                anchors.fill: parent
                visible: root.view === "month"
                s: root.s
                days: root.view === "month" && root.current ? root.days : []
                cursor: root.cursor
                today: root.today
                onDayTapped: date => root.openDay(date)
            }

            WeekView {
                objectName: "weekView"
                anchors.fill: parent
                visible: root.view === "week"
                s: root.s
                days: root.view === "week" && root.current ? root.days : []
                cursor: root.cursor
                today: root.today
                markers: root.markers
                onDayTapped: date => root.openDay(date)
                onEventTapped: key => root.openEvent(key)
            }

            DayView {
                objectName: "dayView"
                anchors.fill: parent
                visible: root.view === "day"
                s: root.s
                day: root.view === "day" && root.current ? root.days[0] : null
                markers: root.markers
                onEventTapped: key => root.openEvent(key)
            }

            AgendaList {
                objectName: "listView"
                anchors.fill: parent
                visible: root.view === "list"
                s: root.s
                rows: root.listPages[Math.min(root.listPage, root.listPages.length - 1)]
                today: root.today
                markers: root.markers
                loaded: root.current
                onDayTapped: date => root.openDay(date)
                onEventTapped: key => root.openEvent(key)
            }

            Calendars {
                objectName: "calsView"
                anchors.fill: parent
                anchors.topMargin: Math.round(8 * root.s)
                visible: root.view === "cals"
                s: root.s
                list: root.cals
                url: root.pairUrl
                error: root.pairError
                asking: root.pairReq !== 0
                now: root.now
                onToggle: (id, hidden) => root.send({ op: "hide", id: id, hidden: hidden })
                onRemove: id => root.send({ op: "remove", id: id })
            }

            DetailPanel {
                id: detailPanel
                objectName: "detailPanel"
                visible: root.detailOpen
                anchors.bottom: parent.bottom
                width: parent.width
                height: Math.round(parent.height * 0.6)
                s: root.s
                detail: root.detail
                loading: root.detailOpen && root.detail === null
                markers: root.markers
                page: root.detailPage
            }
        }

        Rectangle {
            objectName: "notice"
            visible: root.notice !== ""
            anchors.bottom: parent.bottom
            anchors.bottomMargin: Math.round(40 * root.s)
            anchors.horizontalCenter: parent.horizontalCenter
            width: Math.min(parent.width - Math.round(80 * root.s), noticeText.implicitWidth + Math.round(64 * root.s))
            height: noticeText.implicitHeight + Math.round(36 * root.s)
            radius: Math.round(20 * root.s)
            color: "black"

            Text {
                id: noticeText
                anchors.centerIn: parent
                width: Math.min(implicitWidth, content.width - Math.round(140 * root.s))
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
                text: root.notice
                color: "white"
                font.family: "Noto Sans"
                font.pixelSize: Math.round(28 * root.s)
            }
        }
    }

    function syncLine() {
        if (cals.length === 0)
            return "Aucun agenda";
        if (syncing)
            return "Synchronisation…";
        let newest = 0;
        let failed = 0;
        for (const c of cals) {
            newest = Math.max(newest, c.synced || 0);
            if (c.error)
                failed += 1;
        }
        const hidden = cals.length - shownCals;
        let line = "Synchro " + D.at(newest, now);
        if (failed === cals.length)
            line = "Hors ligne · " + D.at(newest, now);
        else if (failed > 0)
            line = "Synchro " + D.at(newest, now) + " · " + failed + " agenda" + (failed > 1 ? "s" : "") + " en échec";
        if (hidden > 0)
            line += " · " + hidden + " masqué" + (hidden > 1 ? "s" : "");
        return line;
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: root.s

        RailButton {
            objectName: "addButton"
            visible: root.view === "cals"
            s: root.s
            selected: true
            text: root.pairUrl !== "" ? "Autre QR" : "Ajouter"
            enabled: root.pairReq === 0
            onClicked: root.addCalendars()
        }
        RailButton {
            objectName: "calsButton"
            s: root.s
            text: "Agendas"
            selected: root.view === "cals"
            onClicked: root.openCals()
        }
        RailButton {
            objectName: "syncButton"
            s: root.s
            text: root.syncing ? "Synchro…" : "Actualiser"
            textSize: 24
            enabled: !root.syncing && root.cals.length > 0
            onClicked: root.refresh()
        }
        Item {
            width: 1
            height: Math.round(14 * root.s)
        }
        RailButton {
            objectName: "monthButton"
            s: root.s
            text: "Mois"
            selected: root.view === "month"
            onClicked: root.setView("month")
        }
        RailButton {
            objectName: "weekButton"
            s: root.s
            text: "Semaine"
            selected: root.view === "week"
            onClicked: root.setView("week")
        }
        RailButton {
            objectName: "dayButton"
            s: root.s
            text: "Jour"
            selected: root.view === "day"
            onClicked: root.setView("day")
        }
        RailButton {
            objectName: "listButton"
            s: root.s
            text: "Liste"
            selected: root.view === "list"
            onClicked: root.setView("list")
        }
        Item {
            width: 1
            height: Math.round(14 * root.s)
        }
        RailButton {
            objectName: "todayButton"
            s: root.s
            text: "Aujourd'hui"
            textSize: 22
            onClicked: root.goToday()
        }
        RailButton {
            objectName: "previousButton"
            s: root.s
            text: "Précédent"
            textSize: 24
            enabled: root.canPrevious
            onClicked: root.previous()
        }
        RailButton {
            objectName: "nextButton"
            s: root.s
            text: "Suivant"
            enabled: root.canNext
            onClicked: root.next()
        }
        RailButton {
            objectName: "backButton"
            s: root.s
            text: "Retour"
            enabled: root.canBack
            onClicked: root.back()
        }
        RailButton {
            objectName: "closeButton"
            s: root.s
            text: "Fermer"
            onClicked: root.close()
        }
    }

    // One-finger gestures over the whole app; controls underneath still
    // get their touches.
    SwipeArea {
        anchors.fill: parent
        minTravel: Math.round(150 * root.s)
        edge: Math.round(120 * root.s)
        closeTravel: Math.round(450 * root.s)
        onSwipedLeft: root.next()
        onSwipedRight: {
            if (root.detailOpen && root.detailPage === 0)
                root.closeDetail();
            else
                root.previous();
        }
        onDragged: distance => {
            if (distance > 0)
                root.next();
            else
                root.previous();
        }
        onSwipedUpFromBottom: root.close()
    }
}
