package main

import (
	"context"
	"crypto/rand"
	"errors"
	"html/template"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// pairing serves the page the phone opens from the tablet's QR code. It
// runs only while the tablet shows that code, on the local network, and
// only accepts calendar addresses: it never gives anything back.
type pairing struct {
	st      *store
	port    int
	ttl     time.Duration
	lanAddr func() string
	// Called after calendars were added from the page.
	onAdded func(names []string)

	mu    sync.Mutex
	srv   *http.Server
	code  string
	bound int
	tries int
	timer *time.Timer
}

const maxPairTries = 10

func newPairing(st *store, port int) *pairing {
	return &pairing{st: st, port: port, ttl: 15 * time.Minute, lanAddr: lanAddress, onAdded: func([]string) {}}
}

func randomCode() string {
	const alphabet = "abcdefghijkmnpqrstuvwxyz23456789"
	b := make([]byte, 10)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b)
}

// start opens the page (or keeps the open one) and returns its address.
func (p *pairing) start() (string, error) {
	host := p.lanAddr()
	if host == "" {
		return "", errors.New("la tablette n'est sur aucun réseau Wi-Fi")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.srv == nil {
		ln, err := net.Listen("tcp", ":"+strconv.Itoa(p.port))
		if err != nil {
			return "", err
		}
		p.bound = ln.Addr().(*net.TCPAddr).Port
		p.code = randomCode()
		p.tries = 0
		mux := http.NewServeMux()
		mux.HandleFunc("/p/", p.handle)
		srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
		p.srv = srv
		go func() { _ = srv.Serve(ln) }()
	}
	if p.timer != nil {
		p.timer.Stop()
	}
	p.timer = time.AfterFunc(p.ttl, p.stop)
	return "http://" + host + ":" + strconv.Itoa(p.bound) + "/p/" + p.code, nil
}

func (p *pairing) stop() {
	p.mu.Lock()
	srv := p.srv
	p.srv = nil
	p.code = ""
	if p.timer != nil {
		p.timer.Stop()
		p.timer = nil
	}
	p.mu.Unlock()
	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}
}

func (p *pairing) running() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.srv != nil
}

func (p *pairing) valid(code string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.code != "" && code == p.code && p.tries < maxPairTries
}

func (p *pairing) refused() {
	p.mu.Lock()
	p.tries++
	p.mu.Unlock()
}

func (p *pairing) names() []string {
	var out []string
	for _, c := range p.st.calendars() {
		out = append(out, c.name)
	}
	return out
}

func (p *pairing) handle(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimPrefix(r.URL.Path, "/p/")
	if !p.valid(code) {
		renderPair(w, http.StatusNotFound, pairView{Expired: true})
		return
	}
	switch r.Method {
	case http.MethodGet:
		renderPair(w, http.StatusOK, pairView{Existing: p.names()})
	case http.MethodPost:
		p.handlePost(w, r)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (p *pairing) handlePost(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		renderPair(w, http.StatusBadRequest, pairView{Errors: []string{"Formulaire illisible."}, Existing: p.names()})
		return
	}
	lines := strings.Fields(r.PostForm.Get("urls"))
	if len(lines) == 0 {
		renderPair(w, http.StatusOK, pairView{Errors: []string{"Collez au moins une adresse."}, Existing: p.names()})
		return
	}
	if len(lines) > 20 {
		lines = lines[:20]
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	cands := make([]candidate, len(lines))
	errs := make([]error, len(lines))
	var wg sync.WaitGroup
	for i, line := range lines {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cands[i], errs[i] = p.st.check(ctx, line)
		}()
	}
	wg.Wait()
	var ok []candidate
	var msgs []string
	for i := range lines {
		if errs[i] != nil {
			msgs = append(msgs, errs[i].Error())
			continue
		}
		ok = append(ok, cands[i])
	}
	if len(ok) == 0 {
		p.refused()
		renderPair(w, http.StatusOK, pairView{Errors: msgs, Existing: p.names(), Value: r.PostForm.Get("urls")})
		return
	}
	added, err := p.st.add(ok)
	if err != nil {
		renderPair(w, http.StatusInternalServerError, pairView{Errors: []string{err.Error()}, Existing: p.names()})
		return
	}
	p.onAdded(added)
	renderPair(w, http.StatusOK, pairView{Added: added, Errors: msgs, Existing: p.names()})
}

// lanAddress returns the IPv4 address a phone on the same Wi-Fi can reach;
// the USB network of the tablet is used only when there is nothing else.
func lanAddress() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	best := ""
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipnet, ok := addr.(*net.IPNet)
			if !ok || ipnet.IP.To4() == nil {
				continue
			}
			if strings.HasPrefix(iface.Name, "wl") {
				return ipnet.IP.String()
			}
			if best == "" || strings.HasPrefix(best, "10.11.99.") {
				best = ipnet.IP.String()
			}
		}
	}
	return best
}

