package incremental

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
)

func TestDependencies(t *testing.T) {
	fixture := func() Snapshot {
		return Snapshot{"same", map[string]Record{
			"a": {"1", []string{"west", "open", "a"}},
			"b": {"1", []string{"east", "closed", "b"}},
		}, map[string][]string{
			"east.html":   {"east", "open"},
			"west.html":   {"west", "open"},
			"detail.html": {"a"},
		}}
	}
	old, _, err := Plan(t.Context(), State{}, fixture())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name               string
		change             func(*Snapshot)
		east, west, detail bool
	}{
		{"same", func(s *Snapshot) {}, true, true, true},
		{"empty gets its first result", func(s *Snapshot) { s.Records["b"].Tags[1] = "open" }, false, true, true},
		{"new entrant", func(s *Snapshot) { s.Records["0"] = Record{"1", []string{"east", "open"}} }, false, true, true},
		{"remove", func(s *Snapshot) { delete(s.Records, "a") }, true, false, false},
		{"move", func(s *Snapshot) { s.Records["a"].Tags[0] = "east" }, false, false, false},
		{"edit or reorder", func(s *Snapshot) { s.Records["a"] = Record{"2", s.Records["a"].Tags} }, true, false, false},
		{"changed predicate", func(s *Snapshot) { s.Queries["east.html"] = []string{"north"} }, false, true, true},
		{"global change", func(s *Snapshot) { s.Global = "new" }, false, false, false},
		{"delete all", func(s *Snapshot) { clear(s.Records) }, true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := fixture()
			tc.change(&s)
			_, reuse, err := Plan(t.Context(), old, s)
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]bool{"east.html": tc.east, "west.html": tc.west, "detail.html": tc.detail}
			if !reflect.DeepEqual(reuse, want) {
				t.Errorf("got %v want %v", reuse, want)
			}
		})
	}
	old.Results["east.html"] = "disagreement"
	if _, _, err := Plan(t.Context(), old, fixture()); err == nil {
		t.Fatal("accepted disagreement")
	}
}

func TestBatchAgainstDirectScan(t *testing.T) {
	rng := rand.New(rand.NewPCG(123, 456))
	fixture := func() Snapshot {
		s := Snapshot{"global", map[string]Record{}, map[string][]string{}}
		for i := range 30 {
			if rng.IntN(4) == 0 {
				continue
			}
			s.Records[fmt.Sprint(i)] = Record{fmt.Sprint(rng.IntN(5)), []string{fmt.Sprint(rng.IntN(10)), fmt.Sprintf("type%d", rng.IntN(3))}}
		}
		for i := range 30 {
			s.Queries[fmt.Sprintf("%d.html", i)] = []string{fmt.Sprint(i / 3), fmt.Sprintf("type%d", i%3)}
		}
		return s
	}
	members := func(s Snapshot, q []string) map[string]Record {
		m := map[string]Record{}
		for id, r := range s.Records {
			if slices.Contains(r.Tags, q[0]) && slices.Contains(r.Tags, q[1]) {
				m[id] = r
			}
		}
		return m
	}
	prev, _, err := Plan(t.Context(), State{}, fixture())
	if err != nil {
		t.Fatal(err)
	}
	for i := range 100 {
		s := fixture()
		next, reuse, err := Plan(t.Context(), prev, s)
		if err != nil {
			t.Fatal(err)
		}
		for k, q := range s.Queries {
			same := reflect.DeepEqual(members(prev.Snapshot, q), members(s, q))
			if reuse[k] != same || (prev.Results[k] == next.Results[k]) != same {
				t.Fatalf("batch %d, %s: want reuse=%t", i, k, same)
			}
		}
		prev = next
	}
}
