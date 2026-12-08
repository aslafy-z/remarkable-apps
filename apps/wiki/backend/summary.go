package main

// "Résumé": a short French summary of the article on screen, asked of
// Claude Haiku on an explicit tap. Summaries are kept on disk by article,
// so one made while online stays readable offline. A daily token budget
// bounds the cost; without a key or a network the reader is unchanged and
// only this action explains why it cannot run.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"golang.org/x/net/html"
)

const (
	summaryModel = "claude-haiku-5-5"
	// Covers the model's thinking and the answer.
	summaryMaxTokens = 2000
	// Characters of article text sent: the lead and the first sections,
	// which is what a five-line summary draws on.
	summaryInputChars = 12000
	// Input plus output tokens allowed per calendar day.
	dailyTokenBudget = 60000
	// Disk budget of the summary cache, oldest files dropped first.
	summaryCacheBytes = 10 << 20
	summaryTimeout    = 60 * time.Second
	// Free space /home keeps after any write of the app.
	minFreeBytes = 1500 * 1000 * 1000
	anthropicKey = "/home/root/.config/croquis/anthropic-key"
)

const summarySystem = `Tu résumes un article d'encyclopédie ou de guide pour une personne qui le lit hors ligne sur une liseuse.
Réponds en français, en texte brut, sans Markdown ni titre.
D'abord un résumé de cinq lignes au plus.
Puis une ligne « Points clés : » suivie de trois à cinq puces courtes commençant par « • » (dates, chiffres, noms, lieux).
N'ajoute rien qui ne figure pas dans l'article.`

var errNoSpace = errors.New("espace disque insuffisant")

// freeBytes returns the space available to the app on the file system
// holding dir.
func freeBytes(dir string) (int64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return int64(st.Bavail) * int64(st.Bsize), nil
}

// ensureRoom refuses a write of size bytes in dir when it would leave
// less than minFreeBytes on its file system.
func ensureRoom(dir string, size int64) error {
	os.MkdirAll(dir, 0o755)
	free, err := freeBytes(dir)
	if err != nil {
		return err
	}
	if free-size < minFreeBytes {
		return errNoSpace
	}
	return nil
}

type summaryEvent struct {
	Ev    string `json:"ev"`
	Req   int    `json:"req"`
	Book  string `json:"zim"`
	Path  string `json:"path"`
	Title string `json:"title,omitempty"`
	Text  string `json:"text,omitempty"`
	// Unix seconds of the summary.
	At    int64  `json:"at,omitempty"`
	Model string `json:"model,omitempty"`
	// The summary was made earlier and read from disk.
	Cached bool `json:"cached,omitempty"`
	// Tokens left today.
	Left int `json:"left"`
	// Why there is no summary.
	Error string `json:"error,omitempty"`
}

type storedSummary struct {
	Title string `json:"title"`
	Text  string `json:"text"`
	At    int64  `json:"at"`
	Model string `json:"model"`
}

type tokenDay struct {
	Day    string `json:"day"`
	Tokens int    `json:"tokens"`
}

type summarizer struct {
	keyFile  string
	cacheDir string
	// Day's token use, a JSON file.
	usagePath string
	// Overrides the API address, for tests.
	baseURL string
	now     func() time.Time

	mu sync.Mutex
}

func newSummarizer(cacheDir, stateDir string) *summarizer {
	return &summarizer{
		keyFile:   envOr("WIKI_ANTHROPIC_KEY_FILE", anthropicKey),
		cacheDir:  filepath.Join(cacheDir, "summaries"),
		usagePath: filepath.Join(stateDir, "summary-tokens.json"),
		baseURL:   os.Getenv("WIKI_ANTHROPIC_URL"),
		now:       time.Now,
	}
}

func (s *summarizer) cachePath(bookID, key string) string {
	sum := sha256.Sum256([]byte(bookID + "\x00" + key))
	return filepath.Join(s.cacheDir, hex.EncodeToString(sum[:12])+".json")
}

