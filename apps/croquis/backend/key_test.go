package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestReadKeyMissing(t *testing.T) {
	_, err := readKey(filepath.Join(t.TempDir(), "absent"))
	if !errors.Is(err, errNoKey) {
		t.Fatalf("err = %v, want errNoKey", err)
	}
}

func TestReadKeyEmpty(t *testing.T) {
	p := filepath.Join(t.TempDir(), "key")
	os.WriteFile(p, []byte(" \n"), 0o600)
	if _, err := readKey(p); !errors.Is(err, errNoKey) {
		t.Fatalf("err = %v, want errNoKey", err)
	}
}

func TestReadKeyTrims(t *testing.T) {
	p := filepath.Join(t.TempDir(), "key")
	os.WriteFile(p, []byte("  sk-ant-api-test\n"), 0o600)
	k, err := readKey(p)
	if err != nil || k != "sk-ant-api-test" {
		t.Fatalf("readKey = %q, %v", k, err)
	}
}
