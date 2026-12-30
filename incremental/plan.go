// Package incremental tests explicit query dependencies for complete HTML
// families. It does not infer dependencies from arbitrary templates.
package incremental

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"

	g "github.com/jpg/goardex"
	"github.com/jpg/goardex/goarbell"
)

// Revision must include everything observable about the record, including
// ordering fields and inputs used indirectly via joins or translations.
type Record struct {
	Revision string   `json:"revision"`
	Tags     []string `json:"tags"`
}

type Snapshot struct {
	Global  string            `json:"global"`
	Records map[string]Record `json:"records"`
	// Each primary target requires ALL its tags. One dependency covers
	// the whole ordered list, count, page-one alias and every pager.
	Queries map[string][]string `json:"queries"`
}

type State struct {
	Snapshot Snapshot          `json:"snapshot"`
	Results  map[string]string `json:"results"`
}

var tag = g.Keyword("tag")

func valid(tags []string) bool {
	return len(tags) > 0 && !slices.Contains(tags, "")
}

func expression(tags []string) g.Filter {
	filters := make([]g.Filter, len(tags))
	for i, t := range tags {
		filters[i] = tag.In(t)
	}
	return g.And(filters...)
}

// IDs in an index are local to this build. Hash stable identities, never
// bitmap positions. A new record may renumber every document.
func forward(ctx context.Context, now Snapshot) (map[string]string, error) {
	b, err := g.NewBuilder(tag)
	if err != nil {
		return nil, err
	}
	ids := slices.Sorted(maps.Keys(now.Records))
	rows := make([][32]byte, len(ids))
	for i, id := range ids {
		r := now.Records[id]
		if id == "" || r.Revision == "" || !valid(r.Tags) {
			return nil, fmt.Errorf("invalid record %q", id)
		}
		if err := b.Add(tag.Value(r.Tags...)); err != nil {
			return nil, err
		}
		raw, err := json.Marshal([]any{id, r})
		if err != nil {
			return nil, err
		}
		rows[i] = sha256.Sum256(raw)
	}
	var data bytes.Buffer
	if _, err := b.WriteTo(&data); err != nil {
		return nil, err
	}
	idx, err := g.Open(data.Bytes())
	if err != nil {
		return nil, err
	}
	search := idx.NewSearcher()
	results := make(map[string]string, len(now.Queries))
	for key, tags := range now.Queries {
		if !valid(tags) || !fs.ValidPath(key) || !strings.HasSuffix(key, ".html") || strings.Contains(key, "\\") {
			return nil, fmt.Errorf("invalid query %q", key)
		}
		hits, err := search.Matches(ctx, nil, g.Query{}, expression(tags))
		if err != nil {
			return nil, err
		}
		h := sha256.New()
		for n := range hits.All() {
			if _, err := h.Write(rows[n][:]); err != nil {
				return nil, err
			}
		}
		results[key] = hex.EncodeToString(h.Sum(nil))
	}
	return results, nil
}

// Plan deliberately pays for the forward oracle on EVERY build. Goarbell
// predicts invalidations without enumerating each query's results. Goardex
// checks this prediction before we permit reuse. Both trust the site adapter.
func Plan(ctx context.Context, old State, now Snapshot) (State, map[string]bool, error) {
	if now.Global == "" || now.Queries == nil || now.Records == nil {
		return State{}, nil, fmt.Errorf("incomplete snapshot")
	}
	results, err := forward(ctx, now)
	if err != nil {
		return State{}, nil, err
	}
	state := State{now, results}
	reuse := make(map[string]bool, len(now.Queries))
	b, err := goarbell.NewBuilder(tag)
	if err != nil {
		return State{}, nil, err
	}
	for key, tags := range now.Queries {
		reuse[key] = false
		if old.Snapshot.Global != now.Global || !slices.Equal(old.Snapshot.Queries[key], tags) || old.Results[key] == "" {
			continue
		}
		// Register even if this query has always returned zero records.
		if err := b.Set(key, expression(tags)); err != nil {
			return State{}, nil, err
		}
		reuse[key] = true
	}
	idx := b.Index()
	invalidate := func(r Record) error {
		hits, err := idx.Match(nil, tag.Value(r.Tags...))
		if err != nil {
			return err
		}
		for n := range hits.All() {
			key, err := idx.Key(n)
			if err != nil {
				return err
			}
			reuse[key] = false
		}
		return nil
	}
	for id, before := range old.Snapshot.Records {
		after, ok := now.Records[id]
		if ok && before.Revision == after.Revision && slices.Equal(before.Tags, after.Tags) {
			continue
		}
		if err := invalidate(before); err != nil {
			return State{}, nil, err
		}
		if ok {
			if err := invalidate(after); err != nil {
				return State{}, nil, err
			}
		}
	}
	for id, after := range now.Records {
		if _, ok := old.Snapshot.Records[id]; !ok {
			if err := invalidate(after); err != nil {
				return State{}, nil, err
			}
		}
	}
	for key, keep := range reuse {
		if keep && results[key] != old.Results[key] {
			return State{}, nil, fmt.Errorf("reverse index missed change to %q", key)
		}
	}
	return state, reuse, nil
}

// BuildKey binds a site's own global revision to the executable and clock.
func BuildKey(global, clock string, binary [32]byte) (string, error) {
	if global == "" || clock == "" {
		return "", fmt.Errorf("missing global revision or clock")
	}
	return fmt.Sprintf("%x:%s:%s", binary, clock, global), nil
}