type pairView struct {
	Expired  bool
	Errors   []string
	Added    []string
	Existing []string
	Value    string
}

var pairPage = template.Must(template.New("pair").Parse(`<!doctype html>
<html lang="fr">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Agenda sur la reMarkable</title>
<style>
  :root { color-scheme: light dark; }
  body { font: 17px/1.45 system-ui, sans-serif; margin: 0 auto; padding: 24px 20px 48px; max-width: 34rem; }
  h1 { font-size: 1.5rem; margin: 0 0 4px; }
  p.lead { margin: 0 0 20px; opacity: .75; }
  ol { padding-left: 1.3rem; margin: 0 0 20px; }
  li { margin-bottom: 10px; }
  label { display: block; font-weight: 600; margin: 18px 0 6px; }
  textarea { width: 100%; box-sizing: border-box; font: 14px/1.4 ui-monospace, monospace; padding: 12px; border: 1.5px solid #888; border-radius: 10px; background: transparent; color: inherit; min-height: 9rem; }
  button, a.btn { display: block; width: 100%; box-sizing: border-box; text-align: center; font: inherit; font-weight: 600; padding: 14px; border-radius: 10px; border: 1.5px solid currentColor; background: transparent; color: inherit; text-decoration: none; margin-top: 14px; }
  button { background: #111; color: #fff; border-color: #111; margin-top: 20px; }
  @media (prefers-color-scheme: dark) { button { background: #f2f2f2; color: #111; border-color: #f2f2f2; } }
  .error { border: 1.5px solid #c0392b; color: #c0392b; border-radius: 10px; padding: 10px 12px; margin: 0 0 12px; word-break: break-word; }
  .ok { border: 1.5px solid #2e7d32; border-radius: 10px; padding: 10px 12px; margin: 0 0 16px; }
  .note { font-size: .85rem; opacity: .7; margin-top: 24px; }
  ul.cals { margin: 4px 0 0; padding-left: 1.2rem; }
</style>
</head>
<body>
{{if .Expired}}
  <h1>Lien expiré</h1>
  <p class="lead">Sur la tablette, ouvrez Agenda, puis Agendas et Ajouter, et scannez le nouveau code.</p>
{{else}}
  <h1>Agenda sur la reMarkable</h1>
  <p class="lead">La tablette lit vos agendas Google par leur adresse secrète iCal. Rien à saisir sur la tablette.</p>
  {{if .Added}}<div class="ok"><b>Ajouté sur la tablette :</b><ul class="cals">{{range .Added}}<li>{{.}}</li>{{end}}</ul>Vous pouvez fermer cette page, ou en ajouter d'autres ci-dessous.</div>{{end}}
  {{range .Errors}}<p class="error">{{.}}</p>{{end}}
  <ol>
    <li>Ouvrez les paramètres de Google Agenda (dans le navigateur : l'application mobile ne montre pas l'adresse).</li>
    <li>Sous <b>Paramètres de mes agendas</b>, choisissez un agenda, puis <b>Intégrer l'agenda</b>.</li>
    <li>Copiez l'<b>adresse secrète au format iCal</b> (elle finit par <code>basic.ics</code>) et collez-la ci-dessous. Une adresse par ligne, autant d'agendas que vous voulez.</li>
  </ol>
  <a class="btn" target="_blank" rel="noopener" href="https://calendar.google.com/calendar/r/settings">Ouvrir les paramètres de Google Agenda</a>
  <form method="post" autocomplete="off">
    <label for="urls">Adresses iCal</label>
    <textarea id="urls" name="urls" autocapitalize="off" autocorrect="off" spellcheck="false" placeholder="https://calendar.google.com/calendar/ical/…/private-…/basic.ics">{{.Value}}</textarea>
    <button type="submit">Ajouter à la tablette</button>
  </form>
  {{if .Existing}}<p class="note"><b>Déjà sur la tablette :</b> {{range $i, $n := .Existing}}{{if $i}}, {{end}}{{$n}}{{end}}.</p>{{end}}
  <p class="note">Lecture seule : la tablette télécharge l'agenda, elle ne peut rien y modifier. Les adresses passent une fois par votre réseau local et restent sur la tablette. Pour couper l'accès, réinitialisez l'adresse secrète dans Google Agenda. Un agenda public (jours fériés…) marche aussi avec son adresse publique iCal.</p>
{{end}}
</body>
</html>
`))

func renderPair(w http.ResponseWriter, status int, view pairView) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(status)
	_ = pairPage.Execute(w, view)
}
