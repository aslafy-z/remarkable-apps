package main

// A minimal reader of the ZIM format (https://wiki.openzim.org/wiki/ZIM_file_format)
// sized for the tablet: nothing is loaded at open beyond the 80-byte header
// and the MIME type list. Lookups binary-search the pointer lists with
// positioned reads, so the kernel page cache is the only index cache.

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"sync"

	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
)

const (
	zimMagic   = 72173914
	noEntry    = 0xffffffff
	mimeRedir  = 0xffff
	mimeLink   = 0xfffe
	mimeDelete = 0xfffd

	// Cluster compression, low nibble of the first cluster byte.
	compNone1 = 0
	compNone  = 1
	compXZ    = 4
	compZstd  = 5
	// Set when the blob offsets of a cluster are 64-bit.
	clusterExtended = 0x10

	// Decompressed clusters kept in memory per file, and their byte budget.
	clusterCacheEntries = 6
	clusterCacheBytes   = 24 << 20
	// A blob or decompressed cluster larger than this is refused.
	maxClusterBytes = 64 << 20
	// Redirect chains longer than this are treated as loops.
	maxRedirects = 8
)

var errNotFound = errors.New("not found")

// zimFile is an open ZIM archive. It is safe for concurrent use.
type zimFile struct {
	f    *os.File
	size int64

	major, minor  uint16
	entryCount    uint32
	clusterCount  uint32
	pathPtrPos    uint64
	titlePtrPos   uint64
	clusterPtrPos uint64
	mainPage      uint32
	checksumPos   uint64
	mimeTypes     []string

	cacheMu  sync.Mutex
	clusters []cachedCluster
	cacheSum int

	listingMu sync.Mutex
	// The front article listing was looked up: listing holds it, or nil
	// when the archive has none.
	listingDone bool
	listing     *frontListing
}

type cachedCluster struct {
	n    uint32
	data []byte
}

// dirent is a directory entry. A redirect has Redirect set and no cluster.
type dirent struct {
	Index     uint32
	MimeIndex uint16
	Namespace byte
	Cluster   uint32
	Blob      uint32
	Redirect  uint32
	Path      string
	Title     string
}

func (d *dirent) isRedirect() bool { return d.MimeIndex == mimeRedir }

// title returns the title of the entry, which defaults to its path.
func (d *dirent) title() string {
	if d.Title != "" {
		return d.Title
	}
	return d.Path
}

func openZim(path string) (*zimFile, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	z, err := newZim(f)
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return z, nil
}

func newZim(f *os.File) (*zimFile, error) {
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	var h [80]byte
	if _, err := f.ReadAt(h[:], 0); err != nil {
		return nil, fmt.Errorf("header: %w", err)
	}
	le := binary.LittleEndian
	if le.Uint32(h[0:]) != zimMagic {
		return nil, errors.New("not a ZIM file")
	}
	z := &zimFile{
		f:             f,
		size:          st.Size(),
		major:         le.Uint16(h[4:]),
		minor:         le.Uint16(h[6:]),
		entryCount:    le.Uint32(h[24:]),
		clusterCount:  le.Uint32(h[28:]),
		pathPtrPos:    le.Uint64(h[32:]),
		titlePtrPos:   le.Uint64(h[40:]),
		clusterPtrPos: le.Uint64(h[48:]),
		mainPage:      le.Uint32(h[64:]),
		checksumPos:   le.Uint64(h[72:]),
	}
	if z.major != 5 && z.major != 6 {
		return nil, fmt.Errorf("unsupported ZIM version %d.%d", z.major, z.minor)
	}
	mimeListPos := le.Uint64(h[56:])
	if err := z.readMimeTypes(int64(mimeListPos)); err != nil {
		return nil, fmt.Errorf("MIME list: %w", err)
	}
	return z, nil
}

func (z *zimFile) Close() error { return z.f.Close() }

