package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"
)

// pair runs on the PC: it signs the user in with Authorization Code and
// PKCE through the browser, then prints the token as JSON on stdout. The
// redirect is a loopback address, which is why this cannot run on the
// tablet from the phone.
func pair(hc *http.Client) error {
	if clientID == "" {
		return errors.New("no Spotify client ID: set SPOTIFY_CLIENT_ID or write it to client-id")
	}
	verifier := randomString(64)
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	state := randomString(24)

	q := url.Values{
		"client_id":             {clientID},
		"response_type":         {"code"},
		"redirect_uri":          {redirectURI},
		"code_challenge_method": {"S256"},
		"code_challenge":        {challenge},
		"state":                 {state},
		"scope":                 {strings.Join(scopes, " ")},
	}
	link := authURL + "?" + q.Encode()

	ln, err := net.Listen("tcp", "127.0.0.1:8399")
	if err != nil {
		return fmt.Errorf("listen on 127.0.0.1:8399 (the registered redirect): %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	result := make(chan error, 1)
	var tok *token
	mux := http.NewServeMux()
	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		v := r.URL.Query()
		fail := func(msg string) {
			http.Error(w, msg, http.StatusBadRequest)
			select {
			case result <- errors.New(msg):
			default:
			}
		}
		// A tab left over from an earlier attempt carries an old state:
		// refuse it without ending the wait for the current one.
		if v.Get("state") != state {
			http.Error(w, "Lien d'une tentative précédente : utilise l'onglet ouvert par cette commande.", http.StatusBadRequest)
			return
		}
		if e := v.Get("error"); e != "" {
			fail("Spotify refused: " + e)
			return
		}
		resp, err := postToken(r.Context(), hc, url.Values{
			"grant_type":    {"authorization_code"},
			"code":          {v.Get("code")},
			"redirect_uri":  {redirectURI},
			"client_id":     {clientID},
			"code_verifier": {verifier},
		})
		if err != nil {
			fail(err.Error())
			return
		}
		tok = fromResponse(resp, "")
		name := whoAmI(r.Context(), hc, tok.Access)
		fmt.Fprintf(w, "<!doctype html><meta charset=utf-8><title>Spotify</title><p style='font:20px sans-serif'>Connecté%s. Le jeton part vers la tablette, tu peux fermer cet onglet.</p>", html.EscapeString(name))
		select {
		case result <- nil:
		default:
		}
	})
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(ln)
	defer srv.Close()

	fmt.Fprintln(os.Stderr, "Opening the browser. If nothing opens, visit:")
	fmt.Fprintln(os.Stderr, link)
	_ = exec.Command("xdg-open", link).Start()

	select {
	case err := <-result:
		if err != nil {
			return err
		}
	case <-ctx.Done():
		return errors.New("no sign-in within 5 minutes")
	}
	b, err := json.Marshal(tok)
	if err != nil {
		return err
	}
	fmt.Println(string(b))
	return nil
}

// whoAmI returns " en tant que <name>" for the confirmation page, or "".
func whoAmI(ctx context.Context, hc *http.Client, access string) string {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.spotify.com/v1/me", nil)
	req.Header.Set("Authorization", "Bearer "+access)
	res, err := hc.Do(req)
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	var me struct {
		DisplayName string `json:"display_name"`
		ID          string `json:"id"`
	}
	if json.NewDecoder(res.Body).Decode(&me) != nil {
		return ""
	}
	if me.DisplayName != "" {
		return " en tant que " + me.DisplayName
	}
	if me.ID != "" {
		return " en tant que " + me.ID
	}
	return ""
}

func randomString(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)[:n]
}
