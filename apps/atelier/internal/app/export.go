package app

import (
	"bytes"
	"compress/zlib"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
)

// flatImage returns the composite as an 8-bit grey image.
func (a *App) flatImage() *image.Gray {
	img := image.NewGray(image.Rect(0, 0, a.doc.W, a.doc.H))
	copy(img.Pix, a.doc.Flat)
	return img
}

func (a *App) exportPNG() {
	name := "atelier-" + a.cfg.Now().Format("20060102-150405") + ".png"
	p := filepath.Join(a.cfg.ExportDir, name)
	var b bytes.Buffer
	if err := png.Encode(&b, a.flatImage()); err != nil {
		a.setMsg("Export impossible : " + err.Error())
		return
	}
	if ok, msg := a.room(int64(b.Len())); !ok {
		a.setMsg(msg)
		return
	}
	if err := writeAtomic(p, b.Bytes()); err != nil {
		a.setMsg("Export impossible : " + err.Error())
		return
	}
	a.refreshUsage()
	a.setMsg("PNG : " + p)
}

// deletePNGs removes the PNG exports, to free Atelier's storage budget.
func (a *App) deletePNGs() {
	m, _ := a.pngExports()
	for _, p := range m {
		os.Remove(p)
	}
	a.refreshUsage()
	a.setMsg(fmt.Sprintf("%d PNG supprimés", len(m)))
}

// PDF writes a one-page PDF holding the drawing as a grey image, the page
// sized for 226 dpi like the tablet's screen.
func PDF(img *image.Gray) []byte {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	pw, ph := float64(w)*72/226, float64(h)*72/226
	var data bytes.Buffer
	zw, _ := zlib.NewWriterLevel(&data, zlib.BestSpeed)
	for y := 0; y < h; y++ {
		zw.Write(img.Pix[y*img.Stride : y*img.Stride+w])
	}
	zw.Close()
	content := fmt.Sprintf("q %.2f 0 0 %.2f 0 0 cm /Im0 Do Q\n", pw, ph)

	var out bytes.Buffer
	var offs []int
	obj := func(body string, stream []byte) {
		offs = append(offs, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s", len(offs), body)
		if stream != nil {
			out.WriteString("\nstream\n")
			out.Write(stream)
			out.WriteString("\nendstream")
		}
		out.WriteString("\nendobj\n")
	}
	out.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	obj("<< /Type /Catalog /Pages 2 0 R >>", nil)
	obj("<< /Type /Pages /Kids [3 0 R] /Count 1 >>", nil)
	obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f] /Resources << /XObject << /Im0 4 0 R >> >> /Contents 5 0 R >>", pw, ph), nil)
	obj(fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceGray /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>", w, h, data.Len()), data.Bytes())
	obj(fmt.Sprintf("<< /Length %d >>", len(content)), []byte(content))
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(offs)+1)
	for _, o := range offs {
		fmt.Fprintf(&out, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offs)+1, xref)
	return out.Bytes()
}

func newUUID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// exportNotebook adds the drawing to the stock document library as a PDF.
func (a *App) exportNotebook() {
	dir := a.cfg.NotebookDir
	if err := ensureDir(dir); err != nil {
		a.setMsg("Export impossible : " + err.Error())
		return
	}
	id := newUUID()
	now := a.cfg.Now()
	ms := strconv.FormatInt(now.UnixMilli(), 10)
	meta := map[string]any{
		"createdTime":      ms,
		"lastModified":     ms,
		"lastOpened":       "0",
		"lastOpenedPage":   0,
		"parent":           "",
		"pinned":           false,
		"type":             "DocumentType",
		"visibleName":      "Atelier " + now.Format("2006-01-02 15h04"),
		"deleted":          false,
		"metadatamodified": false,
		"modified":         false,
		"synced":           false,
		"version":          0,
	}
	content := map[string]any{"fileType": "pdf", "pageCount": 1, "orientation": "portrait"}
	mb, _ := json.MarshalIndent(meta, "", "    ")
	cb, _ := json.MarshalIndent(content, "", "    ")
	pdf := PDF(a.flatImage())
	if ok, msg := a.room(int64(len(pdf))); !ok {
		a.setMsg(msg)
		return
	}
	// The PDF first, the metadata last: the library only lists documents
	// that have a metadata file.
	for _, f := range []struct {
		ext  string
		data []byte
	}{{".pdf", pdf}, {".content", cb}, {".metadata", mb}} {
		if err := writeAtomic(filepath.Join(dir, id+f.ext), f.data); err != nil {
			a.setMsg("Export impossible : " + err.Error())
			os.Remove(filepath.Join(dir, id+".pdf"))
			return
		}
	}
	a.addNotebookID(id)
	a.refreshUsage()
	// xochitl reads its library at start only.
	a.setMsg("Carnet : « " + meta["visibleName"].(string) + " » ajouté, visible dans Mes fichiers au prochain redémarrage de l'interface")
}