// newNamespaces reports whether the archive uses the namespace scheme of
// ZIM 6.1, where every piece of content lives in namespace C.
func (z *zimFile) newNamespaces() bool { return z.major >= 6 && z.minor >= 1 }

func (z *zimFile) readMimeTypes(pos int64) error {
	// The list ends with an empty string and sits before the pointer lists;
	// 64 kB is far more than any real list.
	buf := make([]byte, 64<<10)
	n, err := z.f.ReadAt(buf, pos)
	if err != nil && err != io.EOF {
		return err
	}
	buf = buf[:n]
	for {
		i := bytes.IndexByte(buf, 0)
		if i < 0 {
			return errors.New("unterminated")
		}
		if i == 0 {
			return nil
		}
		z.mimeTypes = append(z.mimeTypes, string(buf[:i]))
		buf = buf[i+1:]
	}
}

// mime returns the MIME type of a content entry.
func (z *zimFile) mime(d *dirent) string {
	if int(d.MimeIndex) < len(z.mimeTypes) {
		return z.mimeTypes[d.MimeIndex]
	}
	return ""
}

func (z *zimFile) readUint64(pos int64) (uint64, error) {
	var b [8]byte
	if _, err := z.f.ReadAt(b[:], pos); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint64(b[:]), nil
}

func (z *zimFile) readUint32(pos int64) (uint32, error) {
	var b [4]byte
	if _, err := z.f.ReadAt(b[:], pos); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(b[:]), nil
}

// entry reads the directory entry at position i of the path-ordered list.
func (z *zimFile) entry(i uint32) (*dirent, error) {
	if i >= z.entryCount {
		return nil, fmt.Errorf("entry %d out of range", i)
	}
	off, err := z.readUint64(int64(z.pathPtrPos) + 8*int64(i))
	if err != nil {
		return nil, err
	}
	// Fixed part plus path and title; long paths are read again in full.
	buf := make([]byte, 512)
	for {
		n, err := z.f.ReadAt(buf, int64(off))
		if err != nil && err != io.EOF {
			return nil, err
		}
		d, complete, perr := parseDirent(buf[:n])
		if perr != nil {
			return nil, fmt.Errorf("entry %d: %w", i, perr)
		}
		if complete {
			d.Index = i
			return d, nil
		}
		if n < len(buf) || len(buf) >= 64<<10 {
			return nil, fmt.Errorf("entry %d: truncated", i)
		}
		buf = make([]byte, 4*len(buf))
	}
}

// parseDirent decodes a directory entry. complete is false when buf ends
// before the title does.
func parseDirent(buf []byte) (*dirent, bool, error) {
	if len(buf) < 12 {
		return nil, false, nil
	}
	le := binary.LittleEndian
	d := &dirent{MimeIndex: le.Uint16(buf[0:]), Namespace: buf[3]}
	rest := buf[8:]
	switch d.MimeIndex {
	case mimeRedir:
		d.Redirect = le.Uint32(rest)
		rest = rest[4:]
	case mimeLink, mimeDelete:
		// No content fields: the path follows the fixed part.
	default:
		if len(rest) < 8 {
			return nil, false, nil
		}
		d.Cluster = le.Uint32(rest)
		d.Blob = le.Uint32(rest[4:])
		rest = rest[8:]
	}
	i := bytes.IndexByte(rest, 0)
	if i < 0 {
		return nil, false, nil
	}
	d.Path = string(rest[:i])
	rest = rest[i+1:]
	j := bytes.IndexByte(rest, 0)
	if j < 0 {
		return nil, false, nil
	}
	d.Title = string(rest[:j])
	return d, true, nil
}

