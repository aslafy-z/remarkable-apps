package main

import (
	"html/template"
	"net/http"
)

type pairView struct {
	BMC     string
	User    string
	Model   string
	Error   string
	Done    bool
	Expired bool
}

var pairPage = template.Must(template.New("pair").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Pair the tablet with the BMC</title>
<style>
  :root { color-scheme: light dark; }
  body { font: 17px/1.45 system-ui, sans-serif; margin: 0; padding: 24px 20px 48px; max-width: 34rem; margin-inline: auto; }
  h1 { font-size: 1.5rem; margin: 0 0 4px; }
  p.lead { margin: 0 0 24px; opacity: .75; }
  label { display: block; font-weight: 600; margin: 18px 0 6px; }
  input { width: 100%; box-sizing: border-box; font: inherit; padding: 12px; border: 1.5px solid #888; border-radius: 10px; background: transparent; color: inherit; }
  button { display: block; width: 100%; box-sizing: border-box; font: inherit; font-weight: 600; padding: 14px; border-radius: 10px; border: 1.5px solid #111; background: #111; color: #fff; margin-top: 24px; }
  @media (prefers-color-scheme: dark) { button { background: #f2f2f2; color: #111; border-color: #f2f2f2; } }
  .error { border: 1.5px solid #c0392b; color: #c0392b; border-radius: 10px; padding: 12px; margin: 0 0 16px; }
  .note { font-size: .85rem; opacity: .7; margin-top: 28px; }
</style>
</head>
<body>
{{if .Expired}}
  <h1>This pairing link has expired</h1>
  <p class="lead">Scan the code shown on the tablet again.</p>
{{else if .Done}}
  <h1>Tablet paired</h1>
  <p class="lead">Signed in to {{.BMC}} as {{.User}}{{if .Model}} ({{.Model}}){{end}}. The tablet is loading the server's state, you can close this page.</p>
{{else}}
  <h1>Pair the tablet with the BMC</h1>
  <p class="lead">The tablet signs in to the BMC's Redfish service with a BMC account. Use a dedicated account with the Operator role for a tablet that only powers and watches the server.</p>
  {{if .Error}}<p class="error">{{.Error}}</p>{{end}}
  <form method="post" autocomplete="off">
    <label for="bmc">BMC address</label>
    <input id="bmc" name="bmc" type="text" inputmode="url" placeholder="https://192.0.2.8" value="{{.BMC}}" required>
    <label for="user">User</label>
    <input id="user" name="user" type="text" autocapitalize="off" autocorrect="off" spellcheck="false" value="{{.User}}" required>
    <label for="password">Password</label>
    <input id="password" name="password" type="password" required>
    <button type="submit">Pair the tablet</button>
  </form>
  <p class="note">The password travels once from this phone to the tablet over your local network, then stays on the tablet (readable by root only). The tablet pins the BMC's certificate at this first sign-in and refuses another one later.</p>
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
