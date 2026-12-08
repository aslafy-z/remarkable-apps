package main

import (
	"encoding/json"
	"errors"
	"os"
	"sync"
	"time"
)

// Daily spending caps, in US dollars: A covers both Claude engines (Sonnet
// at about $0.0065 a drawing, so about 150 a day; Haiku about 25 times
// less), B the image engine (about 12 images). config.json can change
// them ({"budgetA": 1, "budgetB": 0.5}).
const (
	defaultBudgetA = 1.00
	defaultBudgetB = 0.50
	// A request is refused unless this much is left: the worst case of one
	// request (max output tokens, one image).
	reserveHaiku  = 0.003
	reserveSonnet = 0.035
	reserveB      = 0.06
)

var errBudget = errors.New("daily budget reached")

// budget tracks today's spending per engine in budget.json. The day is the
// tablet's local date.
type budget struct {
	path   string
	limitA float64
	limitB float64
	now    func() time.Time

	mu    sync.Mutex
	state budgetState
}

type budgetState struct {
	Day    string  `json:"day"`
	SpentA float64 `json:"spentA"`
	SpentB float64 `json:"spentB"`
	CountA int     `json:"countA"`
	CountB int     `json:"countB"`
}

// BudgetView is what the frontend shows.
type BudgetView struct {
	SpentA float64 `json:"spentA"`
	LimitA float64 `json:"limitA"`
	CountA int     `json:"countA"`
	SpentB float64 `json:"spentB"`
	LimitB float64 `json:"limitB"`
	CountB int     `json:"countB"`
}

func newBudget(path string, limitA, limitB float64) *budget {
	b := &budget{path: path, limitA: limitA, limitB: limitB, now: time.Now}
	if data, err := os.ReadFile(path); err == nil {
		json.Unmarshal(data, &b.state)
	}
	return b
}

func (b *budget) rollover() {
	day := b.now().Format("2006-01-02")
	if b.state.Day != day {
		b.state = budgetState{Day: day}
	}
}

// check refuses a request on an engine whose budget cannot cover one more
// worst-case request.
func (b *budget) check(engine string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.rollover()
	if engine == engineImage {
		if b.state.SpentB+reserveB > b.limitB {
			return errBudget
		}
		return nil
	}
	reserve := reserveHaiku
	if engine == engineSonnet {
		reserve = reserveSonnet
	}
	if b.state.SpentA+reserve > b.limitA {
		return errBudget
	}
	return nil
}

// add records the cost of a finished (or cancelled) request. It starts
// from the file, which the command-line mode may have changed meanwhile.
func (b *budget) add(engine string, usd float64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if data, err := os.ReadFile(b.path); err == nil {
		var disk budgetState
		if json.Unmarshal(data, &disk) == nil {
			b.state = disk
		}
	}
	b.rollover()
	if engine == engineImage {
		b.state.SpentB += usd
		b.state.CountB++
	} else {
		b.state.SpentA += usd
		b.state.CountA++
	}
	if data, err := json.Marshal(b.state); err == nil {
		writeFile(b.path, data)
	}
}

func (b *budget) view() BudgetView {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.rollover()
	return BudgetView{
		SpentA: b.state.SpentA, LimitA: b.limitA, CountA: b.state.CountA,
		SpentB: b.state.SpentB, LimitB: b.limitB, CountB: b.state.CountB,
	}
}
