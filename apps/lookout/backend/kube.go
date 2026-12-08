package main

import (
	"bytes"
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
	"strings"
	"sync"
	"time"

	"sigs.k8s.io/yaml"
)

const (
	clusterTimeout   = 20 * time.Second
	maxResponseBytes = 64 << 20

	acceptJSON = "application/json"
	// Names, labels and annotations only: Secrets and ConfigMaps are listed
	// this way so that their values never reach the tablet.
	acceptMetadata = "application/json;as=PartialObjectMetadataList;v=v1;g=meta.k8s.io,application/json"
	mergePatch     = "application/merge-patch+json"
)

var errNoKubeconfig = errors.New("no kubeconfig")

// kubeconfig is the part of a kubeconfig file the app reads. Only client
// certificates and bearer tokens are supported: the tablet has no cloud CLI
// for exec plugins.
type kubeconfig struct {
	CurrentContext string `json:"current-context"`
	Contexts       []struct {
		Name    string `json:"name"`
		Context struct {
			Cluster string `json:"cluster"`
			User    string `json:"user"`
		} `json:"context"`
	} `json:"contexts"`
	Clusters []struct {
		Name    string `json:"name"`
		Cluster struct {
			Server                   string `json:"server"`
			CertificateAuthorityData string `json:"certificate-authority-data"`
			InsecureSkipTLSVerify    bool   `json:"insecure-skip-tls-verify"`
			TLSServerName            string `json:"tls-server-name"`
		} `json:"cluster"`
	} `json:"clusters"`
	Users []struct {
		Name string `json:"name"`
		User struct {
			ClientCertificateData string `json:"client-certificate-data"`
			ClientKeyData         string `json:"client-key-data"`
			Token                 string `json:"token"`
		} `json:"user"`
	} `json:"users"`
}

// cluster is an authenticated connection to one API server.
type cluster struct {
	context string
	server  string
	token   string
	http    *http.Client
}

// kube loads the kubeconfig again when the file changes, so a new push
// applies without restarting the backend.
type kube struct {
	path string

	mu      sync.Mutex
	modTime time.Time
	current *cluster
}

func (k *kube) cluster() (*cluster, error) {
	info, err := os.Stat(k.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, errNoKubeconfig
		}
		return nil, err
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.current != nil && info.ModTime().Equal(k.modTime) {
		return k.current, nil
	}
	raw, err := os.ReadFile(k.path)
	if err != nil {
		return nil, err
	}
	c, err := parseKubeconfig(raw)
	if err != nil {
		return nil, err
	}
	k.current, k.modTime = c, info.ModTime()
	return c, nil
}

func decodeData(field, value string) ([]byte, error) {
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(value))
	if err != nil {
		return nil, fmt.Errorf("kubeconfig %s: %w", field, err)
	}
	return b, nil
}

func parseKubeconfig(raw []byte) (*cluster, error) {
	var cfg kubeconfig
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("kubeconfig: %w", err)
	}
	var clusterName, userName string
	for _, c := range cfg.Contexts {
		if c.Name == cfg.CurrentContext {
			clusterName, userName = c.Context.Cluster, c.Context.User
		}
	}
	if clusterName == "" {
		return nil, fmt.Errorf("kubeconfig: current context %q not found", cfg.CurrentContext)
	}
	out := &cluster{context: cfg.CurrentContext}
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
	found := false
	for _, c := range cfg.Clusters {
		if c.Name != clusterName {
			continue
		}
		found = true
		out.server = strings.TrimRight(c.Cluster.Server, "/")
		tlsCfg.InsecureSkipVerify = c.Cluster.InsecureSkipTLSVerify
		tlsCfg.ServerName = c.Cluster.TLSServerName
		if c.Cluster.CertificateAuthorityData != "" {
			pem, err := decodeData("certificate-authority-data", c.Cluster.CertificateAuthorityData)
			if err != nil {
				return nil, err
			}
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(pem) {
				return nil, errors.New("kubeconfig: no certificate in certificate-authority-data")
			}
			tlsCfg.RootCAs = pool
		}
	}
	if !found || out.server == "" {
		return nil, fmt.Errorf("kubeconfig: cluster %q not found", clusterName)
	}
	for _, u := range cfg.Users {
		if u.Name != userName {
			continue
		}
		out.token = u.User.Token
		if u.User.ClientCertificateData != "" {
			crt, err := decodeData("client-certificate-data", u.User.ClientCertificateData)
			if err != nil {
				return nil, err
			}
			key, err := decodeData("client-key-data", u.User.ClientKeyData)
			if err != nil {
				return nil, err
			}
			pair, err := tls.X509KeyPair(crt, key)
			if err != nil {
				return nil, fmt.Errorf("kubeconfig client certificate: %w", err)
			}
			tlsCfg.Certificates = []tls.Certificate{pair}
		}
	}
	out.http = &http.Client{
		Timeout:   clusterTimeout,
		Transport: &http.Transport{TLSClientConfig: tlsCfg, MaxIdleConnsPerHost: 8, IdleConnTimeout: 90 * time.Second},
	}
	return out, nil
}

// apiError is a non-2xx answer of the API server.
type apiError struct {
	code    int
	message string
}

func (e *apiError) Error() string {
	if e.message != "" {
		return fmt.Sprintf("API %d: %s", e.code, e.message)
	}
	return fmt.Sprintf("API %d", e.code)
}

func isNotFound(err error) bool {
	var a *apiError
	return errors.As(err, &a) && a.code == http.StatusNotFound
}

func (c *cluster) do(ctx context.Context, method, path string, query url.Values, accept, contentType string, body []byte) ([]byte, error) {
	u := c.server + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "lookout-remarkable")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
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
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var status struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(data, &status)
		msg := status.Message
		if msg == "" && len(data) < 300 {
			msg = strings.TrimSpace(string(data))
		}
		return nil, &apiError{code: resp.StatusCode, message: msg}
	}
	return data, nil
}

func (c *cluster) get(ctx context.Context, path string, query url.Values) ([]byte, error) {
	return c.do(ctx, http.MethodGet, path, query, acceptJSON, "", nil)
}

// getObject decodes one JSON object.
func (c *cluster) getObject(ctx context.Context, path string, query url.Values) (object, error) {
	data, err := c.get(ctx, path, query)
	if err != nil {
		return nil, err
	}
	return decodeObject(data)
}

// list returns the items of a list path.
func (c *cluster) list(ctx context.Context, path string, query url.Values, accept string) ([]object, error) {
	data, err := c.do(ctx, http.MethodGet, path, query, accept, "", nil)
	if err != nil {
		return nil, err
	}
	var l struct {
		Items []object `json:"items"`
	}
	if err := json.Unmarshal(data, &l); err != nil {
		return nil, fmt.Errorf("decode %s: %w", path, err)
	}
	return l.Items, nil
}

func (c *cluster) patch(ctx context.Context, path string, body any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	_, err = c.do(ctx, http.MethodPatch, path, nil, acceptJSON, mergePatch, raw)
	return err
}