func (s *summarizer) cached(bookID, key string) (storedSummary, bool) {
	var st storedSummary
	data, err := os.ReadFile(s.cachePath(bookID, key))
	if err != nil || json.Unmarshal(data, &st) != nil || st.Text == "" {
		return st, false
	}
	return st, true
}

// usedToday returns the tokens spent today.
func (s *summarizer) usedToday() int {
	var d tokenDay
	data, err := os.ReadFile(s.usagePath)
	if err != nil || json.Unmarshal(data, &d) != nil || d.Day != s.now().Format("2006-01-02") {
		return 0
	}
	return d.Tokens
}

func (s *summarizer) addTokens(n int) {
	d := tokenDay{Day: s.now().Format("2006-01-02"), Tokens: s.usedToday() + n}
	data, _ := json.Marshal(d)
	os.MkdirAll(filepath.Dir(s.usagePath), 0o755)
	writeFileAtomic(s.usagePath, data)
}

// store saves a summary and trims the cache to its byte budget.
func (s *summarizer) store(bookID, key string, st storedSummary) error {
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	if err := ensureRoom(s.cacheDir, int64(len(data))); err != nil {
		return err
	}
	if err := writeFileAtomic(s.cachePath(bookID, key), data); err != nil {
		return err
	}
	pruneDir(s.cacheDir, summaryCacheBytes)
	return nil
}

// pruneDir deletes the oldest files of dir until it holds at most
// maxBytes. The newest file is always kept.
func pruneDir(dir string, maxBytes int64) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type file struct {
		path string
		size int64
		mod  time.Time
	}
	var files []file
	var total int64
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		files = append(files, file{filepath.Join(dir, e.Name()), info.Size(), info.ModTime()})
		total += info.Size()
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.After(files[j].mod) })
	for i := len(files) - 1; i > 0 && total > maxBytes; i-- {
		if os.Remove(files[i].path) == nil {
			total -= files[i].size
		}
	}
}

// articleText returns the plain text of an article for the model: title,
// then headings, paragraphs, list items and table rows, cut at a word
// boundary after summaryInputChars.
func articleText(title string, blocks []block) string {
	var b strings.Builder
	b.WriteString(title)
	b.WriteString("\n\n")
	for _, bl := range blocks {
		if bl.Kind == kindImage || bl.Kind == kindCode {
			continue
		}
		text := strings.TrimSpace(plainText(bl.Text))
		if text == "" {
			continue
		}
		if bl.Kind == kindHeading {
			b.WriteString("\n## ")
		}
		b.WriteString(text)
		b.WriteString("\n")
		if b.Len() >= summaryInputChars {
			break
		}
	}
	out := b.String()
	if len(out) > summaryInputChars {
		out = out[:splitPoint(out, summaryInputChars)]
	}
	return strings.TrimSpace(out)
}

