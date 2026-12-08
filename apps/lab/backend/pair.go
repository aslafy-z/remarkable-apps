package main

import (
	"html/template"
	"net/http"
)

type pairView struct {
	Expired     bool
	Error       string
	Done        string
	Focus       string
	NtfyURL     string
	NtfyUser    string
	NtfyTopics  string
	NtfyPaired  bool
	GoAlertURL  string
	GoAlertDone bool
	Query       string
}

var pairPage = template.Must(template.New("pair").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Lab on the tablet: pairing</title>
<style>
  :root { color-scheme: light dark; }
  body { font: 17px/1.45 system-ui, sans-serif; margin: 0; padding: 24px 20px 48px; max-width: 36rem; margin-inline: auto; }
  h1 { font-size: 1.5rem; margin: 0 0 4px; }
  h2 { font-size: 1.2rem; margin: 32px 0 6px; padding-top: 18px; border-top: 2px solid currentColor; }
  p.lead { margin: 0 0 12px; opacity: .75; }
  ol { padding-left: 1.3rem; margin: 0 0 12px; }
  li { margin-bottom: 8px; }
  label { display: block; font-weight: 600; margin: 14px 0 6px; }
  input, textarea { width: 100%; box-sizing: border-box; font: inherit; padding: 12px; border: 1.5px solid #888; border-radius: 10px; background: transparent; color: inherit; }
  textarea { font: 12px/1.35 ui-monospace, monospace; height: 9rem; }
  button, a.btn { display: block; width: 100%; box-sizing: border-box; text-align: center; font: inherit; font-weight: 600; padding: 13px; border-radius: 10px; border: 1.5px solid currentColor; background: transparent; color: inherit; text-decoration: none; margin-top: 12px; }
  button.go { background: #111; color: #fff; border-color: #111; margin-top: 18px; }
  @media (prefers-color-scheme: dark) { button.go { background: #f2f2f2; color: #111; border-color: #f2f2f2; } }
  .error { border: 1.5px solid #c0392b; color: #c0392b; border-radius: 10px; padding: 12px; margin: 12px 0; }
  .done { border: 1.5px solid #2e7d32; color: #2e7d32; border-radius: 10px; padding: 12px; margin: 12px 0; }
  .state { font-size: .9rem; opacity: .8; }
  .note { font-size: .85rem; opacity: .7; margin-top: 28px; }
  code { font-size: .95em; }
</style>
</head>
<body>
{{if .Expired}}
  <h1>This pairing link has expired</h1>
  <p class="lead">Open Setup on the tablet and scan the code again.</p>
{{else}}
  <h1>Pair the Lab app</h1>
  <p class="lead">The tablet reads the lab with tokens you create here, from your own sessions (Keycloak included). Each service is saved on its own; come back to this page for the other one.</p>
  {{if .Error}}<p class="error">{{.Error}}</p>{{end}}
  {{if .Done}}<p class="done">{{.Done}}</p>{{end}}

  <h2 id="ntfy">ntfy: notification inbox</h2>
  <p class="state">{{if .NtfyPaired}}Paired as <b>{{.NtfyUser}}</b>, topics {{.NtfyTopics}}. Send the form again to change the topics or the token.{{else}}Not paired.{{end}}</p>
  <ol>
    <li>Open ntfy and sign in.</li>
    <li>Account, <b>Access tokens</b>, <b>Create access token</b> (label <code>reMarkable</code>), copy it.</li>
    <li>Paste it below. Leave the topics empty to follow the ones your account subscribes to.</li>
  </ol>
  <form method="post" action="#ntfy" autocomplete="off">
    <input type="hidden" name="source" value="ntfy">
    <label for="nurl">ntfy address</label>
    <input id="nurl" name="url" type="url" inputmode="url" value="{{.NtfyURL}}" required>
    <a class="btn" target="_blank" rel="noopener" href="{{.NtfyURL}}/account">Open my ntfy account</a>
    <label for="ntoken">Access token{{if .NtfyPaired}} (empty keeps the current one){{end}}</label>
    <input id="ntoken" name="token" type="text" autocapitalize="off" autocorrect="off" spellcheck="false" placeholder="tk_…" {{if not .NtfyPaired}}required{{end}}>
    <label for="ntopics">Topics, separated by commas</label>
    <input id="ntopics" name="topics" type="text" autocapitalize="off" autocorrect="off" spellcheck="false" value="{{.NtfyTopics}}" placeholder="oncall-alice, alerts">
    <button class="go" type="submit">Save ntfy</button>
  </form>

  <h2 id="goalert">GoAlert: on-call and alerts</h2>
  <p class="state">{{if .GoAlertDone}}Paired. Send the form again to replace the key.{{else}}Not paired.{{end}}</p>
  <ol>
    <li>Open GoAlert, <b>Admin</b>, <b>API Keys</b>, <b>Create API key</b>.</li>
    <li>Name <code>reMarkable</code>, role <b>User</b>, an expiry date, and as query the text below (Copy).</li>
    <li>Copy the token GoAlert shows once, paste it below.</li>
  </ol>
  <label for="query">Query of the key (lists alerts and schedules, acknowledges and closes alerts)</label>
  <textarea id="query" readonly>{{.Query}}</textarea>
  <button type="button" id="copy">Copy the query</button>
  <form method="post" action="#goalert" autocomplete="off">
    <input type="hidden" name="source" value="goalert">
    <label for="gurl">GoAlert address</label>
    <input id="gurl" name="url" type="url" inputmode="url" value="{{.GoAlertURL}}" required>
    <a class="btn" target="_blank" rel="noopener" href="{{.GoAlertURL}}/admin/api-keys">Open GoAlert API keys</a>
    <label for="gkey">API key token</label>
    <input id="gkey" name="key" type="text" autocapitalize="off" autocorrect="off" spellcheck="false" required>
    <button class="go" type="submit">Save GoAlert</button>
  </form>

  <p class="note">Nothing to do for the status page (public) and for ArgoCD and the service list: the tablet reads them with the kubeconfig the Kube app installed. Tokens travel once from this phone to the tablet over your local network and stay on the tablet; revoke them in ntfy and GoAlert to cut access.</p>
  <script>
    document.getElementById("copy").addEventListener("click", function () {
      var q = document.getElementById("query");
      q.select();
      var done = function () { document.getElementById("copy").textContent = "Copied"; };
      if (navigator.clipboard && window.isSecureContext) navigator.clipboard.writeText(q.value).then(done);
      else { document.execCommand("copy"); done(); }
    });
    {{if .Focus}}location.hash = {{.Focus}};{{end}}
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
