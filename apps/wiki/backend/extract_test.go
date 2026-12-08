package main

import (
	"strings"
	"testing"

	"golang.org/x/net/html"
)

const wikiArticle = `<html><head><title>Paris</title></head><body>
<h1 class="article-header">Paris</h1>
<div class="hatnote">Pour les articles homonymes, voir <a href="./Paris_(homonymie)">Paris (homonymie)</a>.</div>
<table class="infobox"><caption>Paris</caption>
<tr><td colspan="2"><img src="./_assets_/abc/Paris_vue.webp" width="250" height="160" alt="Vue de Paris"></td></tr>
<tr><th>Pays</th><td><a href="./France">France</a></td></tr>
<tr><th>Population</th><td>2 100 000 hab.</td></tr>
<tr><th>Cours d'eau</th><td><div>Seine</div><div>Bièvre</div></td></tr>
<tr><th>Préfixe</th><td><span class="mw-empty-elt"></span></td></tr>
<tr><td colspan="2"><figure><img src="./a.png" width="200" height="200"><figcaption>Légende</figcaption></figure><div class="legend">Légende</div></td></tr>
</table>
<p><b>Paris</b> est la <a href="./Capitale" title="Capitale">capitale</a> de la <a href="France#Histoire">France</a><sup class="reference"><a href="#cite_note-1">[1]</a></sup>. Voir <a href="https://fr.wikipedia.org/wiki/Paris">en ligne</a> &amp; <i>plus</i>.</p>
<details open><summary><h2 id="Histoire">Histoire<span class="mw-editsection">[modifier]</span></h2></summary>
<p>Fondée par les <a href="./Parisii">Parisii</a>, voir <a href="#Géographie">plus bas</a>.</p>
<figure><img src="./_assets_/def/Lutece.png" width="220" height="300"><figcaption>Plan de <a href="./Lutèce">Lutèce</a></figcaption></figure>
<ul><li>Premier</li><li>Second<ul><li>Imbriqué</li></ul></li></ul>
<img src="./_assets_/flag.svg" width="20" height="13">
<p>Aire : <span class="mwe-math-element"><math>x</math><img class="mwe-math-fallback-image-inline" src="./m.svg" alt="{\displaystyle \pi r^{2}}"></span> km².</p>
</details>
<h2><span class="mw-headline" id="Géographie">Géographie</span></h2>
<div class="navbox"><p>Navigation à ignorer</p></div>
<pre>code	tab</pre>
<p style="display:none">caché</p>
</body></html>`

func extract(t *testing.T, src string, newScheme bool, path string) ([]block, []imageRef) {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	ns := byte('C')
	if !newScheme {
		ns = 'A'
	}
	return articleToBlocks(doc, linkResolver{newScheme: newScheme, ns: ns, path: path}, documentTitle(doc))
}

func TestArticleToBlocks(t *testing.T) {
	blocks, images := extract(t, wikiArticle, true, "Paris")
	var got []string
	for _, b := range blocks {
		got = append(got, b.Kind+"|"+b.Text)
	}
	all := strings.Join(got, "\n")
	for _, want := range []string{
		`p|Pour les articles homonymes, voir <a href="C%2FParis_%28homonymie%29">Paris (homonymie)</a>.`,
		`cap|Paris`,
		`tr|<b>Pays</b> : <a href="C%2FFrance">France</a>`,
		`tr|<b>Population</b> : 2 100 000 hab.`,
		`tr|<b>Cours d'eau</b> : Seine<br>Bièvre`,
		`cap|Légende`,
		`p|<b>Paris</b> est la <a href="C%2FCapitale">capitale</a> de la <a href="C%2FFrance#Histoire">France</a>. Voir en ligne &amp; <i>plus</i>.`,
		`h|Histoire`,
		`p|Fondée par les <a href="C%2FParisii">Parisii</a>, voir <a href="#G%C3%A9ographie">plus bas</a>.`,
		`cap|Plan de <a href="C%2FLut%C3%A8ce">Lutèce</a>`,
		`li|• Premier`,
		`li|• Second`,
		`li|• Imbriqué`,
		`p|Aire : <i>\pi r^{2}</i> km².`,
		`h|Géographie`,
		"pre|code    tab",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in\n%s", want, all)
		}
	}
	if strings.Count(all, "Légende") != 1 {
		t.Errorf("repeated caption kept:\n%s", all)
	}
	for _, unwanted := range []string{"Préfixe", "modifier", "Navigation à ignorer", "caché", "[1]", "h|Paris"} {
		if strings.Contains(all, unwanted) {
			t.Errorf("unexpected %q in\n%s", unwanted, all)
		}
	}
	if len(images) != 3 || images[0].Path != "_assets_/abc/Paris_vue.webp" || images[0].HintW != 250 {
		t.Errorf("images: %+v", images)
	}
	for _, b := range blocks {
		if b.Kind == kindHeading && b.Text == "Histoire" && (b.Level != 2 || !strings.Contains(b.Anchors, "Histoire")) {
			t.Errorf("heading: %+v", b)
		}
		if b.Kind == kindHeading && b.Text == "Géographie" && b.Anchors != "Géographie" {
			t.Errorf("anchor of older heading markup: %+v", b)
		}
	}
	// The infobox image comes before the rows of its table.
	if blocks[1].Kind != kindCaption || blocks[2].Kind != kindImage {
		t.Errorf("order: %v", got[:4])
	}
}

