package main

import (
	"errors"
	"os"
	"strings"
)

// keyPath holds the Anthropic API key, written by the user over SSH.
const keyPath = "/home/root/.config/croquis/anthropic-key"

var errNoKey = errors.New("no API key")

// keyFile returns the key path, overridable with CROQUIS_KEY_FILE.
func keyFile() string {
	if p := os.Getenv("CROQUIS_KEY_FILE"); p != "" {
		return p
	}
	return keyPath
}

// readKey reads the key at each request, so a new key needs no restart.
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
