package main

import (
	"html/template"
	"net/http"
)

type pairView struct {
	Server  string
	Error   string
	User    string
	Done    bool
	Expired bool
}

var pairPage = template.Must(template.New("pair").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Pair the tablet with Immich</title>
<style>
  :root { color-scheme: light dark; }
  body { font: 17px/1.45 system-ui, sans-serif; margin: 0; padding: 24px 20px 48px; max-width: 34rem; margin-inline: auto; }
  h1 { font-size: 1.5rem; margin: 0 0 4px; }
  p.lead { margin: 0 0 24px; opacity: .75; }
  ol { padding-left: 1.3rem; margin: 0 0 24px; }
  li { margin-bottom: 10px; }
  label { display: block; font-weight: 600; margin: 18px 0 6px; }
  input { width: 100%; box-sizing: border-box; font: inherit; padding: 12px; border: 1.5px solid #888; border-radius: 10px; background: transparent; color: inherit; }
  button, a.btn { display: block; width: 100%; box-sizing: border-box; text-align: center; font: inherit; font-weight: 600; padding: 14px; border-radius: 10px; border: 1.5px solid currentColor; background: transparent; color: inherit; text-decoration: none; margin-top: 14px; }
  button { background: #111; color: #fff; border-color: #111; margin-top: 24px; }
  @media (prefers-color-scheme: dark) { button { background: #f2f2f2; color: #111; border-color: #f2f2f2; } }
  .error { border: 1.5px solid #c0392b; color: #c0392b; border-radius: 10px; padding: 12px; margin: 0 0 16px; }
  .note { font-size: .85rem; opacity: .7; margin-top: 28px; }
  code { font-size: .95em; }
</style>
</head>
<body>
{{if .Expired}}
  <h1>This pairing link has expired</h1>
  <p class="lead">Scan the code shown on the tablet again.</p>
{{else if .Done}}
  <h1>Tablet paired</h1>
  <p class="lead">Connected to {{.Server}} as {{.User}}. The tablet is loading your photos, you can close this page.</p>
  <p class="note">To revoke the tablet later, delete its key under Account settings, API keys.</p>
{{else}}
  <h1>Pair the tablet</h1>
  <p class="lead">The tablet reads your library with an API key you create from your own Immich session, single sign-on included.</p>
  {{if .Error}}<p class="error">{{.Error}}</p>{{end}}
  <ol>
    <li>Open the API keys page of Immich and sign in as usual.</li>
    <li>Create a key named <code>reMarkable</code>. Read-only is enough: tick <code>asset.read</code>, <code>asset.view</code>, <code>album.read</code>, <code>person.read</code> and, to show your name, <code>user.read</code>. Copy the key.</li>
    <li>Come back to this page and paste it below.</li>
  </ol>
  <form method="post" autocomplete="off">
    <label for="server">Immich address</label>
    <input id="server" name="server" type="url" inputmode="url" placeholder="https://photos.example.com" value="{{.Server}}" required>
    <a class="btn" id="keys" target="_blank" rel="noopener" href="{{if .Server}}{{.Server}}/user-settings?isOpen=api-keys{{else}}#{{end}}">Open my API keys</a>
    <label for="key">API key</label>
    <input id="key" name="key" type="text" autocapitalize="off" autocorrect="off" spellcheck="false" required>
    <button type="submit">Pair the tablet</button>
  </form>
  <p class="note">The key travels once from this phone to the tablet over your local network, then stays on the tablet. The tablet never changes anything in Immich.</p>
  <script>
    var server = document.getElementById("server"), keys = document.getElementById("keys");
    server.addEventListener("input", function () {
      var v = server.value.trim().replace(/\/+$/, "");
      if (v && v.indexOf("://") < 0) v = "https://" + v;
      keys.href = v ? v + "/user-settings?isOpen=api-keys" : "#";
    });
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
