package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// kubeClient reads the cluster with the kubeconfig the Kube app keeps on
// the tablet. It only ever sends GET requests.
type kubeClient struct {
	http   *http.Client
	server string
	token  string
}

type kubeconfig struct {
	CurrentContext string `yaml:"current-context"`
	Clusters       []struct {
		Name    string `yaml:"name"`
		Cluster struct {
			Server   string `yaml:"server"`
			CAData   string `yaml:"certificate-authority-data"`
			CAFile   string `yaml:"certificate-authority"`
			Insecure bool   `yaml:"insecure-skip-tls-verify"`
			TLSName  string `yaml:"tls-server-name"`
		} `yaml:"cluster"`
	} `yaml:"clusters"`
	Users []struct {
		Name string `yaml:"name"`
		User struct {
			CertData  string `yaml:"client-certificate-data"`
			CertFile  string `yaml:"client-certificate"`
			KeyData   string `yaml:"client-key-data"`
			KeyFile   string `yaml:"client-key"`
			Token     string `yaml:"token"`
			TokenFile string `yaml:"tokenFile"`
			Exec      any    `yaml:"exec"`
		} `yaml:"user"`
	} `yaml:"users"`
	Contexts []struct {
		Name    string `yaml:"name"`
		Context struct {
			Cluster string `yaml:"cluster"`
			User    string `yaml:"user"`
		} `yaml:"context"`
	} `yaml:"contexts"`
}

var errNoKubeconfig = errors.New("no kubeconfig on the tablet")

func loadKube(path string) (*kubeClient, error) {
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, errNoKubeconfig
	}
	if err != nil {
		return nil, err
	}
	var kc kubeconfig
	if err := yaml.Unmarshal(raw, &kc); err != nil {
		return nil, fmt.Errorf("kubeconfig: %w", err)
	}
	dir := filepath.Dir(path)
	read := func(data, file string) ([]byte, error) {
		if data != "" {
			return base64.StdEncoding.DecodeString(data)
		}
		if file == "" {
			return nil, nil
		}
		if !filepath.IsAbs(file) {
			file = filepath.Join(dir, file)
		}
		return os.ReadFile(file)
	}

	ctxName := kc.CurrentContext
	if ctxName == "" && len(kc.Contexts) > 0 {
		ctxName = kc.Contexts[0].Name
	}
	var clusterName, userName string
	for _, c := range kc.Contexts {
		if c.Name == ctxName {
			clusterName, userName = c.Context.Cluster, c.Context.User
		}
	}
	c := &kubeClient{}
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
	found := false
	for _, cl := range kc.Clusters {
		if cl.Name != clusterName {
			continue
		}
		found = true
		c.server = strings.TrimRight(cl.Cluster.Server, "/")
		tlsCfg.InsecureSkipVerify = cl.Cluster.Insecure
		tlsCfg.ServerName = cl.Cluster.TLSName
		ca, err := read(cl.Cluster.CAData, cl.Cluster.CAFile)
		if err != nil {
			return nil, fmt.Errorf("kubeconfig CA: %w", err)
		}
		if len(ca) > 0 {
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(ca) {
				return nil, errors.New("kubeconfig CA: no certificate")
			}
			tlsCfg.RootCAs = pool
		}
	}
	if !found || c.server == "" {
		return nil, fmt.Errorf("kubeconfig: context %q has no cluster", ctxName)
	}
	for _, u := range kc.Users {
		if u.Name != userName {
			continue
		}
		if u.User.Exec != nil {
			return nil, errors.New("kubeconfig: exec credential plugins cannot run on the tablet")
		}
		cert, err := read(u.User.CertData, u.User.CertFile)
		if err != nil {
			return nil, fmt.Errorf("kubeconfig client certificate: %w", err)
		}
		key, err := read(u.User.KeyData, u.User.KeyFile)
		if err != nil {
			return nil, fmt.Errorf("kubeconfig client key: %w", err)
		}
		if len(cert) > 0 && len(key) > 0 {
			pair, err := tls.X509KeyPair(cert, key)
			if err != nil {
				return nil, fmt.Errorf("kubeconfig client certificate: %w", err)
			}
			tlsCfg.Certificates = []tls.Certificate{pair}
		}
		c.token = u.User.Token
		if c.token == "" && u.User.TokenFile != "" {
			t, err := os.ReadFile(u.User.TokenFile)
			if err != nil {
				return nil, fmt.Errorf("kubeconfig token: %w", err)
			}
			c.token = strings.TrimSpace(string(t))
		}
	}
	c.http = &http.Client{
		Timeout:   20 * time.Second,
		Transport: &http.Transport{TLSClientConfig: tlsCfg, Proxy: http.ProxyFromEnvironment, MaxIdleConnsPerHost: 4},
	}
	return c, nil
}

