package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// errWritesOff is returned while the tablet has not been allowed to write.
var errWritesOff = errors.New("Écritures coupées sur cette tablette. Crée ~/.config/lookout/writes pour les autoriser.")

type doneEvent struct {
	Ev      string `json:"ev"`
	Req     int    `json:"req"`
	Action  string `json:"action"`
	Message string `json:"message"`
}

// writesAllowed reports whether the marker file exists. Without it, every
// write is refused before reaching the cluster, so tests on the device can
// press any button safely.
func (a *app) writesAllowed() bool {
	_, err := os.Stat(filepath.Join(filepath.Dir(a.state.path), "writes"))
	return err == nil
}

// act runs one of the few writes the app offers. The frontend asks for a
// long press and a confirmation before sending it.
func (a *app) act(ctx context.Context, r request) (any, error) {
	k, ok := kindByKey(r.Kind)
	if !ok {
		return nil, fmt.Errorf("type inconnu %q", r.Kind)
	}
	if !a.writesAllowed() {
		return nil, errWritesOff
	}
	c, err := a.kube.cluster()
	if err != nil {
		return nil, err
	}
	ev := doneEvent{Ev: "done", Req: r.Req, Action: r.Action}
	switch r.Action {
	case "restart":
		if k.Key != "deployment" && k.Key != "statefulset" && k.Key != "daemonset" {
			return nil, fmt.Errorf("restart impossible sur un %s", k.Kind)
		}
		body := map[string]any{"spec": map[string]any{"template": map[string]any{"metadata": map[string]any{
			"annotations": map[string]string{"kubectl.kubernetes.io/restartedAt": a.now().UTC().Format(time.RFC3339)}}}}}
		if err := c.patch(ctx, k.path(r.NS, r.Name), body); err != nil {
			return nil, err
		}
		ev.Message = "Restart demandé pour " + r.Name + "."
	case "scale":
		if k.Key != "deployment" && k.Key != "statefulset" {
			return nil, fmt.Errorf("scale impossible sur un %s", k.Kind)
		}
		if r.Replicas < 0 || r.Replicas > 50 {
			return nil, fmt.Errorf("nombre de replicas hors limites : %d", r.Replicas)
		}
		body := map[string]any{"spec": map[string]any{"replicas": r.Replicas}}
		if err := c.patch(ctx, k.path(r.NS, r.Name)+"/scale", body); err != nil {
			return nil, err
		}
		ev.Message = fmt.Sprintf("%s passé à %d replicas.", r.Name, r.Replicas)
	case "cordon", "uncordon":
		if k.Key != "node" {
			return nil, fmt.Errorf("cordon impossible sur un %s", k.Kind)
		}
		body := map[string]any{"spec": map[string]any{"unschedulable": r.Action == "cordon"}}
		if err := c.patch(ctx, k.path("", r.Name), body); err != nil {
			return nil, err
		}
		if r.Action == "cordon" {
			ev.Message = r.Name + " ne reçoit plus de nouveaux pods."
		} else {
			ev.Message = r.Name + " reçoit de nouveau des pods."
		}
	default:
		return nil, fmt.Errorf("action inconnue %q", r.Action)
	}
	a.index.mu.Lock()
	a.index.snap = nil
	a.index.mu.Unlock()
	return ev, nil
}