// online reports whether the API host can be reached, quickly, so that a
// tablet without network answers at once instead of after the timeout.
// With a proxy configured the proxy decides.
func online(ctx context.Context, apiURL string) bool {
	u, err := url.Parse(apiURL)
	if err != nil {
		return false
	}
	if p, _ := http.ProxyFromEnvironment(&http.Request{URL: u}); p != nil {
		return true
	}
	host := u.Host
	if u.Port() == "" {
		host = net.JoinHostPort(u.Hostname(), "443")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", host)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

// summarize answers a "summary" request: the stored summary when there is
// one, else a new one when a key, the network and today's budget allow.
func (a *app) summarize(ctx context.Context, r request) error {
	s := a.summaries
	s.mu.Lock()
	defer s.mu.Unlock()
	ev := summaryEvent{Ev: "summary", Req: r.Req, Book: r.Book, Path: r.Path}
	reply := func(msg string) error {
		ev.Error = msg
		ev.Left = max(0, dailyTokenBudget-s.usedToday())
		return a.emit(ev)
	}
	if st, ok := s.cached(r.Book, r.Path); ok {
		ev.Title, ev.Text, ev.At, ev.Model, ev.Cached = st.Title, st.Text, st.At, st.Model, true
		return reply("")
	}

	keyData, err := os.ReadFile(s.keyFile)
	key := strings.TrimSpace(string(keyData))
	if err != nil || key == "" {
		return reply("Pas de clé Anthropic sur la tablette : le résumé n'est pas disponible. La lecture n'en dépend pas.")
	}
	if used := s.usedToday(); used >= dailyTokenBudget {
		return reply(fmt.Sprintf("Budget du jour atteint (%d jetons). Les résumés déjà faits restent lisibles ; d'autres seront possibles demain.", used))
	}
	if err := ensureRoom(s.cacheDir, 64<<10); err != nil {
		return reply("Espace insuffisant sur la tablette (moins de 1,5 Go libre) : le résumé ne peut pas être enregistré.")
	}

	z, err := a.lib.open(r.Book)
	if err != nil {
		return err
	}
	ns, p, ok := splitKey(r.Path)
	if !ok {
		return errNotFound
	}
	d, err := z.findPath(ns, p)
	if err == nil {
		d, err = z.resolve(d)
	}
	if err != nil {
		return err
	}
	data, mime, err := z.content(d)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(mime, "text/html") {
		return reply("Ce contenu ne se résume pas.")
	}
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return err
	}
	title := d.title()
	blocks, _ := articleToBlocks(doc, linkResolver{newScheme: z.newNamespaces(), ns: d.Namespace, path: d.Path}, title)
	text := articleText(title, blocks)

	apiURL := s.baseURL
	if apiURL == "" {
		apiURL = "https://api.anthropic.com"
	}
	if !online(ctx, apiURL) {
		return reply("Hors ligne : le résumé demande une connexion. Ceux déjà faits restent lisibles.")
	}

	opts := []option.RequestOption{
		option.WithAPIKey(key),
		option.WithMaxRetries(1),
		option.WithRequestTimeout(summaryTimeout),
	}
	if s.baseURL != "" {
		opts = append(opts, option.WithBaseURL(s.baseURL))
	}
	client := anthropic.NewClient(opts...)
	resp, err := client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:        summaryModel,
		MaxTokens:    summaryMaxTokens,
		System:       []anthropic.TextBlockParam{{Text: summarySystem}},
		OutputConfig: anthropic.OutputConfigParam{Effort: anthropic.OutputConfigEffortLow},
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock(text)),
		},
	})
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var apiErr *anthropic.Error
		if errors.As(err, &apiErr) {
			switch apiErr.StatusCode {
			case 401, 403:
				return reply("La clé Anthropic de la tablette est refusée.")
			case 429:
				return reply("Le service limite les demandes : réessayez dans un moment.")
			}
			return reply(fmt.Sprintf("Le service de résumé a répondu %d.", apiErr.StatusCode))
		}
		return reply("Hors ligne : le résumé demande une connexion. Ceux déjà faits restent lisibles.")
	}
	s.addTokens(int(resp.Usage.InputTokens + resp.Usage.OutputTokens))
	if resp.StopReason == anthropic.StopReasonRefusal {
		return reply("Le service a refusé de résumer cet article.")
	}
	var out strings.Builder
	for _, b := range resp.Content {
		if t, ok := b.AsAny().(anthropic.TextBlock); ok {
			out.WriteString(t.Text)
		}
	}
	summary := strings.TrimSpace(out.String())
	if summary == "" {
		return reply("Le service n'a pas renvoyé de résumé.")
	}
	st := storedSummary{Title: title, Text: summary, At: s.now().Unix(), Model: summaryModel}
	// A summary that cannot be saved is still shown, once.
	s.store(r.Book, r.Path, st)
	ev.Title, ev.Text, ev.At, ev.Model = st.Title, st.Text, st.At, st.Model
	return reply("")
}
