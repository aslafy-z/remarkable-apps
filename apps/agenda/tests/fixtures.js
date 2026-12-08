.pragma library

// Backend answers for the tests and the screenshots.

function pad(n) {
    return n < 10 ? "0" + n : "" + n;
}

function iso(d) {
    return d.getFullYear() + "-" + pad(d.getMonth() + 1) + "-" + pad(d.getDate());
}

function cals(n) {
    const all = [
        { id: "perso", name: "Perso", hidden: false, events: 412, synced: Math.floor(new Date(2026, 11, 2, 5, 12).getTime() / 1000), cached: true },
        { id: "travail", name: "Travail", hidden: false, events: 1840, synced: Math.floor(new Date(2026, 11, 2, 5, 12).getTime() / 1000), cached: true },
        { id: "feries", name: "Jours fériés en France", hidden: false, events: 209, synced: Math.floor(new Date(2026, 11, 2, 5, 12).getTime() / 1000), cached: true }
    ];
    return all.slice(0, n === undefined ? 3 : n);
}

function ev(k, c, t, s, e, l) {
    const sm = Number(s.slice(0, 2)) * 60 + Number(s.slice(3));
    const em = Number(e.slice(0, 2)) * 60 + Number(e.slice(3));
    const it = { k: k, c: c, t: t, s: s, e: e, sm: sm, em: em };
    if (l)
        it.l = l;
    return it;
}

function allDay(k, c, t, b, a) {
    const it = { k: k, c: c, t: t, ad: true, sm: 0, em: 1440 };
    if (b)
        it.b = true;
    if (a)
        it.a = true;
    return it;
}

// A plausible agenda: the same weekly pattern every week, a busy
// Wednesday, a three-day trip and a holiday.
function day(d) {
    const key = iso(d);
    const wd = d.getDay();
    const items = [];
    if (d.getDate() === 25 && d.getMonth() === 11)
        items.push(allDay(key + "-noel", 2, "Noël"));
    if (wd === 5 && d.getDate() > 7 && d.getDate() <= 14)
        items.push(allDay(key + "-trip", 0, "Week-end à Lyon", false, true));
    if ((wd === 6 || wd === 0) && d.getDate() > 8 && d.getDate() <= 16)
        items.push(allDay(key + "-trip", 0, "Week-end à Lyon", true, wd === 6));
    if (wd >= 1 && wd <= 5) {
        items.push(ev(key + "-standup", 1, "Point d'équipe", "09:30", "10:00", "Visio"));
        if (wd === 1)
            items.push(ev(key + "-review", 1, "Revue de la plateforme et des incidents de la semaine", "14:00", "15:30", "Salle Lovelace"));
        if (wd === 3) {
            items.push(ev(key + "-a", 1, "Entretien candidat SRE", "11:00", "12:00", "Salle Turing"));
            items.push(ev(key + "-b", 1, "Déjeuner équipe", "12:00", "13:30", "Le Comptoir"));
            items.push(ev(key + "-c", 1, "Atelier Kubernetes", "14:00", "17:00"));
            items.push(ev(key + "-d", 0, "Dentiste", "15:00", "15:45", "12 rue des Lilas"));
            items.push(ev(key + "-e", 0, "Sport", "18:30", "19:30"));
            items.push(ev(key + "-f", 0, "Appel parents", "20:00", "20:30"));
        }
        if (wd === 4)
            items.push(ev(key + "-1on1", 1, "1:1 avec Camille", "16:00", "16:30"));
    }
    if (wd === 6)
        items.push(ev(key + "-market", 0, "Marché", "10:00", "11:00", "Place des Fêtes"));
    items.sort((x, y) => (x.ad === y.ad ? x.sm - y.sm : (x.ad ? -1 : 1)));
    return { d: key, i: items };
}

function range(req, from, n) {
    const p = from.split("-");
    const start = new Date(Number(p[0]), Number(p[1]) - 1, Number(p[2]));
    const days = [];
    for (let i = 0; i < n; i++)
        days.push(day(new Date(start.getFullYear(), start.getMonth(), start.getDate() + i)));
    return { ev: "range", req: req, from: from, days: days, gen: 1 };
}

function detail(req, key) {
    return {
        ev: "detail", req: req, detail: {
            k: key, title: "Revue de la plateforme et des incidents de la semaine", cal: "Travail", c: 1,
            when: "lundi 30 novembre 2026, 14:00 – 15:30", repeat: "Se répète chaque semaine",
            loc: "Salle Lovelace", org: "Camille Martin", att: ["Camille Martin", "Alex", "Alex Dupont", "sre@example.com"],
            text: "Ordre du jour :\n• incidents de la semaine (post-mortems en cours)\n• capacité du cluster et budget\n• migration des sauvegardes\n\nLien visio : https://meet.google.com/abc-defg-hij",
            d: "2026-11-30"
        }
    };
}

// A conference day: back-to-back 25-minute talks, parallel tracks and
// overlapping evening events, as reported from the device.
function busyDay(req, date) {
    const k = date + "-";
    const items = [
        allDay(k + "conf1", 0, "Conférence Cloud Native, jour 1", true, true),
        allDay(k + "conf2", 0, "Conférence Cloud Native, salle B", true, true),
        allDay(k + "dinner", 1, "Dîner d'équipe"),
        ev(k + "t1", 0, "Keynote : l'IA et les limites planétaires", "09:30", "10:00", "Amphi"),
        ev(k + "t2", 0, "Modèles ouverts et post-entraînement", "10:00", "10:25", "Amphi"),
        ev(k + "t3", 0, "[option] Industrialisation des attaques automatisées", "10:30", "10:55", "Salle B"),
        ev(k + "t4", 0, "[option] Capacités européennes en IA", "10:30", "10:55", "Amphi"),
        ev(k + "t5", 0, "[option] Sécurité offensive : nouveaux réflexes", "11:20", "11:45", "Salle B"),
        ev(k + "t6", 0, "[option] Passer de 0 à 300 ingénieurs avec des agents", "11:20", "11:45", "Amphi"),
        ev(k + "t7", 0, "Usines multijoueurs et livraison concurrente", "11:50", "12:15", "Amphi"),
        ev(k + "t8", 0, "Souveraineté : du cloud à l'IA", "12:20", "12:45", "Amphi"),
        ev(k + "sync", 1, "Point technique hebdomadaire client", "15:00", "16:00", "Visio (10)"),
        ev(k + "poc", 1, "POC : quoi de neuf ?", "16:00", "16:15"),
        ev(k + "e1", 0, "Que se passe-t-il quand des agents gèrent toute l'entreprise ?", "18:00", "21:00", "52 rue de la Verrerie, Paris"),
        ev(k + "e2", 0, "Happy hour des ingénieurs", "18:00", "20:00", "https://example.com/event"),
        ev(k + "e3", 1, "Happy hour des ingénieurs", "18:00", "20:00", "Hôtel, La Défense"),
        ev(k + "e4", 0, "Meetup #16 | Architecture et FinOps des systèmes multi-modèles : performance, coûts et indépendance", "18:30", "21:00")
    ];
    return { ev: "range", req: req, from: date, days: [{ d: date, i: items }], gen: 1 };
}
