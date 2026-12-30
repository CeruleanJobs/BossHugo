// Package hook records which HTML families Hugo actually visited.
// Only the experimental binary imports this package.
package hook

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type Family struct {
	Reused bool     `json:"reused"`
	Files  []string `json:"files"`
}

type Hook struct {
	name     string
	eligible map[string]bool
	mu       sync.Mutex
	seen     map[string]*Family
}

func Start() (*Hook, error) {
	name := os.Getenv("BOSSHUGO_EXPERIMENT")
	if name == "" {
		return nil, nil
	}
	b, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	h := &Hook{name: name, seen: make(map[string]*Family)}
	if err = json.Unmarshal(b, &h.eligible); err != nil {
		return nil, err
	}
	return h, nil
}

func normal(name string) string {
	return strings.TrimPrefix(filepath.ToSlash(name), "/")
}

// Begin is called only for primary targets. No visit means no carry, even
// when the old query still matches and its membership did not change.
func (h *Hook) Begin(name string) (*Family, error) {
	if h == nil {
		return nil, nil
	}
	key := normal(name)
	reuse, ok := h.eligible[key]
	if !ok {
		return nil, nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.seen[key] != nil {
		return nil, fmt.Errorf("duplicate primary output %q", key)
	}
	f := &Family{Reused: reuse, Files: []string{key}}
	h.seen[key] = f
	return f, nil
}

// Add is called by the same worker for the page-one alias and each pager.
func (f *Family) Add(name string) {
	if f != nil {
		f.Files = append(f.Files, normal(name))
	}
}

func (h *Hook) Finish() error {
	if h == nil {
		return nil
	}
	for _, f := range h.seen {
		for _, name := range f.Files {
			if !fs.ValidPath(name) || name == "." {
				return fmt.Errorf("invalid output %q", name)
			}
		}
	}
	b, err := json.Marshal(h.seen)
	if err != nil {
		return err
	}
	return os.WriteFile(h.name+".seen", b, 0600)
}
