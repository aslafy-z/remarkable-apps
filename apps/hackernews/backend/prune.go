package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// pruneDir keeps the most recently written files of dir within maxFiles
// files and maxBytes bytes, and removes the rest. The newest file is always
// kept. Hidden files are temporary files still being written and are left
// alone.
func pruneDir(dir string, maxFiles int, maxBytes int64) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type file struct {
		name string
		size int64
		mod  int64
	}
	files := make([]file, 0, len(entries))
	for _, e := range entries {
		if !e.Type().IsRegular() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if info, err := e.Info(); err == nil {
			files = append(files, file{e.Name(), info.Size(), info.ModTime().UnixNano()})
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod > files[j].mod })
	var total int64
	for i, f := range files {
		total += f.size
		if i > 0 && (i >= maxFiles || total > maxBytes) {
			_ = os.Remove(filepath.Join(dir, f.name))
		}
	}
}