func (c *kubeClient) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.server+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("cluster unreachable: %s", shortError(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var st struct {
			Message string `json:"message"`
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
		if json.Unmarshal(raw, &st) == nil && st.Message != "" {
			return fmt.Errorf("cluster answered %d: %s", resp.StatusCode, st.Message)
		}
		return fmt.Errorf("cluster answered %s", resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 64<<20)).Decode(out)
}

// ---- ArgoCD applications, read from their custom resources

type argoResource struct {
	Group     string `json:"group"`
	Kind      string `json:"kind"`
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	Health    *struct {
		Status  string `json:"status"`
		Message string `json:"message"`
	} `json:"health"`
}

type argoSource struct {
	RepoURL        string `json:"repoURL"`
	Path           string `json:"path"`
	TargetRevision string `json:"targetRevision"`
	Chart          string `json:"chart"`
}

type argoApp struct {
	Metadata struct {
		Name      string `json:"name"`
		Namespace string `json:"namespace"`
	} `json:"metadata"`
	Spec struct {
		Project     string       `json:"project"`
		Source      *argoSource  `json:"source"`
		Sources     []argoSource `json:"sources"`
		Destination struct {
			Server    string `json:"server"`
			Name      string `json:"name"`
			Namespace string `json:"namespace"`
		} `json:"destination"`
		SyncPolicy *struct {
			Automated *struct {
				Prune    bool `json:"prune"`
				SelfHeal bool `json:"selfHeal"`
			} `json:"automated"`
		} `json:"syncPolicy"`
	} `json:"spec"`
	Status struct {
		Sync struct {
			Status   string `json:"status"`
			Revision string `json:"revision"`
		} `json:"sync"`
		Health struct {
			Status  string `json:"status"`
			Message string `json:"message"`
		} `json:"health"`
		OperationState *struct {
			Phase      string `json:"phase"`
			Message    string `json:"message"`
			StartedAt  string `json:"startedAt"`
			FinishedAt string `json:"finishedAt"`
		} `json:"operationState"`
		Conditions []struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"conditions"`
		Resources    []argoResource `json:"resources"`
		ReconciledAt string         `json:"reconciledAt"`
	} `json:"status"`
}

func (a argoApp) source() argoSource {
	if a.Spec.Source != nil {
		return *a.Spec.Source
	}
	if len(a.Spec.Sources) > 0 {
		return a.Spec.Sources[0]
	}
	return argoSource{}
}

// problem tells whether the application needs a look: anything but synced
// and healthy, a failed operation or a condition.
func (a argoApp) problem() bool {
	s := a.Status
	if s.Sync.Status != "Synced" || s.Health.Status != "Healthy" || a.conditionError() != "" {
		return true
	}
	return s.OperationState != nil && (s.OperationState.Phase == "Failed" || s.OperationState.Phase == "Error")
}

// conditionError returns the first condition of an error type. Warnings
// (a namespace shared by two applications, orphans) are not problems.
func (a argoApp) conditionError() string {
	for _, c := range a.Status.Conditions {
		if strings.HasSuffix(c.Type, "Error") {
			return c.Type
		}
	}
	return ""
}

func (c *kubeClient) argoApps(ctx context.Context) ([]argoApp, error) {
	var list struct {
		Items []argoApp `json:"items"`
	}
	if err := c.get(ctx, "/apis/argoproj.io/v1alpha1/applications", &list); err != nil {
		return nil, err
	}
	sort.Slice(list.Items, func(i, j int) bool { return list.Items[i].Metadata.Name < list.Items[j].Metadata.Name })
	return list.Items, nil
}

// ---- Forecastle, read through the API server's service proxy

type forecastleApp struct {
	Name              string            `json:"name"`
	Group             string            `json:"group"`
	URL               string            `json:"url"`
	NetworkRestricted bool              `json:"networkRestricted"`
	Properties        map[string]string `json:"properties"`
	Source            string            `json:"discoverySource"`
}

func (c *kubeClient) forecastle(ctx context.Context, cfg ForecastleConfig) ([]forecastleApp, error) {
	var apps []forecastleApp
	path := fmt.Sprintf("/api/v1/namespaces/%s/services/%s/proxy/api/apps", url.PathEscape(cfg.Namespace), url.PathEscape(cfg.Service))
	if err := c.get(ctx, path, &apps); err != nil {
		return nil, err
	}
	sort.SliceStable(apps, func(i, j int) bool {
		if apps[i].Group != apps[j].Group {
			return apps[i].Group < apps[j].Group
		}
		return apps[i].Name < apps[j].Name
	})
	return apps, nil
}
