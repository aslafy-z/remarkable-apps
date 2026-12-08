package main

import (
	"encoding/json"
	"errors"
	"os"
	"sync"
	"time"
)

// Budget is the hard daily token limit. Input and output tokens count the
// same. A generation only starts when the worst case (its input estimate
// plus its max_tokens) still fits, so the limit is never exceeded.
type Budget struct {
	path string
	now  func() time.Time
	mu   sync.Mutex
	st   budgetState
}

type budgetState struct {
	Day   string `json:"jour"`
	Used  int    `json:"utilises"`
	Limit int    `json:"limite"`
	// Cost in millionths of a dollar, for the day.
	CostMicro int `json:"cout_micro"`
	Scenes    int `json:"scenes"`
}

// About 60 new scenes a day, under 0.10 USD with Claude Haiku 5.5.
const defaultDailyLimit = 300_000

var errBudget = errors.New("daily budget spent")

func OpenBudget(path string, now func() time.Time) *Budget {
	b := &Budget{path: path, now: now}
	if raw, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(raw, &b.st)
	}
	if b.st.Limit <= 0 {
		b.st.Limit = defaultDailyLimit
	}
	return b
}

// BudgetView is what the frontend shows.
type BudgetView struct {
	Used      int `json:"utilises"`
	Limit     int `json:"limite"`
	CostMicro int `json:"cout_micro"`
	Scenes    int `json:"scenes"`
}

func (b *Budget) rollover() {
	day := b.now().Format("2006-01-02")
	if b.st.Day != day {
		b.st = budgetState{Day: day, Limit: b.st.Limit}
	}
}

func (b *Budget) View() BudgetView {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.rollover()
	return BudgetView{Used: b.st.Used, Limit: b.st.Limit, CostMicro: b.st.CostMicro, Scenes: b.st.Scenes}
}

// Reserve checks that a request of at most worst tokens fits today.
func (b *Budget) Reserve(worst int) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.rollover()
	if b.st.Used+worst > b.st.Limit {
		return errBudget
	}
	return nil
}

// Spend records what a finished (or failed) request really used.
func (b *Budget) Spend(tokens, costMicro int, scene bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.rollover()
	b.st.Used += tokens
	b.st.CostMicro += costMicro
	if scene {
		b.st.Scenes++
	}
	if raw, err := json.Marshal(b.st); err == nil {
		_ = writeAtomic(b.path, raw)
	}
}
