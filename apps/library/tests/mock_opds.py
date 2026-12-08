#!/usr/bin/env python3
"""Mock OPDS catalog shaped like BookOrbit 3.10, for the screenshots.

Serves /api/v1/opds (Basic auth tablet / secret-pass): a navigation root,
authors, series, a paged acquisition catalog of 120 books, OpenSearch,
covers as PNG and minimal EPUB and PDF files.

Usage: mock_opds.py <port> [bind address, default 127.0.0.1]
"""
import base64
import io
import struct
import sys
import zipfile
import zlib
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, quote, urlparse
from xml.sax.saxutils import escape

BASE = "/api/v1/opds"
NAV = "application/atom+xml;profile=opds-catalog;kind=navigation"
ACQ = "application/atom+xml;profile=opds-catalog;kind=acquisition"

AUTHORS = ["Alexandre Dumas", "Victor Hugo", "Jules Verne", "George Sand", "Émile Zola",
           "Gustave Flaubert", "Honoré de Balzac", "Colette", "Marcel Proust", "Albert Camus"]
WORDS = ["Le Comte", "Les Misérables", "Vingt mille lieues", "La Mare au diable", "Germinal",
         "Madame Bovary", "Le Père Goriot", "Chéri", "Du côté de chez Swann", "L'Étranger",
         "Les Trois Mousquetaires", "Notre-Dame", "Le Tour du monde", "Indiana", "Nana"]
SUMMARY = ("Un roman du dix-neuvième siècle, dans une édition numérique propre. "
           "Le texte suit le héros de Marseille à Paris, à travers trahisons, prisons et retours.\n"
           "Cette description est assez longue pour remplir plusieurs lignes du panneau de détail "
           "et vérifier que le texte se coupe correctement sur l'écran de la tablette.")

BOOKS = []
for i in range(120):
    author = AUTHORS[i % len(AUTHORS)]
    title = WORDS[i % len(WORDS)] + ("" if i < len(WORDS) else " " + ["II", "III", "IV", "V", "VI", "VII", "VIII", "IX"][i // len(WORDS) - 1])
    series = "Romans" if i % 3 == 0 else ""
    BOOKS.append({"id": i + 1, "title": title, "author": author, "series": series, "index": i // 3 + 1,
                  "pdf": i % 4 == 0, "mobi": i % 5 == 0, "cover": i % 7 != 6})


def png(seed, w=300, h=450):
    rows = []
    for y in range(h):
        row = bytearray([0])
        for x in range(w):
            band = ((x + seed * 13) // 30 + (y // 45)) % 4
            v = [40, 110, 180, 235][band]
            if 60 < y < 120:
                v = 250
            row += bytes([v, v, v])
        rows.append(bytes(row))
    raw = zlib.compress(b"".join(rows))

    def chunk(kind, data):
        c = struct.pack(">I", len(data)) + kind + data
        return c + struct.pack(">I", zlib.crc32(kind + data) & 0xffffffff)
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 2, 0, 0, 0))
            + chunk(b"IDAT", raw) + chunk(b"IEND", b""))


def epub(book):
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w") as z:
        z.writestr(zipfile.ZipInfo("mimetype"), "application/epub+zip")
        z.writestr("META-INF/container.xml", '<?xml version="1.0"?><container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>')
        z.writestr("OEBPS/content.opf", f'<?xml version="1.0"?><package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="id"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:identifier id="id">mock-{book["id"]}</dc:identifier><dc:title>{escape(book["title"])}</dc:title><dc:creator>{escape(book["author"])}</dc:creator><dc:language>fr</dc:language><meta property="dcterms:modified">2026-01-01T00:00:00Z</meta></metadata><manifest><item id="c" href="c.xhtml" media-type="application/xhtml+xml" properties="nav"/></manifest><spine><itemref idref="c"/></spine></package>')
        z.writestr("OEBPS/c.xhtml", f'<?xml version="1.0"?><html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops"><head><title>{escape(book["title"])}</title></head><body><nav epub:type="toc"><ol><li><a href="c.xhtml">Start</a></li></ol></nav><h1>{escape(book["title"])}</h1><p>{escape(SUMMARY)}</p></body></html>')
    return buf.getvalue()


def entry(b):
    out = [f"<entry><title>{escape(b['title'])}</title><id>urn:bookorbit:book:{b['id']}</id>",
           f"<author><name>{escape(b['author'])}</name></author>",
           f"<content type=\"text\">{escape(SUMMARY)}</content>",
           "<dc:language>fr</dc:language><dc:publisher>Éditions Mock</dc:publisher>"]
    if b["series"]:
        out.append(f'<link rel="http://opds-spec.org/sort/series" href="{BASE}/catalog?series={quote(b["series"])}" title="{b["series"]} #{b["index"]}"/>')
    if b["cover"]:
        out.append(f'<link rel="http://opds-spec.org/image" href="{BASE}/{b["id"]}/cover?t=x" type="image/png"/>')
        out.append(f'<link rel="http://opds-spec.org/image/thumbnail" href="{BASE}/{b["id"]}/thumbnail?t=x" type="image/png"/>')
    out.append(f'<link rel="http://opds-spec.org/acquisition" href="{BASE}/{b["id"]}/download?fileId=1" type="application/epub+zip" title="EPUB"/>')
    if b["pdf"]:
        out.append(f'<link rel="http://opds-spec.org/acquisition" href="{BASE}/{b["id"]}/download?fileId=2" type="application/pdf" title="PDF"/>')
    if b["mobi"]:
        out.append(f'<link rel="http://opds-spec.org/acquisition" href="{BASE}/{b["id"]}/download?fileId=3" type="application/x-mobipocket-ebook" title="MOBI"/>')
    out.append("</entry>")
    return "".join(out)


