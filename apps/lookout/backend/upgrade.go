package main

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strings"
)

type planMachine struct {
	Name    string `json:"name"`
	Role    string `json:"role"`
	Zone    string `json:"zone"`
	Arch    string `json:"arch"`
	Version string `json:"version"`
	Shape   string `json:"shape"`
	Skip    bool   `json:"skip"`
	Note    string `json:"note"`
}

type checkView struct {
	Label string `json:"label"`
	Shape string `json:"shape"`
}

type upgradeEvent struct {
	Ev       string        `json:"ev"`
	Req      int           `json:"req"`
	From     string        `json:"from"`
	To       string        `json:"to"`
	Machines []planMachine `json:"machines"`
	Checks   []checkView   `json:"checks"`
	Warning  string        `json:"warning"`
	Why      string        `json:"why"`
	At       string        `json:"at"`
}

// upgrade lays out the rolling Talos upgrade the lab runs (workers first,
// control plane last, out-of-service machines skipped) and checks what can
// be read beforehand. It runs nothing.
func (a *app) upgrade(ctx context.Context, r request) (any, error) {
	c, err := a.kube.cluster()
	if err != nil {
		return nil, err
	}
	s, err := a.index.get(ctx, false)
	if err != nil {
		return nil, err
	}
	ev := upgradeEvent{Ev: "upgrade", Req: r.Req, To: a.latest.get(ctx, a.now()), Machines: []planMachine{},
		Checks: []checkView{}, At: clock(a.now()),
		Why: "Plan seulement : la tablette a le rôle os:reader, et le pilotage de l'upgrade depuis la tablette n'est pas construit. Lance-le avec task upgrade:talos."}
	var cp []planMachine
	for _, n := range s.byKind["node"] {
		m := planMachine{Name: n.Name, Role: "worker", Shape: n.Shape,
			Zone: text(n.Obj, "metadata", "labels", "topology.kubernetes.io/zone"),
			Arch: text(n.Obj, "status", "nodeInfo", "architecture")}
		if v := talosVersionRe.FindStringSubmatch(text(n.Obj, "status", "nodeInfo", "osImage")); v != nil {
			m.Version = v[1]
			if ev.From == "" || versionLess(m.Version, ev.From) {
				ev.From = m.Version
			}
		}
		if nodeOutOfService(n.Obj) {
			m.Skip, m.Note = true, "ignorée : taint out-of-service"
		}
		if _, ok := strMap(n.Obj, "metadata", "labels")["node-role.kubernetes.io/control-plane"]; ok {
			m.Role = "control plane"
			m.Note = "en dernier : l'API Kubernetes est coupée pendant son reboot"
			cp = append(cp, m)
			continue
		}
		ev.Machines = append(ev.Machines, m)
	}
	sort.SliceStable(ev.Machines, func(i, j int) bool {
		if ev.Machines[i].Skip != ev.Machines[j].Skip {
			return !ev.Machines[i].Skip
		}
		return ev.Machines[i].Name < ev.Machines[j].Name
	})
	ev.Machines = append(ev.Machines, cp...)
	if ev.To == "" {
		ev.To = ev.From
		ev.Warning = "Dernière version de Talos inconnue (GitHub injoignable)."
	} else if !versionLess(ev.From, ev.To) {
		ev.Warning = "Toutes les machines sont déjà en " + ev.From + "."
	}

	// PodDisruptionBudgets that block a drain right now.
	pdbk := kindInfo{Group: "policy", Version: "v1", Resource: "poddisruptionbudgets", Namespaced: true}
	pdbs, err := c.list(ctx, pdbk.path("", ""), url.Values{}, acceptJSON)
	if err != nil {
		ev.Checks = append(ev.Checks, checkView{Label: "PodDisruptionBudgets non lus : " + describeError(err), Shape: shapeWaiting})
	} else {
		var blocking []string
		for _, p := range pdbs {
			if number(p, "status", "disruptionsAllowed") == 0 && number(p, "status", "expectedPods") > 0 {
				blocking = append(blocking, namespace(p)+"/"+name(p))
			}
		}
		if len(blocking) == 0 {
			ev.Checks = append(ev.Checks, checkView{Label: "Les PodDisruptionBudgets autorisent le drain", Shape: shapeHealthy})
		} else {
			label := fmt.Sprintf("%d PodDisruptionBudgets bloquent un drain : %s", len(blocking), strings.Join(firstN(blocking, 3), ", "))
			ev.Checks = append(ev.Checks, checkView{Label: label, Shape: shapeDegraded})
		}
	}
	if cnt, note := a.etcdCount(ctx); cnt != nil {
		shape := shapeHealthy
		label := fmt.Sprintf("etcd : %d membre(s) sain(s) sur %d", cnt.Ready, cnt.Total)
		if cnt.Total == 1 {
			shape = shapeDegraded
			label += ", un snapshot avant atlas est indispensable"
		}
		ev.Checks = append(ev.Checks, checkView{Label: label, Shape: shape})
	} else {
		ev.Checks = append(ev.Checks, checkView{Label: note, Shape: shapeWaiting})
	}
	ev.Checks = append(ev.Checks, checkView{Label: "Ceph noout posé par machine sur son hôte CRUSH, au lancement", Shape: shapeWaiting})
	return ev, nil
}

func firstN(list []string, n int) []string {
	if len(list) > n {
		return list[:n]
	}
	return list
}
