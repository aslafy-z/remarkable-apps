package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"k8s.io/client-go/discovery"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"
)

const (
	clusterTimeout   = 30 * time.Second
	maxResponseBytes = 64 << 20

	acceptJSON  = "application/json"
	acceptTable = "application/json;as=Table;v=v1;g=meta.k8s.io"
	// Lists only names and labels, which is all a name picker needs.
	acceptMetadataList = "application/json;as=PartialObjectMetadataList;v=v1;g=meta.k8s.io,application/json"
	mergePatch         = "application/merge-patch+json"
)

var errNoKubeconfig = errors.New("no kubeconfig")

// noContextError reports a context that the kubeconfig does not have.
type noContextError struct{ name string }

func (e *noContextError) Error() string {
	return fmt.Sprintf("context %q is not in the kubeconfig", e.name)
}

// kindRef identifies a resource type of the API and how to address it.
type kindRef struct {
	Group      string `json:"group"`
	Version    string `json:"version"`
	Resource   string `json:"resource"`
	Kind       string `json:"kind"`
	Namespaced bool   `json:"namespaced"`
	// Common marks the kinds the picker lists first.
	Common bool `json:"common,omitempty"`
}

// The kinds listed first in the picker, in this order.
var commonKinds = []struct{ group, resource string }{
	{"", "pods"},
	{"apps", "deployments"},
	{"apps", "statefulsets"},
	{"apps", "daemonsets"},
	{"batch", "jobs"},
	{"batch", "cronjobs"},
	{"", "services"},
	{"networking.k8s.io", "ingresses"},
	{"gateway.networking.k8s.io", "httproutes"},
	{"", "nodes"},
	{"", "events"},
	{"", "namespaces"},
	{"", "persistentvolumeclaims"},
	{"", "configmaps"},
	{"", "secrets"},
	{"argoproj.io", "applications"},
}

func (k kindRef) valid() bool {
	return k.Version != "" && k.Resource != "" &&
		!strings.ContainsAny(k.Group+k.Version+k.Resource, "/?#")
}

func (k kindRef) is(group string, resources ...string) bool {
	if k.Group != group {
		return false
	}
	for _, r := range resources {
		if k.Resource == r {
			return true
		}
	}
	return false
}

// path is the API path of the collection, or of one object when name is
// set. An empty ns addresses every namespace.
func (k kindRef) path(ns, name string) string {
	var b strings.Builder
	if k.Group == "" {
		b.WriteString("/api/" + k.Version)
	} else {
		b.WriteString("/apis/" + k.Group + "/" + k.Version)
	}
	if k.Namespaced && ns != "" {
		b.WriteString("/namespaces/" + url.PathEscape(ns))
	}
	b.WriteString("/" + k.Resource)
	if name != "" {
		b.WriteString("/" + url.PathEscape(name))
	}
	return b.String()
}

// apiError is a failure answered by the API server.
type apiError struct {
	status  int
	message string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("%s (HTTP %d)", e.message, e.status)
}

// cluster is an authenticated connection to one context of the kubeconfig.
type cluster struct {
	cfg  *rest.Config
	http *http.Client
	base string
}

func (c *cluster) do(ctx context.Context, method, path string, query url.Values, accept, contentType string, body []byte) ([]byte, error) {
	target := c.base + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		var status struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(data, &status) != nil || status.Message == "" {
			status.Message = strings.TrimSpace(string(data))
		}
		if status.Message == "" {
			status.Message = http.StatusText(resp.StatusCode)
		}
		return nil, &apiError{status: resp.StatusCode, message: status.Message}
	}
	return data, nil
}

func (c *cluster) get(ctx context.Context, path string, query url.Values, accept string) ([]byte, error) {
	return c.do(ctx, http.MethodGet, path, query, accept, "", nil)
}