def nav_entry(title, href, content):
    return (f"<entry><title>{escape(title)}</title><id>{escape(href)}</id><content type=\"text\">{escape(content)}</content>"
            f'<link rel="subsection" href="{escape(href)}" type="{NAV}"/></entry>')


def feed(title, links, entries, total=None):
    head = ('<?xml version="1.0" encoding="UTF-8"?><feed xmlns="http://www.w3.org/2005/Atom" xmlns:dc="http://purl.org/dc/terms/" '
            'xmlns:opds="http://opds-spec.org/2010/catalog" xmlns:opensearch="http://a9.com/-/spec/opensearch/1.1/">'
            f"<title>{escape(title)}</title><id>urn:mock</id><updated>2026-12-02T00:00:00Z</updated>")
    if total is not None:
        head += f"<opensearch:totalResults>{total}</opensearch:totalResults>"
    links = links + [f'<link rel="search" href="{BASE}/search.opds" type="application/opensearchdescription+xml"/>',
                     f'<link rel="search" href="{BASE}/catalog?q={{searchTerms}}" type="application/atom+xml" title="Search"/>']
    return head + "".join(links) + "".join(entries) + "</feed>"


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def send(self, body, ctype="application/atom+xml;profile=opds-catalog", status=200):
        if isinstance(body, str):
            body = body.encode()
        self.send_response(status)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        u = urlparse(self.path)
        q = {k: v[0] for k, v in parse_qs(u.query).items()}
        auth = self.headers.get("Authorization", "")
        if auth != "Basic " + base64.b64encode(b"tablet:secret-pass").decode():
            self.send_response(401)
            self.send_header("WWW-Authenticate", 'Basic realm="bookorbit OPDS"')
            self.end_headers()
            return
        p = u.path.rstrip("/")
        if p == BASE:
            return self.send(feed("BookOrbit", [], [
                nav_entry("All books", f"{BASE}/catalog", "Every book in the library"),
                nav_entry("Recently added", f"{BASE}/catalog?recent=1", "Newest first"),
                nav_entry("Authors", f"{BASE}/authors", "Browse by author"),
                nav_entry("Series", f"{BASE}/series", "Browse by series"),
            ]))
        if p == f"{BASE}/authors":
            return self.send(feed("Authors", [], [nav_entry(a, f"{BASE}/catalog?author={quote(a)}", "") for a in AUTHORS]))
        if p == f"{BASE}/series":
            return self.send(feed("Series", [], [nav_entry("Romans", f"{BASE}/catalog?series=Romans", "40 books")]))
        if p == f"{BASE}/search.opds":
            return self.send('<?xml version="1.0"?><OpenSearchDescription xmlns="http://a9.com/-/spec/opensearch/1.1/">'
                             f'<Url type="{ACQ}" template="{BASE}/catalog?q={{searchTerms}}"/></OpenSearchDescription>',
                             "application/opensearchdescription+xml")
        if p == f"{BASE}/catalog":
            books = BOOKS
            if "author" in q:
                books = [b for b in books if b["author"] == q["author"]]
            if "series" in q:
                books = [b for b in books if b["series"] == q["series"]]
            if "q" in q:
                needle = q["q"].lower()
                books = [b for b in books if needle in b["title"].lower() or needle in b["author"].lower()]
            if "recent" in q:
                books = list(reversed(books))
            page, size = int(q.get("page", 1)), int(q.get("size", 50))
            chunk = books[(page - 1) * size: page * size]
            links = []
            if page * size < len(books):
                rest = {k: v for k, v in q.items() if k not in ("page", "size")}
                extra = "".join(f"&{k}={quote(v)}" for k, v in rest.items())
                links.append(f'<link rel="next" href="{BASE}/catalog?page={page + 1}&amp;size={size}{escape(extra)}" type="{ACQ}"/>')
            title = "Search: " + q["q"] if "q" in q else q.get("author") or q.get("series") or ("Recently added" if "recent" in q else "All books")
            return self.send(feed(title, links, [entry(b) for b in chunk], total=len(books)))
        parts = p[len(BASE) + 1:].split("/")
        if len(parts) == 2 and parts[0].isdigit():
            b = BOOKS[int(parts[0]) - 1]
            if parts[1] in ("cover", "thumbnail"):
                if not b["cover"]:
                    return self.send("no cover", "text/plain", 404)
                return self.send(png(b["id"]), "image/png")
            if parts[1] == "download":
                if q.get("fileId") == "2":
                    return self.send(b"%PDF-1.4\n%mock\n", "application/pdf")
                return self.send(epub(b), "application/epub+zip")
        self.send("not found", "text/plain", 404)


if __name__ == "__main__":
    host = sys.argv[2] if len(sys.argv) > 2 else "127.0.0.1"
    ThreadingHTTPServer((host, int(sys.argv[1])), Handler).serve_forever()
