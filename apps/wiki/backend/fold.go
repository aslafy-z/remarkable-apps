package main

// Accent- and case-insensitive title index. A ZIM file orders titles by
// their bytes, so "etats" never meets "États" in a binary search. The index
// holds every article title folded (lower case, no diacritics) next to its
// entry number, sorted, in a file searched with positioned reads:
//
//	"WIKIIDX1" | count uint32 | count x uint32 record offsets | records
//	record = folded title, 0, entry number uint32
//
// Little-endian throughout. Building it reads every title once, which
// takes seconds on the tablet, so it is built on the PC when the content
// is prepared and only rebuilt on the tablet for files that lack one.

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

const foldMagic = "WIKIIDX1"

var ligatures = strings.NewReplacer("œ", "oe", "Œ", "oe", "æ", "ae", "Æ", "ae", "ß", "ss",
	"’", "'", "‘", "'", "_", " ")

// fold returns the search key of a title or query.
func fold(s string) string {
	s = ligatures.Replace(s)
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	out, _, err := transform.String(t, s)
	if err != nil {
		out = s
	}
	return strings.ToLower(strings.Join(strings.Fields(out), " "))
}

type foldRecord struct {
	key   string
	entry uint32
}

// buildFoldIndex writes the folded title index of z to path.
func buildFoldIndex(z *zimFile, path string) (int, error) {
	count := z.titleCount()
	front := z.frontArticles() != nil
	records := make([]foldRecord, 0, min(count, 1<<20))
	for i := range count {
		d, err := z.titleAt(i)
		if err != nil {
			return 0, err
		}
		if !front && !z.isArticle(d) {
			continue
		}
		key := fold(d.title())
		if key == "" {
			continue
		}
		records = append(records, foldRecord{key: key, entry: d.Index})
	}
	sort.SliceStable(records, func(i, j int) bool { return records[i].key < records[j].key })

	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return 0, err
	}
	w := bufio.NewWriterSize(f, 1<<16)
	le := binary.LittleEndian
	w.WriteString(foldMagic)
	binary.Write(w, le, uint32(len(records)))
	off := uint32(len(foldMagic) + 4 + 4*len(records))
	for _, r := range records {
		binary.Write(w, le, off)
		off += uint32(len(r.key) + 1 + 4)
	}
	for _, r := range records {
		w.WriteString(r.key)
		w.WriteByte(0)
		binary.Write(w, le, r.entry)
	}
	if err := w.Flush(); err != nil {
		f.Close()
		return 0, err
	}
	if err := f.Close(); err != nil {
		return 0, err
	}
	return len(records), os.Rename(tmp, path)
}

// foldIndex is an open index file.
type foldIndex struct {
	f     *os.File
	count uint32
}

func openFoldIndex(path string) (*foldIndex, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	var h [12]byte
	if _, err := f.ReadAt(h[:], 0); err != nil || string(h[:8]) != foldMagic {
		f.Close()
		return nil, errors.New("not a title index")
	}
	return &foldIndex{f: f, count: binary.LittleEndian.Uint32(h[8:])}, nil
}

func (x *foldIndex) Close() error { return x.f.Close() }

func (x *foldIndex) record(i uint32) (foldRecord, error) {
	var b [4]byte
	if _, err := x.f.ReadAt(b[:], 12+4*int64(i)); err != nil {
		return foldRecord{}, err
	}
	off := int64(binary.LittleEndian.Uint32(b[:]))
	buf := make([]byte, 600)
	n, err := x.f.ReadAt(buf, off)
	if err != nil && err != io.EOF {
		return foldRecord{}, err
	}
	buf = buf[:n]
	k := bytes.IndexByte(buf, 0)
	if k < 0 || k+5 > len(buf) {
		return foldRecord{}, fmt.Errorf("index record %d truncated", i)
	}
	return foldRecord{key: string(buf[:k]), entry: binary.LittleEndian.Uint32(buf[k+1:])}, nil
}

// position returns the index of the first record at or after the folded
// key.
func (x *foldIndex) position(key string) (int, error) {
	var ferr error
	i := sort.Search(int(x.count), func(i int) bool {
		r, err := x.record(uint32(i))
		if err != nil {
			ferr = err
			return true
		}
		return r.key >= key
	})
	return i, ferr
}

// prefix returns the entry numbers whose folded title starts with the
// folded query, in key order.
func (x *foldIndex) prefix(query string, limit int) ([]uint32, error) {
	key := fold(query)
	i, err := x.position(key)
	if err != nil {
		return nil, err
	}
	var out []uint32
	for ; i < int(x.count) && len(out) < limit; i++ {
		r, err := x.record(uint32(i))
		if err != nil {
			return out, err
		}
		if !strings.HasPrefix(r.key, key) {
			break
		}
		out = append(out, r.entry)
	}
	return out, nil
}
