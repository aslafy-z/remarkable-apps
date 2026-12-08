package main

import "testing"

// BenchmarkDiscoverEvent measures the cost of opening "Découvrir" on the
// shipped seed: loading it once, then ranking.
func BenchmarkDiscoverEvent(b *testing.B) {
	a := newApp(paths{Data: b.TempDir(), Cache: b.TempDir()})
	for i := 0; i < b.N; i++ {
		ev := a.discoverEvent(0)
		if len(ev.Candidates) == 0 {
			b.Fatal("no candidates")
		}
	}
}
