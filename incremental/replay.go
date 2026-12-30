package incremental

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/CeruleanJobs/BossHugo/incremental/hook"
)

type file struct {
	Path string `json:"path"`
	Sum  string `json:"sha256"`
}

type receipt struct {
	State State             `json:"state"`
	Files map[string][]file `json:"files"`
}

func digest(data []byte) string {
	d := sha256.Sum256(data)
	return hex.EncodeToString(d[:])
}

const format = "boss-replay-1"

func previous(dir string) (receipt, error) {
	if dir == "" {
		return receipt{}, nil
	}
	b, err := os.ReadFile(filepath.Join(dir, "receipt"))
	if err != nil {
		return receipt{}, err
	}
	checksum, data, ok := bytes.Cut(b, []byte("\n"))
	if !ok || string(checksum) != format+" "+digest(data) {
		return receipt{}, fmt.Errorf("bad receipt checksum or version")
	}
	var r receipt
	err = json.Unmarshal(data, &r)
	return r, err
}

// Materialize only outputs Hugo visited this time. Never clone the old tree.
// Fail the run on a missing byte, an overlapping writer or a corrupt hit.
func materialize(out, prev string, old receipt, seen map[string]*hook.Family, plan map[string]bool) (map[string][]file, int, error) {
	next := make(map[string][]file, len(seen))
	claimed := map[string]bool{}
	type work struct {
		f       *file
		restore bool
	}
	var jobs []work
	var reused int
	for key, f := range seen {
		keep, ok := plan[key]
		if !ok || f == nil || keep != f.Reused || len(f.Files) == 0 || f.Files[0] != key {
			return nil, 0, fmt.Errorf("unexpected render report for %q", key)
		}
		files := make([]file, len(f.Files))
		for i, name := range f.Files {
			files[i].Path = name
		}
		if keep {
			files = old.Files[key]
			if len(files) == 0 || files[0].Path != key {
				return nil, 0, fmt.Errorf("no prior outputs for %q", key)
			}
			reused += len(files)
		}
		for i, f := range files {
			if !fs.ValidPath(f.Path) || f.Path == "." || claimed[f.Path] {
				return nil, 0, fmt.Errorf("bad or duplicate output %q", f.Path)
			}
			claimed[f.Path] = true
			jobs = append(jobs, work{&files[i], keep})
		}
		next[key] = files
	}
	dest, err := os.OpenRoot(filepath.Join(out, "public"))
	if err != nil {
		return nil, 0, err
	}
	defer dest.Close()
	var src *os.Root
	if reused > 0 {
		src, err = os.OpenRoot(filepath.Join(prev, "public"))
		if err != nil {
			return nil, 0, err
		}
		defer src.Close()
	}
	execute := func(w work) error {
		path := w.f.Path
		if !w.restore {
			b, err := dest.ReadFile(path)
			if err != nil {
				return err
			}
			w.f.Sum = digest(b)
			return nil
		}
		b, err := src.ReadFile(path)
		if err != nil {
			return err
		}
		if w.f.Sum != digest(b) {
			return fmt.Errorf("bad prior output %q", path)
		}
		if err := dest.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
		f, err := dest.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if err != nil {
			return err
		}
		_, err = f.Write(b)
		closeErr := f.Close()
		if err != nil {
			return err
		}
		return closeErr
	}
	var workers sync.WaitGroup
	failures := make(chan error, 1)
	n := min(12, runtime.GOMAXPROCS(0))
	for start := range n {
		workers.Go(func() {
			for i := start; i < len(jobs); i += n {
				if err := execute(jobs[i]); err != nil {
					select {
					case failures <- err:
					default:
					}
					return
				}
			}
		})
	}
	workers.Wait()
	select {
	case err := <-failures:
		return nil, 0, err
	default:
	}
	return next, reused, nil
}

type Paths struct {
	Out       string
	Previous  string
	Reference string // Optional clean build to compare before writing a receipt.
}

// Run requires a fresh directory. The render callback must synchronously
// complete a one-shot Hugo build, writing its report to planPath+".seen".
func Run(ctx context.Context, now Snapshot, paths Paths, render func(planPath, dest string) error) error {
	start := time.Now()
	out, prev := paths.Out, paths.Previous
	if err := os.Mkdir(out, 0700); err != nil {
		return err
	}
	old, err := previous(prev)
	if err != nil {
		return err
	}
	loaded := time.Now()
	next, plan, err := Plan(ctx, old.State, now)
	if err != nil {
		return err
	}
	var hits int
	for key, eligible := range plan {
		plan[key] = eligible && len(old.Files[key]) > 0
		if plan[key] {
			hits++
		}
	}
	planPath := filepath.Join(out, "plan")
	b, err := json.Marshal(plan)
	if err != nil {
		return err
	}
	if err := os.WriteFile(planPath, b, 0600); err != nil {
		return err
	}
	planned := time.Now()
	fmt.Fprintf(os.Stderr, "replay: load=%s plan=%s eligible=%d/%d\n", loaded.Sub(start), planned.Sub(loaded), hits, len(plan))
	if err := os.Mkdir(filepath.Join(out, "public"), 0755); err != nil {
		return err
	}
	if err := render(planPath, filepath.Join(out, "public")); err != nil {
		return err
	}
	rendered := time.Now()
	report, err := os.ReadFile(planPath + ".seen")
	if err != nil {
		return err
	}
	var seen map[string]*hook.Family
	if err := json.Unmarshal(report, &seen); err != nil {
		return err
	}
	if seen == nil {
		return fmt.Errorf("missing render report")
	}
	files, n, err := materialize(out, prev, old, seen, plan)
	if err != nil {
		return err
	}
	copied := time.Now()
	if paths.Reference != "" {
		if err := verify(filepath.Join(out, "public"), paths.Reference); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "replay: clean check passed in %s\n", time.Since(copied))
	}
	checked := time.Now()
	body, err := json.Marshal(receipt{next, files})
	if err != nil {
		return err
	}
	data := append([]byte(format+" "+digest(body)+"\n"), body...)
	if err := os.WriteFile(filepath.Join(out, "pending"), data, 0600); err != nil {
		return err
	}
	if err := os.Rename(filepath.Join(out, "pending"), filepath.Join(out, "receipt")); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "replay: hugo=%s materialize=%s receipt=%s visited=%d restored_files=%d\n", rendered.Sub(planned), copied.Sub(rendered), time.Since(checked), len(seen), n)
	return nil
}
