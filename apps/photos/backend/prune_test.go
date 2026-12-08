package main

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// writeAged writes n files of size bytes, file 0 being the oldest.
func writeAged(t *testing.T, dir string, n, size int) {
	t.Helper()
	base := time.Now().Add(-time.Hour)
	for i := range n {
		p := filepath.Join(dir, strconv.Itoa(i)+".json")
		if err := os.WriteFile(p, make([]byte, size), 0o600); err != nil {
			t.Fatal(err)
		}
		at := base.Add(time.Duration(i) * time.Second)
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
}

func names(t *testing.T, dir string) map[string]bool {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, e := range entries {
		got[e.Name()] = true
	}
	return got
}

func TestPruneDirKeepsTheNewestFiles(t *testing.T) {
	dir := t.TempDir()
	writeAged(t, dir, 5, 10)
	pruneDir(dir, 3, 1<<20)
	got := names(t, dir)
	if len(got) != 3 || !got["2.json"] || !got["3.json"] || !got["4.json"] {
		t.Fatalf("kept %v", got)
	}
}

func TestPruneDirHonoursTheByteBudget(t *testing.T) {
	dir := t.TempDir()
	writeAged(t, dir, 5, 100)
	pruneDir(dir, 100, 250)
	got := names(t, dir)
	if len(got) != 2 || !got["3.json"] || !got["4.json"] {
		t.Fatalf("kept %v", got)
	}
}

func TestPruneDirKeepsTheNewestFileOverBudget(t *testing.T) {
	dir := t.TempDir()
	writeAged(t, dir, 2, 1000)
	pruneDir(dir, 10, 10)
	if got := names(t, dir); len(got) != 1 || !got["1.json"] {
		t.Fatalf("kept %v", got)
	}
}

func TestPruneDirLeavesTemporaryFiles(t *testing.T) {
	dir := t.TempDir()
	writeAged(t, dir, 3, 10)
	if err := os.WriteFile(filepath.Join(dir, ".tmp-1"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	pruneDir(dir, 1, 1<<20)
	if got := names(t, dir); len(got) != 2 || !got[".tmp-1"] || !got["2.json"] {
		t.Fatalf("kept %v", got)
	}
}

func TestPruneDirIgnoresAMissingDirectory(t *testing.T) {
	pruneDir(filepath.Join(t.TempDir(), "missing"), 1, 1)
}