func TestLinkResolution(t *testing.T) {
	r := linkResolver{newScheme: true, ns: 'C', path: "Dir/Page"}
	for href, want := range map[string]string{
		"Other":                "C%2FDir%2FOther",
		"../Top":               "C%2FTop",
		"./Dir/x#frag":         "C%2FDir%2FDir%2Fx#frag",
		"#local":               "#local",
		"Page#sec":             "#sec",
		"Page":                 "",
		"http://example.com/x": "",
		"mailto:a@b":           "",
		"Caf%C3%A9_(lieu)":     "C%2FDir%2FCaf%C3%A9_%28lieu%29",
	} {
		if got := r.link(href); got != want {
			t.Errorf("%q: got %q, want %q", href, got, want)
		}
	}
	old := linkResolver{newScheme: false, ns: 'A', path: "Paris"}
	if got := old.link("../I/m/x.jpg"); got != "I%2Fm%2Fx.jpg" {
		t.Errorf("old scheme: %q", got)
	}
	if got := old.link("Lyon"); got != "A%2FLyon" {
		t.Errorf("old scheme sibling: %q", got)
	}
	ns, p, frag, ok := parseLink("C%2FDir%2FCaf%C3%A9_%28lieu%29#H%C3%A9")
	if !ok || ns != 'C' || p != "Dir/Café_(lieu)" || frag != "Hé" {
		t.Errorf("parseLink: %c %q %q %v", ns, p, frag, ok)
	}
}

func TestLongBlockSplitWithoutBreakingEntities(t *testing.T) {
	long := strings.Repeat("mot &amp; <b>gras</b> ", 2000)
	w := &blockWriter{seen: map[string]int{}}
	w.emit(kindParagraph, long, 0)
	if len(w.blocks) < 2 {
		t.Fatalf("not split: %d blocks", len(w.blocks))
	}
	for _, b := range w.blocks {
		if len(b.Text) > maxBlockBytes {
			t.Errorf("block of %d bytes", len(b.Text))
		}
		if strings.Contains(b.Text, "<b>") {
			t.Error("markup kept in a split block")
		}
		if i := strings.LastIndexByte(b.Text, '&'); i >= 0 && !strings.Contains(b.Text[i:], ";") {
			t.Errorf("entity cut: %q", b.Text[max(0, len(b.Text)-20):])
		}
	}
}

func TestFold(t *testing.T) {
	for in, want := range map[string]string{
		"États-Unis":    "etats-unis",
		"Œuvre  d’art":  "oeuvre d'art",
		"Tour_Eiffel":   "tour eiffel",
		"ÇA VA":         "ca va",
		"Zürich":        "zurich",
		"kubectl apply": "kubectl apply",
	} {
		if got := fold(in); got != want {
			t.Errorf("fold(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFoldIndex(t *testing.T) {
	z := sampleZim(t, 1, true)
	p := t.TempDir() + "/x.idx"
	n, err := buildFoldIndex(z, p)
	if err != nil || n != 7 {
		t.Fatalf("build: %d %v", n, err)
	}
	x, err := openFoldIndex(p)
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	for q, want := range map[string]string{"etat": "État", "PAR": "Paris,Parme", "pont n": "Pont Neuf", "zz": ""} {
		ids, err := x.prefix(q, 10)
		if err != nil {
			t.Fatal(err)
		}
		var titles []string
		for _, id := range ids {
			d, _ := z.entry(id)
			titles = append(titles, d.title())
		}
		if strings.Join(titles, ",") != want {
			t.Errorf("%q: %v, want %s", q, titles, want)
		}
	}
}
