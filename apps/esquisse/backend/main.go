package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const usage = `usage: entry <socket path>
       entry cli suggest <a|b> <session.json>   one proposal, timings on stderr
       entry cli budget
       entry cli image-bench <model> <resolution|-> <full|short> <session.json> <out.png>`

func main() {
	log.SetFlags(0)
	log.SetPrefix("[esquisse] ")
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	a := buildApp()
	if os.Args[1] == "cli" {
		if err := runCLI(a, os.Args[2:]); err != nil {
			log.Fatal(friendlyError(err))
		}
		return
	}
	if err := serve(a, os.Args[1]); err != nil {
		log.Printf("appload: %v", err)
	}
	park()
}

func buildApp() *app {
	cfg := struct {
		BudgetA float64 `json:"budgetA"`
		BudgetB float64 `json:"budgetB"`
	}{defaultBudgetA, defaultBudgetB}
	conf := envOr("ESQUISSE_CONFIG_DIR", configDir)
	if data, err := os.ReadFile(filepath.Join(conf, "config.json")); err == nil {
		if err := json.Unmarshal(data, &cfg); err != nil {
			log.Printf("config.json: %v", err)
		}
	}
	st := newStore(envOr("ESQUISSE_DATA_DIR", dataDir), envOr("ESQUISSE_EXPORT_DIR", exportDir))
	return newApp(st,
		newBudget(filepath.Join(conf, "budget.json"), cfg.BudgetA, cfg.BudgetB),
		newClaudeEngine(envOr("ESQUISSE_ANTHROPIC_KEY", anthropicKeyPath)),
		newImageEngine(envOr("ESQUISSE_OPENROUTER_KEY", openrouterKeyPath)))
}

// park keeps the process alive once it has nothing left to do: AppLoad
// crashes xochitl when a backend exits, so the backend lives until the
// next UI restart.
func park() {
	for {
		time.Sleep(time.Hour)
	}
}

func serve(a *app, socketPath string) error {
	c, err := dial(socketPath)
	if err != nil {
		return err
	}
	defer c.close()
	a.emit = func(v any) error {
		body, err := json.Marshal(v)
		if err != nil {
			return err
		}
		return c.send(msgApp, body)
	}
	err = receive(c, func(typ int32, body []byte) {
		safe("message", func() {
			switch typ {
			case msgNewCoordinator:
				a.send(map[string]any{"ev": "ready"})
			case msgLostCoordinator:
				a.mu.Lock()
				defer a.mu.Unlock()
				a.cancelLocked()
				a.saveNow()
			case msgApp:
				a.handle(body)
			}
		})
	})
	log.Printf("appload socket: %v; no longer reading", err)
	return nil
}

// runCLI runs one proposal on a saved session, from a shell on the tablet,
// and prints when the first element and the whole answer arrived.
func runCLI(a *app, args []string) error {
	switch {
	case len(args) == 6 && args[0] == "image-bench":
		return imageBench(a, args[1:])
	case len(args) == 1 && args[0] == "budget":
		v := a.budget.view()
		fmt.Printf("A: $%.4f of $%.2f (%d requests)\nB: $%.4f of $%.2f (%d requests)\n",
			v.SpentA, v.LimitA, v.CountA, v.SpentB, v.LimitB, v.CountB)
		return nil
	case len(args) == 3 && args[0] == "suggest":
		data, err := os.ReadFile(args[2])
		if err != nil {
			return err
		}
		var ss Session
		if err := json.Unmarshal(data, &ss); err != nil {
			return err
		}
		ss.ID = "cli-" + newID(time.Now())
		a.ss = &ss
		a.store = newStore(os.TempDir()+"/esquisse-cli", os.TempDir()+"/esquisse-cli/exports")
		// /tmp is a RAM disk far below the /home free-space floor, and these
		// files are thrown away.
		a.store.minFreeFS = 0
		done := make(chan map[string]any, 1)
		start := time.Now()
		var lines []string
		a.emit = func(v any) error {
			m, _ := v.(map[string]any)
			switch m["ev"] {
			case "add":
				for _, it := range m["items"].([]item) {
					if it.Kind == "e" && !it.Acc {
						fmt.Fprintf(os.Stderr, "+%5d ms element %s\n", time.Since(start).Milliseconds(), it.Key)
					}
				}
			case "done", "error":
				done <- m
			}
			return nil
		}
		a.mu.Lock()
		a.suggest(1, args[1])
		a.mu.Unlock()
		m := <-done
		a.mu.Lock()
		if a.ss.Pending != nil {
			fmt.Printf("subject: %s\n", a.ss.Pending.Subject)
			for _, e := range a.ss.Pending.Elements {
				lines = append(lines, e.Src)
			}
			if a.ss.Pending.Image != "" {
				lines = append(lines, "image "+a.store.file(a.ss.ID, a.ss.Pending.Image))
			}
		}
		a.mu.Unlock()
		fmt.Println(strings.Join(lines, "\n"))
		out, _ := json.Marshal(m)
		fmt.Println(string(out))
		if m["ev"] == "error" {
			return fmt.Errorf("%v", m["message"])
		}
		return nil
	}
	return fmt.Errorf("%s", usage)
}

// shortImagePrompt is the minimal prompt measured against imagePrompt.
const shortImagePrompt = "Complete this sketch as minimal black line art on white. Keep its lines."

// imageBench times one image request on a saved session with a given
// model, resolution and prompt, charges it to budget B, and writes the raw
// answer to out for a look at its quality.
func imageBench(a *app, args []string) error {
	model, res, prompt, file, out := args[0], args[1], args[2], args[3], args[4]
	if res == "-" {
		res = ""
	}
	opt := imageOptions{Model: model, Resolution: res, Prompt: imagePrompt}
	switch {
	case prompt == "short":
		opt.Prompt = shortImagePrompt
	case strings.HasPrefix(prompt, "subject="):
		opt.Prompt = subjectPrompt(strings.TrimPrefix(prompt, "subject="))
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	var ss Session
	if err := json.Unmarshal(data, &ss); err != nil {
		return err
	}
	if err := a.budget.check(engineImage); err != nil {
		return err
	}
	st := newStore(os.TempDir()+"/esquisse-cli", os.TempDir()+"/esquisse-cli/exports")
	ref := st.referenceImage(&ss, 936)
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	start := time.Now()
	img, cost, err := a.images.run(ctx, ref, opt)
	ms := time.Since(start).Milliseconds()
	a.budget.add(engineImage, cost)
	if err != nil {
		fmt.Printf("%s res=%s prompt=%s error after %d ms: %v\n", model, res, prompt, ms, err)
		return nil
	}
	var buf bytes.Buffer
	png.Encode(&buf, img)
	if err := os.WriteFile(out, buf.Bytes(), 0o644); err != nil {
		return err
	}
	b := img.Bounds()
	fmt.Printf("%s res=%s prompt=%s %d ms $%.4f %dx%d\n", model, res, prompt, ms, cost, b.Dx(), b.Dy())
	return nil
}