// findPath looks an entry up by namespace and path.
func (z *zimFile) findPath(ns byte, path string) (*dirent, error) {
	var found *dirent
	var ferr error
	key := string(ns) + "/" + path
	i := sort.Search(int(z.entryCount), func(i int) bool {
		if ferr != nil {
			return true
		}
		d, err := z.entry(uint32(i))
		if err != nil {
			ferr = err
			return true
		}
		cmp := strings.Compare(string(d.Namespace)+"/"+d.Path, key)
		if cmp == 0 {
			found = d
		}
		return cmp >= 0
	})
	if ferr != nil {
		return nil, ferr
	}
	if found != nil && found.Index == uint32(i) {
		return found, nil
	}
	if i < int(z.entryCount) {
		d, err := z.entry(uint32(i))
		if err == nil && d.Namespace == ns && d.Path == path {
			return d, nil
		}
	}
	return nil, errNotFound
}

// resolve follows redirects to the content entry.
func (z *zimFile) resolve(d *dirent) (*dirent, error) {
	for range maxRedirects {
		if !d.isRedirect() {
			return d, nil
		}
		next, err := z.entry(d.Redirect)
		if err != nil {
			return nil, err
		}
		d = next
	}
	return nil, errors.New("redirect loop")
}

// clusterBounds returns the file offsets of a cluster's first byte and of
// the byte after it.
func (z *zimFile) clusterBounds(n uint32) (int64, int64, error) {
	if n >= z.clusterCount {
		return 0, 0, fmt.Errorf("cluster %d out of range", n)
	}
	start, err := z.readUint64(int64(z.clusterPtrPos) + 8*int64(n))
	if err != nil {
		return 0, 0, err
	}
	end := z.checksumPos
	if n+1 < z.clusterCount {
		if end, err = z.readUint64(int64(z.clusterPtrPos) + 8*int64(n+1)); err != nil {
			return 0, 0, err
		}
	}
	if end == 0 || end > uint64(z.size) {
		end = uint64(z.size)
	}
	if end <= start {
		return 0, 0, fmt.Errorf("cluster %d: bad bounds", n)
	}
	return int64(start), int64(end), nil
}

// blobRange locates a blob of an uncompressed cluster in the file.
func (z *zimFile) blobRange(start, end int64, info byte, blob uint32) (int64, int64, error) {
	width := int64(4)
	if info&clusterExtended != 0 {
		width = 8
	}
	base := start + 1
	readOff := func(i int64) (int64, error) {
		if width == 8 {
			v, err := z.readUint64(base + 8*i)
			return int64(v), err
		}
		v, err := z.readUint32(base + 4*i)
		return int64(v), err
	}
	first, err := readOff(0)
	if err != nil {
		return 0, 0, err
	}
	if int64(blob) >= first/width-1 {
		return 0, 0, fmt.Errorf("blob %d out of range", blob)
	}
	a, err := readOff(int64(blob))
	if err != nil {
		return 0, 0, err
	}
	b, err := readOff(int64(blob) + 1)
	if err != nil {
		return 0, 0, err
	}
	if a > b || base+b > end {
		return 0, 0, errors.New("bad blob offsets")
	}
	return base + a, base + b, nil
}

// blobReader gives random access to one blob without loading an
// uncompressed cluster into memory; compressed clusters are decompressed
// and cached.
func (z *zimFile) blobReader(cluster, blob uint32) (*io.SectionReader, error) {
	start, end, err := z.clusterBounds(cluster)
	if err != nil {
		return nil, err
	}
	var info [1]byte
	if _, err := z.f.ReadAt(info[:], start); err != nil {
		return nil, err
	}
	switch info[0] & 0x0f {
	case compNone, compNone1:
		a, b, err := z.blobRange(start, end, info[0], blob)
		if err != nil {
			return nil, err
		}
		return io.NewSectionReader(z.f, a, b-a), nil
	}
	data, err := z.clusterData(cluster, start, end, info[0])
	if err != nil {
		return nil, err
	}
	a, b, err := blobInData(data, info[0], blob)
	if err != nil {
		return nil, err
	}
	return io.NewSectionReader(bytes.NewReader(data), int64(a), int64(b-a)), nil
}