// kinds lists every resource type that can be listed, the common ones
// first.
func (c *cluster) kinds() ([]kindRef, error) {
	dc, err := discovery.NewDiscoveryClientForConfigAndClient(c.cfg, c.http)
	if err != nil {
		return nil, err
	}
	// A failing aggregated API makes discovery return an error along with
	// what the other groups answered.
	lists, err := dc.ServerPreferredResources()
	if err != nil && len(lists) == 0 {
		return nil, err
	}
	rank := func(k kindRef) int {
		for i, c := range commonKinds {
			if k.Group == c.group && k.Resource == c.resource {
				return i
			}
		}
		return len(commonKinds)
	}
	var out []kindRef
	for _, l := range lists {
		group, version, _ := strings.Cut(l.GroupVersion, "/")
		if version == "" {
			group, version = "", group
		}
		for _, r := range l.APIResources {
			if strings.Contains(r.Name, "/") || !contains(r.Verbs, "list") {
				continue
			}
			// The core group serves the same events.
			if group == "events.k8s.io" && r.Name == "events" {
				continue
			}
			k := kindRef{Group: group, Version: version, Resource: r.Name, Kind: r.Kind, Namespaced: r.Namespaced}
			k.Common = rank(k) < len(commonKinds)
			out = append(out, k)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := rank(out[i]), rank(out[j])
		if ri != rj {
			return ri < rj
		}
		if out[i].Resource != out[j].Resource {
			return out[i].Resource < out[j].Resource
		}
		return out[i].Group < out[j].Group
	})
	return out, nil
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

type contextView struct {
	Name      string `json:"name"`
	Cluster   string `json:"cluster"`
	Namespace string `json:"namespace,omitempty"`
}

// kube gives access to the clusters of one kubeconfig file. The file is
// read again on every use, so a kubeconfig pushed while the app runs takes
// effect on the next request.
type kube struct {
	path string

	mu       sync.Mutex
	content  []byte
	config   *clientcmdapi.Config
	clusters map[string]*cluster
}

func (k *kube) load() (*clientcmdapi.Config, error) {
	content, err := os.ReadFile(k.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, errNoKubeconfig
	}
	if err != nil {
		return nil, err
	}
	if k.config != nil && bytes.Equal(content, k.content) {
		return k.config, nil
	}
	config, err := clientcmd.Load(content)
	if err != nil {
		return nil, fmt.Errorf("invalid kubeconfig: %w", err)
	}
	k.content = content
	k.config = config
	k.clusters = map[string]*cluster{}
	return config, nil
}

// contexts lists the contexts of the kubeconfig, sorted by name, and the
// name of the current one.
func (k *kube) contexts() ([]contextView, string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	config, err := k.load()
	if err != nil {
		return nil, "", err
	}
	out := make([]contextView, 0, len(config.Contexts))
	for name, c := range config.Contexts {
		out = append(out, contextView{Name: name, Cluster: c.Cluster, Namespace: c.Namespace})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, config.CurrentContext, nil
}

// cluster returns the connection for a context; an empty name selects the
// current context.
func (k *kube) cluster(name string) (*cluster, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	config, err := k.load()
	if err != nil {
		return nil, err
	}
	if name == "" {
		name = config.CurrentContext
	}
	if c, ok := k.clusters[name]; ok {
		return c, nil
	}
	if _, ok := config.Contexts[name]; !ok {
		return nil, &noContextError{name: name}
	}
	cfg, err := clientcmd.NewNonInteractiveClientConfig(*config, name, &clientcmd.ConfigOverrides{}, nil).ClientConfig()
	if err != nil {
		return nil, fmt.Errorf("context %q: %w", name, err)
	}
	cfg.Timeout = clusterTimeout
	client, err := rest.HTTPClientFor(cfg)
	if err != nil {
		return nil, fmt.Errorf("context %q: %w", name, err)
	}
	c := &cluster{cfg: cfg, http: client, base: strings.TrimRight(cfg.Host, "/")}
	k.clusters[name] = c
	return c, nil
}
