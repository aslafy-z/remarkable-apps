package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
)

// testEntry is one entry of a ZIM file built by writeTestZim.
type testEntry struct {
	ns    byte
	path  string
	title string
	mime  string
	data  []byte
	// Path (same namespace) this entry redirects to; empty for content.
	redirect string
	// Cluster the content goes to, an index into testZim.clusters.
	cluster int
}

type testZim struct {
	minor   uint16
	entries []testEntry
	// Compression of each cluster: compNone, compXZ or compZstd, plus
	// clusterExtended for 64-bit offsets.
	clusters []byte
	mainPath string
	// Paths of the front articles; written as X/listing/titleOrdered/v1
	// when not nil.
	front []string
	// Leave the title pointer list out, as ZIM 6.2 and later may.
	noTitleList bool
}

// writeTestZim writes a ZIM file following the format specification, so
// that the reader is tested against the layout libzim produces.
func writeTestZim(t *testing.T, z testZim) string {
	t.Helper()
	entries := append([]testEntry(nil), z.entries...)
	clusters := append([]byte(nil), z.clusters...)
	if z.front != nil {
		// The listing goes to a cluster of its own, uncompressed, as libzim
		// writes it.
		clusters = append(clusters, compNone)
		entries = append(entries, testEntry{ns: 'X', path: "listing/titleOrdered/v1",
			mime: "application/octet-stream+zimlisting", cluster: len(clusters) - 1})
	}
	pathKey := func(e testEntry) string { return string(e.ns) + "/" + e.path }
	sort.Slice(entries, func(i, j int) bool { return pathKey(entries[i]) < pathKey(entries[j]) })
	index := map[string]int{}
	for i, e := range entries {
		index[pathKey(e)] = i
	}
	if z.front != nil {
		fronts := append([]string(nil), z.front...)
		title := func(p string) string {
			e := entries[index["C/"+p]]
			if e.title != "" {
				return e.title
			}
			return e.path
		}
		sort.Slice(fronts, func(i, j int) bool { return title(fronts[i]) < title(fronts[j]) })
		var buf bytes.Buffer
		for _, p := range fronts {
			binary.Write(&buf, binary.LittleEndian, uint32(index["C/"+p]))
		}
		entries[index["X/listing/titleOrdered/v1"]].data = buf.Bytes()
	}

	var mimes []string
	mimeIndex := map[string]int{}
	for _, e := range entries {
		if e.redirect == "" {
			if _, ok := mimeIndex[e.mime]; !ok {
				mimeIndex[e.mime] = len(mimes)
				mimes = append(mimes, e.mime)
			}
		}
	}

	// Blobs per cluster, in entry order.
	blobs := make([][][]byte, len(clusters))
	blobOf := make([]int, len(entries))
	for i, e := range entries {
		if e.redirect != "" {
			continue
		}
		blobOf[i] = len(blobs[e.cluster])
		blobs[e.cluster] = append(blobs[e.cluster], e.data)
	}

	var out bytes.Buffer
	out.Write(make([]byte, 80))
	mimeListPos := out.Len()
	for _, m := range mimes {
		out.WriteString(m)
		out.WriteByte(0)
	}
	out.WriteByte(0)

	direntPos := make([]uint64, len(entries))
	for i, e := range entries {
		direntPos[i] = uint64(out.Len())
		le := binary.LittleEndian
		if e.redirect != "" {
			binary.Write(&out, le, uint16(mimeRedir))
		} else {
			binary.Write(&out, le, uint16(mimeIndex[e.mime]))
		}
		out.WriteByte(0)
		out.WriteByte(e.ns)
		binary.Write(&out, le, uint32(0))
		if e.redirect != "" {
			target, ok := index[string(e.ns)+"/"+e.redirect]
			if !ok {
				t.Fatalf("redirect target %q missing", e.redirect)
			}
			binary.Write(&out, le, uint32(target))
		} else {
			binary.Write(&out, le, uint32(e.cluster))
			binary.Write(&out, le, uint32(blobOf[i]))
		}
		out.WriteString(e.path)
		out.WriteByte(0)
		out.WriteString(e.title)
		out.WriteByte(0)
	}

	pathPtrPos := out.Len()
	for _, p := range direntPos {
		binary.Write(&out, binary.LittleEndian, p)
	}
	titlePtrPos := out.Len()
	order := make([]int, len(entries))
	for i := range order {
		order[i] = i
	}
	titleKey := func(e testEntry) string {
		if e.title != "" {
			return string(e.ns) + "/" + e.title
		}
		return string(e.ns) + "/" + e.path
	}
	sort.SliceStable(order, func(i, j int) bool { return titleKey(entries[order[i]]) < titleKey(entries[order[j]]) })
	for _, i := range order {
		binary.Write(&out, binary.LittleEndian, uint32(i))
	}

	clusterPos := make([]uint64, len(clusters))
	for c, info := range clusters {
		clusterPos[c] = uint64(out.Len())
		out.WriteByte(info)
		width := 4
		if info&clusterExtended != 0 {
			width = 8
		}
		var body bytes.Buffer
		offset := uint64(width * (len(blobs[c]) + 1))
		for _, b := range append(blobs[c], nil) {
			if width == 8 {
				binary.Write(&body, binary.LittleEndian, offset)
			} else {
				binary.Write(&body, binary.LittleEndian, uint32(offset))
			}
			offset += uint64(len(b))
		}
		for _, b := range blobs[c] {
			body.Write(b)
		}
		switch info & 0x0f {
		case compNone:
			out.Write(body.Bytes())
		case compZstd:
			enc, err := zstd.NewWriter(&out)
			if err != nil {
				t.Fatal(err)
			}
			enc.Write(body.Bytes())
			enc.Close()
		case compXZ:
			enc, err := xz.NewWriter(&out)
			if err != nil {
				t.Fatal(err)
			}
			enc.Write(body.Bytes())
			enc.Close()
		}
	}
	clusterPtrPos := out.Len()
	for _, p := range clusterPos {
		binary.Write(&out, binary.LittleEndian, p)
	}
	checksumPos := out.Len()
	out.Write(make([]byte, 16))

	b := out.Bytes()
	le := binary.LittleEndian
	le.PutUint32(b[0:], zimMagic)
	le.PutUint16(b[4:], 6)
	le.PutUint16(b[6:], z.minor)
	le.PutUint32(b[24:], uint32(len(entries)))
	le.PutUint32(b[28:], uint32(len(clusters)))
	le.PutUint64(b[32:], uint64(pathPtrPos))
	le.PutUint64(b[40:], uint64(titlePtrPos))
	if z.noTitleList {
		le.PutUint64(b[40:], ^uint64(0))
	}
	le.PutUint64(b[48:], uint64(clusterPtrPos))
	le.PutUint64(b[56:], uint64(mimeListPos))
	main := uint32(noEntry)
	if z.mainPath != "" {
		main = uint32(index[z.mainPath])
	}
	le.PutUint32(b[64:], main)
	le.PutUint32(b[68:], noEntry)
	le.PutUint64(b[72:], uint64(checksumPos))

	path := filepath.Join(t.TempDir(), "test.zim")
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}
