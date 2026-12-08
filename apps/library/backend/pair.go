package main

import (
	"html/template"
	"net/http"
)

type pairView struct {
	Presets []Preset
	Paired  []Catalog
	Pick    string
	URL     string
	User    string
	Error   string
	Done    bool
	Expired bool
	Name    string
	Nonce   string
}

func (v pairView) PairedName(id string) bool {
	for _, c := range v.Paired {
		if c.ID == id {
			return true
		}
	}
	return false
}

var pairPage = template.Must(template.New("pair").Funcs(template.FuncMap{"catalogID": catalogID}).Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Connect the tablet</title>
<style>
  :root { color-scheme: light dark; }
  body { font: 17px/1.45 system-ui, sans-serif; margin: 0; padding: 24px 20px 48px; max-width: 34rem; margin-inline: auto; }
  h1 { font-size: 1.5rem; margin: 0 0 4px; }
  p.lead { margin: 0 0 20px; opacity: .75; }
  fieldset { border: 0; padding: 0; margin: 0 0 8px; }
  .choice { display: flex; gap: 12px; align-items: flex-start; border: 1.5px solid #888; border-radius: 10px; padding: 12px; margin-bottom: 10px; }
  .choice input { margin-top: 5px; width: auto; }
  .choice small { display: block; opacity: .75; }
  .choice .done { font-weight: 600; }
  label.field { display: block; font-weight: 600; margin: 18px 0 6px; }
  input[type=text], input[type=password], input[type=url], input[type=email] { width: 100%; box-sizing: border-box; font: inherit; padding: 12px; border: 1.5px solid #888; border-radius: 10px; background: transparent; color: inherit; }
  .help { border-left: 3px solid currentColor; padding: 4px 0 4px 12px; margin: 14px 0; }
  .help a { font-weight: 600; }
  button, a.btn { display: block; width: 100%; box-sizing: border-box; text-align: center; font: inherit; font-weight: 600; padding: 14px; border-radius: 10px; border: 1.5px solid currentColor; background: transparent; color: inherit; text-decoration: none; margin-top: 14px; }
  button { background: #111; color: #fff; border-color: #111; margin-top: 24px; }
  @media (prefers-color-scheme: dark) { button { background: #f2f2f2; color: #111; border-color: #f2f2f2; } }
  .error { border: 1.5px solid #c0392b; color: #c0392b; border-radius: 10px; padding: 12px; margin: 0 0 16px; }
  .note { font-size: .85rem; opacity: .7; margin-top: 28px; }
  [hidden] { display: none !important; }
</style>
</head>
<body>
{{if .Expired}}
  <h1>This link has expired</h1>
  <p class="lead">Scan the code shown on the tablet again.</p>
{{else if .Done}}
  <h1>{{.Name}} added</h1>
  <p class="lead">The tablet reads {{.Name}} as {{.User}}. Its library opens by itself.</p>
  <p class="note">To revoke the tablet later, delete its OPDS login on the server.</p>
{{else}}
  <h1>Connect the tablet</h1>
  <p class="lead">The tablet reads your books over OPDS with a login made for it. You type it here, never on the tablet.</p>
  {{if .Error}}<p class="error">{{.Error}}</p>{{end}}
  <form method="post" autocomplete="off">
    <fieldset>
    {{$pick := .Pick}}{{$v := .}}
    {{range $i, $p := .Presets}}
      <label class="choice">
        <input type="radio" name="preset" value="{{$p.ID}}" data-user="{{$p.UserLabel}}" data-pass="{{$p.PassLabel}}" data-help="{{$p.Help}}" data-link="{{$p.HelpURL}}" {{if or (eq $pick $p.ID) (and (eq $pick "") (eq $i 0))}}checked{{end}}>
        <span><b>{{$p.Name}}</b>{{if $v.PairedName (catalogID $p.URL)}} <span class="done">· added</span>{{end}}<small>{{$p.URL}}</small></span>
      </label>
    {{end}}
    </fieldset>
    <div class="help"><span id="help"></span> <a id="link" target="_blank" rel="noopener" href="#">Open that page</a></div>
    <label class="field" for="user" id="userLabel">User name</label>
    <input id="user" name="user" type="text" autocapitalize="off" autocorrect="off" spellcheck="false" value="{{.User}}">
    <label class="field" for="password" id="passLabel">Password</label>
    <input id="password" name="password" type="password" autocomplete="off">
    <button type="submit">Add to the tablet</button>
  </form>
  <p class="note">The login travels once from this phone to the tablet over your local network, then stays on the tablet. It only opens the OPDS catalog.</p>
  <script>
    function sync() {
      var r = document.querySelector("input[name=preset]:checked");
      if (!r) return;
      document.getElementById("userLabel").textContent = r.dataset.user;
      document.getElementById("passLabel").textContent = r.dataset.pass;
      document.getElementById("help").textContent = r.dataset.help;
      var link = document.getElementById("link");
      link.hidden = !r.dataset.link;
      link.href = r.dataset.link || "#";
    }
    document.querySelectorAll("input[name=preset]").forEach(function (r) { r.addEventListener("change", sync); });
    sync();
  </script>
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
