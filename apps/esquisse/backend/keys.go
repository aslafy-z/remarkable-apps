package main

import (
	"errors"
	"os"
	"strings"
)

// Key files, written by the user over SSH. The Anthropic key is shared with
// the Croquis app.
const (
	anthropicKeyPath  = "/home/root/.config/croquis/anthropic-key"
	openrouterKeyPath = "/home/root/.config/esquisse/openrouter-key"
	configDir         = "/home/root/.config/esquisse"
	dataDir           = "/home/root/.local/share/esquisse"
	exportDir         = "/home/root/esquisse"
)

// Storage: the app's 100 MB budget minus about 15 MB of code.
const (
	dataBudgetBytes    = 85 << 20
	sessionBudgetBytes = 5 << 20
	// Every app on the tablet refuses large writes below this free space.
	minFreeHomeBytes = 1536 << 20
)

func envOr(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

// readKey reads a key file at each request, so a new key needs no restart.
func readKey(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", errNoKey
		}
		return "", err
	}
	k := strings.TrimSpace(string(raw))
	if k == "" {
		return "", errNoKey
	}
	return k, nil
}
