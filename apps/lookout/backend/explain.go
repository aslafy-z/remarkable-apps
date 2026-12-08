package main

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

const explainLogLines = 42

type sentView struct {
	Label string `json:"label"`
	Talos bool   `json:"talos"`
}

type wayView struct {
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

type explainEvent struct {
	Ev            string     `json:"ev"`
	Req           int        `json:"req"`
	Kind          string     `json:"kind"`
	NS            string     `json:"ns"`
	Name          string     `json:"name"`
	Title         string     `json:"title"`
	Answer        string     `json:"answer"`
	Evidence      []string   `json:"evidence"`
	Confidence    string     `json:"confidence"`
	ConfidenceWhy string     `json:"confidenceWhy"`
	Ways          []wayView  `json:"ways"`
	Sent          []sentView `json:"sent"`
	Never         string     `json:"never"`
	Cost          string     `json:"cost"`
	Model         string     `json:"model"`
}

const explainSystem = `Tu aides une personne qui administre un cluster Kubernetes sur Talos Linux à comprendre un problème, depuis une tablette e-ink.
Tu reçois des preuves lues sur le cluster : état de l'objet, logs, events, différence entre révisions, labels de la machine.
Tu ne peux rien modifier sur le cluster et tu ne proposes aucune commande destructive.
Réponds en français, uniquement avec un objet JSON, sans texte autour :
{"title": "titre court de la question, 5 mots au plus", "answer": "explication en 2 à 4 phrases", "evidence": ["1 à 3 lignes copiées mot pour mot depuis les preuves qui appuient l'explication"], "confidence": "haute|moyenne|basse", "confidenceWhy": "une phrase", "ways": [{"title": "piste courte", "detail": "une phrase sur ce qu'elle change"}]}
Donne au plus 3 pistes, la plus sûre d'abord. Si l'objet est sous Argo CD avec auto-sync, la correction passe par Git, pas par une modification directe.
Si les preuves ne suffisent pas, dis-le et mets la confiance à basse.`

func (a *app) explain(ctx context.Context, r request) (any, error) {
	c, err := a.kube.cluster()
	if err != nil {
		return nil, err
	}
	s, err := a.index.get(ctx, false)
	if err != nil {
		return nil, err
	}
	k, ok := kindByKey(r.Kind)
	if !ok {
		return nil, fmt.Errorf("type inconnu %q", r.Kind)
	}
	if k.MetadataOnly {
		return nil, fmt.Errorf("Expliquer ne lit pas les %ss", k.Kind)
	}
	e := s.find(k.Key, r.NS, r.Name)
	if e == nil || e.Obj == nil {
		return nil, fmt.Errorf("%s %s introuvable", k.Kind, r.Name)
	}
	ob := buildObject(ctx, a, c, s, e)
	var b strings.Builder
	var sent []sentView
	fmt.Fprintf(&b, "Objet : %s %s, namespace %s.\nÉtat : %s. %s\n", e.Kind.Kind, e.Name, e.NS, ob.Headline, ob.Reason)
	sent = append(sent, sentView{Label: "état de l'objet et de ses conteneurs"})
	for _, ctr := range ob.Containers {
		fmt.Fprintf(&b, "Conteneur %s (pod %s) : %s %s, image %s, exit %s, %d redémarrages.\n",
			ctr.Name, ctr.Pod, ctr.State, ctr.Reason, ctr.Image, ctr.ExitCode, ctr.Restarts)
	}
	for _, cond := range ob.Conditions {
		fmt.Fprintf(&b, "Condition %s=%s\n", cond.Type, cond.Status)
	}
	if ob.Argo != nil {
		fmt.Fprintf(&b, "Géré par l'application Argo CD %s : %s, %s, auto-sync %v, selfHeal %v, commit %s.\n",
			ob.Argo.Name, ob.Argo.Sync, ob.Argo.Health, ob.Argo.Auto, ob.Argo.SelfHeal, ob.Argo.Commit)
	}
	if ob.LogPod != "" {
		previous := false
		for _, ctr := range ob.Containers {
			if ctr.Name == ob.LogCtr && ctr.Restarts > 0 {
				previous = true
			}
		}
		lines := a.tailOf(ctx, c, e.NS, ob.LogPod, ob.LogCtr, previous, explainLogLines)
		if len(lines) > 0 {
			run := "exécution en cours"
			if previous {
				run = "exécution précédente"
			}
			fmt.Fprintf(&b, "\nLogs (%s, %d dernières lignes) :\n", run, len(lines))
			for _, l := range lines {
				fmt.Fprintf(&b, "%s %s\n", l.T, l.Text)
			}
			sent = append(sent, sentView{Label: fmt.Sprintf("%d lignes de log, %s", len(lines), run)})
		}
	}
	if len(ob.Timeline) > 0 {
		b.WriteString("\nEvents récents :\n")
		for _, t := range ob.Timeline {
			fmt.Fprintf(&b, "%s %s\n", t.Time, t.Text)
		}
		sent = append(sent, sentView{Label: fmt.Sprintf("%d events", len(ob.Timeline))})
	}
	if ob.Diff != nil {
		fmt.Fprintf(&b, "\nRévision %s → %s (commit %s) :\n", ob.Diff.From, ob.Diff.To, ob.Diff.Commit)
		for _, l := range ob.Diff.Lines {
			fmt.Fprintf(&b, "%s %s\n", l.Sign, l.Text)
		}
		sent = append(sent, sentView{Label: "diff rev " + ob.Diff.From + " → " + ob.Diff.To})
	}
	if node := nodeOfObject(s, e, ob); node != nil {
		labels := hardwareLabels(node)
		if len(labels) > 0 {
			fmt.Fprintf(&b, "\nLabels matériels de la machine %s :\n%s\n", node.Name, strings.Join(labels, "\n"))
			sent = append(sent, sentView{Label: "labels matériels de " + node.Name, Talos: true})
		}
	}
	fmt.Fprintf(&b, "\nHeure actuelle : %s.", a.now().In(paris).Format("15:04"))

	ans, err := a.claude.ask(ctx, explainSystem, b.String(), nil)
	if err != nil {
		return nil, err
	}
	ev := explainEvent{Ev: "explain", Req: r.Req, Kind: e.Kind.Key, NS: e.NS, Name: e.Name, Sent: sent, Model: claudeModel,
		Never: "Jamais envoyé : valeurs des Secrets, variables d'environnement, kubeconfig, talosconfig.", Cost: ans.cost(),
		Evidence: []string{}, Ways: []wayView{}}
	if err := decodeJSONAnswer(ans.Text, &ev); err != nil {
		ev.Title, ev.Answer = "Réponse de Claude", strings.TrimSpace(ans.Text)
	}
	ev.Ev, ev.Req = "explain", r.Req
	if ev.Evidence == nil {
		ev.Evidence = []string{}
	}
	if ev.Ways == nil {
		ev.Ways = []wayView{}
	}
	if len(ev.Ways) > 3 {
		ev.Ways = ev.Ways[:3]
	}
	return ev, nil
}

func nodeOfObject(s *snapshot, e *entry, ob objectEvent) *entry {
	if e.Kind.Key == "node" {
		return e
	}
	if ob.Node != "" {
		return s.find("node", "", ob.Node)
	}
	if ob.LogPod != "" {
		if p := s.find("pod", e.NS, ob.LogPod); p != nil {
			return s.find("node", "", p.Node)
		}
	}
	return nil
}

// hardwareLabels keeps the node labels that describe its hardware: GPU,
// CPU features, architecture, zone.
func hardwareLabels(n *entry) []string {
	var out []string
	for k, v := range n.Labels {
		l := strings.ToLower(k)
		if strings.Contains(l, "gpu") || strings.Contains(l, "nvidia") || strings.Contains(l, "cpu") ||
			strings.Contains(l, "arch") || strings.Contains(l, "zone") || strings.Contains(l, "instance-type") {
			out = append(out, k+"="+v)
		}
	}
	sort.Strings(out)
	if len(out) > 30 {
		out = out[:30]
	}
	return out
}

type penEvent struct {
	Ev      string     `json:"ev"`
	Req     int        `json:"req"`
	Read    string     `json:"read"`
	Query   string     `json:"query"`
	Filters []string   `json:"filters"`
	Text    string     `json:"text"`
	Note    string     `json:"note"`
	Sent    []sentView `json:"sent"`
	Cost    string     `json:"cost"`
}

const penSystem = `Tu lis une recherche écrite à la main au stylet sur une tablette e-ink, pour un client Kubernetes et Talos.
Transforme-la en filtres de recherche. Filtres possibles :
- kind:<type> parmi %s
- ns:<namespace> parmi les namespaces fournis
- on:<machine> parmi les machines fournies
- is:failing, is:degraded, is:pending, is:healthy, is:unhealthy, is:restarting
- since:HH:MM (aujourd'hui, heure de Paris) ou since:2h, since:3d
- clé=valeur pour un label
- et des mots libres, qui cherchent dans les noms.
N'invente pas de namespace ni de machine absents des listes. Heure actuelle à Paris : %s.
Réponds uniquement avec un objet JSON, sans texte autour :
{"read": "le texte manuscrit tel que tu le lis", "query": "la ligne de recherche", "note": "une phrase si tu as interprété quelque chose (par exemple ce matin = 08:00), sinon vide"}`

func (a *app) pen(ctx context.Context, r request) (any, error) {
	if len(r.Strokes) == 0 {
		return nil, fmt.Errorf("rien d'écrit")
	}
	img, err := renderStrokes(r.Width, r.Height, r.Strokes, 5)
	if err != nil {
		return nil, err
	}
	s, err := a.index.get(ctx, false)
	if err != nil {
		return nil, err
	}
	var kindKeys, nodes []string
	for _, k := range kinds {
		kindKeys = append(kindKeys, k.Key)
	}
	for _, n := range s.byKind["node"] {
		nodes = append(nodes, n.Name)
	}
	namespaces := map[string]bool{}
	for _, e := range s.entries {
		if e.NS != "" {
			namespaces[e.NS] = true
		}
	}
	var nsList []string
	for ns := range namespaces {
		nsList = append(nsList, ns)
	}
	sort.Strings(nodes)
	sort.Strings(nsList)
	system := fmt.Sprintf(penSystem, strings.Join(kindKeys, ", "), a.now().In(paris).Format("15:04"))
	question := "Machines : " + strings.Join(nodes, ", ") + "\nNamespaces : " + strings.Join(nsList, ", ") + "\nQue cherche cette personne ?"
	ans, err := a.claude.ask(ctx, system, question, img)
	if err != nil {
		return nil, err
	}
	ev := penEvent{Ev: "pen", Req: r.Req, Cost: ans.cost(), Filters: []string{},
		Sent: []sentView{
			{Label: fmt.Sprintf("l'image du tracé (PNG %d×%d, noir et blanc)", r.Width, r.Height)},
			{Label: fmt.Sprintf("le vocabulaire des filtres, les noms des %d machines et des %d namespaces", len(nodes), len(nsList))},
			{Label: "rien d'autre du cluster : ni objets, ni logs, ni Secrets"},
		}}
	if err := decodeJSONAnswer(ans.Text, &ev); err != nil {
		return nil, err
	}
	ev.Ev, ev.Req = "pen", r.Req
	q := parseQuery(ev.Query, a.now())
	ev.Filters = q.Tokens
	if ev.Filters == nil {
		ev.Filters = []string{}
	}
	ev.Text = q.Text
	return ev, nil
}