// readBlob returns the content of a blob.
func (z *zimFile) readBlob(cluster, blob uint32) ([]byte, error) {
	r, err := z.blobReader(cluster, blob)
	if err != nil {
		return nil, err
	}
	if r.Size() > maxClusterBytes {
		return nil, errors.New("blob too large")
	}
	buf := make([]byte, r.Size())
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

// content returns the data and MIME type of an entry, following redirects.
func (z *zimFile) content(d *dirent) ([]byte, string, error) {
	d, err := z.resolve(d)
	if err != nil {
		return nil, "", err
	}
	if d.MimeIndex == mimeLink || d.MimeIndex == mimeDelete {
		return nil, "", errNotFound
	}
	data, err := z.readBlob(d.Cluster, d.Blob)
	return data, z.mime(d), err
}

func blobInData(data []byte, info byte, blob uint32) (uint64, uint64, error) {
	width := uint64(4)
	if info&clusterExtended != 0 {
		width = 8
	}
	off := func(i uint64) (uint64, bool) {
		p := i * width
		if p+width > uint64(len(data)) {
			return 0, false
		}
		if width == 8 {
			return binary.LittleEndian.Uint64(data[p:]), true
		}
		return uint64(binary.LittleEndian.Uint32(data[p:])), true
	}
	first, ok := off(0)
	if !ok || first < 2*width {
		return 0, 0, errors.New("bad cluster")
	}
	if uint64(blob) >= first/width-1 {
		return 0, 0, fmt.Errorf("blob %d out of range", blob)
	}
	a, ok1 := off(uint64(blob))
	b, ok2 := off(uint64(blob) + 1)
	if !ok1 || !ok2 || a > b || b > uint64(len(data)) {
		return 0, 0, errors.New("bad blob offsets")
	}
	return a, b, nil
}

// clusterData decompresses a cluster, through a small LRU cache.
func (z *zimFile) clusterData(n uint32, start, end int64, info byte) ([]byte, error) {
	z.cacheMu.Lock()
	for i, c := range z.clusters {
		if c.n == n {
			// Move to the front.
			copy(z.clusters[1:i+1], z.clusters[:i])
			z.clusters[0] = c
			z.cacheMu.Unlock()
			return c.data, nil
		}
	}
	z.cacheMu.Unlock()

	raw := io.NewSectionReader(z.f, start+1, end-start-1)
	var r io.Reader
	switch info & 0x0f {
	case compZstd:
		dec, err := zstd.NewReader(raw, zstd.WithDecoderConcurrency(1), zstd.WithDecoderLowmem(true),
			zstd.WithDecoderMaxMemory(maxClusterBytes))
		if err != nil {
			return nil, err
		}
		defer dec.Close()
		r = dec
	case compXZ:
		dec, err := xz.NewReader(raw)
		if err != nil {
			return nil, err
		}
		r = dec
	default:
		return nil, fmt.Errorf("unsupported cluster compression %d", info&0x0f)
	}
	data, err := readClusterBody(r, info)
	if err != nil {
		return nil, fmt.Errorf("cluster %d: %w", n, err)
	}

	z.cacheMu.Lock()
	defer z.cacheMu.Unlock()
	z.clusters = append([]cachedCluster{{n: n, data: data}}, z.clusters...)
	z.cacheSum += len(data)
	for len(z.clusters) > 1 && (len(z.clusters) > clusterCacheEntries || z.cacheSum > clusterCacheBytes) {
		last := z.clusters[len(z.clusters)-1]
		z.cacheSum -= len(last.data)
		z.clusters = z.clusters[:len(z.clusters)-1]
	}
	return data, nil
}

// metadata returns a text value of the M namespace, "" when absent.
func (z *zimFile) metadata(name string) string {
	d, err := z.findPath('M', name)
	if err != nil {
		return ""
	}
	data, _, err := z.content(d)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// metadataBytes returns a binary value of the M namespace, nil when absent.
func (z *zimFile) metadataBytes(name string) []byte {
	d, err := z.findPath('M', name)
	if err != nil {
		return nil
	}
	data, _, err := z.content(d)
	if err != nil {
		return nil
	}
	return data
}

// contentNamespace is the namespace of articles.
func (z *zimFile) contentNamespace() byte {
	if z.newNamespaces() {
		return 'C'
	}
	return 'A'
}

// mainEntry returns the entry of the main page.
func (z *zimFile) mainEntry() (*dirent, error) {
	if z.mainPage != noEntry {
		return z.entry(z.mainPage)
	}
	// ZIM 6.1 files may only carry it as W/mainPage.
	if d, err := z.findPath('W', "mainPage"); err == nil {
		return d, nil
	}
	return nil, errNotFound
}

// frontListing is the list of front articles sorted by title
// (X/listing/titleOrdered/v1), read through r without loading it.
type frontListing struct {
	r     io.ReaderAt
	count uint32
}

func (l *frontListing) at(i uint32) (uint32, error) {
	var b [4]byte
	if _, err := l.r.ReadAt(b[:], 4*int64(i)); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(b[:]), nil
}

// frontArticles returns the title-ordered list of front articles, nil when
// the archive has none (older files). A lookup that fails on a read error
// is tried again next time.
func (z *zimFile) frontArticles() *frontListing {
	z.listingMu.Lock()
	defer z.listingMu.Unlock()
	if z.listingDone {
		return z.listing
	}
	d, err := z.findPath('X', "listing/titleOrdered/v1")
	if err == nil {
		d, err = z.resolve(d)
	}
	if err == nil {
		var r *io.SectionReader
		if r, err = z.blobReader(d.Cluster, d.Blob); err == nil {
			z.listing = &frontListing{r: r, count: uint32(r.Size() / 4)}
		}
	}
	z.listingDone = err == nil || errors.Is(err, errNotFound)
	return z.listing
}

// pathOrder reports whether titles can only be walked in path order: no
// front article listing, and no title pointer list either (ZIM 6.2 and
// later leave the header field at all ones when they omit it).
func (z *zimFile) pathOrder() bool {
	return z.frontArticles() == nil && (z.titlePtrPos == ^uint64(0) || z.titlePtrPos >= uint64(z.size))
}

// titleAt returns the entry at position i of the title order: the front
// article list when there is one, else the full title pointer list, else
// the path order.
func (z *zimFile) titleAt(i uint32) (*dirent, error) {
	if l := z.frontArticles(); l != nil {
		idx, err := l.at(i)
		if err != nil {
			return nil, err
		}
		return z.entry(idx)
	}
	if z.pathOrder() {
		return z.entry(i)
	}
	idx, err := z.readUint32(int64(z.titlePtrPos) + 4*int64(i))
	if err != nil {
		return nil, err
	}
	return z.entry(idx)
}

// orderKey returns the key titleAt's order is sorted by, for an entry, and
// the key of a title prefix to search in that order.
func (z *zimFile) orderKey(d *dirent) string {
	switch {
	case z.frontArticles() != nil:
		return d.title()
	case z.pathOrder():
		return string(d.Namespace) + "/" + d.Path
	}
	return string(d.Namespace) + "/" + d.title()
}

func (z *zimFile) prefixKey(prefix string) string {
	switch {
	case z.frontArticles() != nil:
		return prefix
	case z.pathOrder():
		return string(z.contentNamespace()) + "/" + strings.ReplaceAll(prefix, " ", "_")
	}
	return string(z.contentNamespace()) + "/" + prefix
}

// titleCount is the length of the title order used by titleAt.
func (z *zimFile) titleCount() uint32 {
	if l := z.frontArticles(); l != nil {
		return l.count
	}
	return z.entryCount
}

// isArticle reports whether an entry is something to read: an HTML page or
// a redirect, in the content namespace.
func (z *zimFile) isArticle(d *dirent) bool {
	if d.Namespace != z.contentNamespace() {
		return false
	}
	if d.isRedirect() {
		return true
	}
	return strings.HasPrefix(z.mime(d), "text/html")
}

// titlePrefix returns up to limit articles whose title starts with prefix,
// in title order. scanLimit bounds the entries examined past the first
// match, which matters only without a front article list.
func (z *zimFile) titlePrefix(prefix string, limit int) ([]*dirent, error) {
	front := z.frontArticles() != nil
	key := z.prefixKey(prefix)
	count := z.titleCount()
	var ferr error
	i := sort.Search(int(count), func(i int) bool {
		if ferr != nil {
			return true
		}
		d, err := z.titleAt(uint32(i))
		if err != nil {
			ferr = err
			return true
		}
		return z.orderKey(d) >= key
	})
	if ferr != nil {
		return nil, ferr
	}
	var out []*dirent
	const scanLimit = 400
	for scanned := 0; i < int(count) && len(out) < limit && scanned < scanLimit; i, scanned = i+1, scanned+1 {
		d, err := z.titleAt(uint32(i))
		if err != nil {
			return out, err
		}
		if !strings.HasPrefix(z.orderKey(d), key) {
			break
		}
		if front || z.isArticle(d) {
			out = append(out, d)
		}
	}
	return out, nil
}

// articleCount is the number of front articles, or of entries in the
// content namespace for older files.
func (z *zimFile) articleCount() int {
	if l := z.frontArticles(); l != nil {
		return int(l.count)
	}
	// M/Counter lists "mime=count" pairs separated by ";".
	total := 0
	for _, part := range strings.Split(z.metadata("Counter"), ";") {
		mime, n, ok := strings.Cut(part, "=")
		if ok && strings.HasPrefix(mime, "text/html") {
			var v int
			fmt.Sscanf(n, "%d", &v)
			total += v
		}
	}
	if total > 0 {
		return total
	}
	return int(z.entryCount)
}

// titlePosition returns the position in the title order of the first
// title at or after prefix.
func (z *zimFile) titlePosition(prefix string) (int, error) {
	key := z.prefixKey(prefix)
	var ferr error
	i := sort.Search(int(z.titleCount()), func(i int) bool {
		if ferr != nil {
			return true
		}
		d, err := z.titleAt(uint32(i))
		if err != nil {
			ferr = err
			return true
		}
		return z.orderKey(d) >= key
	})
	return i, ferr
}

// readClusterBody reads a decompressed cluster: its blob offset table,
// whose last entry is the size of the whole, then the blobs. Reading stops
// there, so whatever follows the compressed stream in the file (the next
// structure after the last cluster) is never decoded.
func readClusterBody(r io.Reader, info byte) ([]byte, error) {
	width := 4
	if info&clusterExtended != 0 {
		width = 8
	}
	offset := func(b []byte) uint64 {
		if width == 8 {
			return binary.LittleEndian.Uint64(b)
		}
		return uint64(binary.LittleEndian.Uint32(b))
	}
	head := make([]byte, width)
	if _, err := io.ReadFull(r, head); err != nil {
		return nil, err
	}
	first := offset(head)
	if first < uint64(2*width) || first%uint64(width) != 0 || first > maxClusterBytes {
		return nil, errors.New("bad blob offset table")
	}
	table := make([]byte, first)
	copy(table, head)
	if _, err := io.ReadFull(r, table[width:]); err != nil {
		return nil, err
	}
	total := offset(table[first-uint64(width):])
	if total < first || total > maxClusterBytes {
		return nil, errors.New("bad cluster size")
	}
	data := make([]byte, total)
	copy(data, table)
	if _, err := io.ReadFull(r, data[first:]); err != nil {
		return nil, err
	}
	return data, nil
}
