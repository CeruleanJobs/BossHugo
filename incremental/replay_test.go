package incremental

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/CeruleanJobs/BossHugo/incremental/hook"
)

func put(t *testing.T, root, path, text string) {
	t.Helper()
	f := filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(f), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f, []byte(text), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestReceipt(t *testing.T) {
	s := Snapshot{"x", map[string]Record{}, map[string][]string{"a.html": {"a"}}}
	base := filepath.Join(t.TempDir(), "base")
	render := func(plan, dest string) error {
		put(t, dest, "a.html", "first")
		put(t, dest, "p2.html", "second")
		return os.WriteFile(plan+".seen", []byte(`{"a.html":{"files":["a.html","p2.html"]}}`), 0600)
	}
	if err := Run(t.Context(), s, Paths{Out: base}, render); err != nil {
		t.Fatal(err)
	}
	replay := func(plan, dest string) error {
		if err := os.MkdirAll(dest, 0755); err != nil {
			return err
		}
		return os.WriteFile(plan+".seen", []byte(`{"a.html":{"reused":true,"files":["a.html"]}}`), 0600)
	}
	root := t.TempDir()
	fail := func(name string, f func(string, string) error) {
		t.Helper()
		dir := filepath.Join(root, name)
		if err := Run(t.Context(), s, Paths{Out: dir, Previous: base}, f); err == nil {
			t.Fatal("accepted", name)
		}
		if _, err := os.Stat(filepath.Join(dir, "receipt")); !os.IsNotExist(err) {
			t.Fatal("promoted", name)
		}
	}
	fail("collision", func(plan, dest string) error {
		put(t, dest, "p2.html", "new producer")
		return replay(plan, dest)
	})
	fail("failed-render", func(string, string) error { return fmt.Errorf("render failed") })
	// A stale declaration alone cannot resurrect an output.
	gone := filepath.Join(root, "gone")
	if err := Run(t.Context(), s, Paths{Out: gone, Previous: base}, func(plan, dest string) error {
		put(t, dest, "other.html", "other")
		return os.WriteFile(plan+".seen", []byte("{}"), 0600)
	}); err != nil {
		t.Fatal(err)
	}
	if files, err := inventory(filepath.Join(gone, "public")); err != nil || len(files) != 1 {
		t.Fatal("resurrected a removed family")
	}
	put(t, base, "public/p2.html", "corrupt")
	fail("damaged-pager", replay)
	put(t, base, "receipt", "torn")
	fail("damaged-receipt", replay)
}

// Run with make incremental after prepare. Compare every path, including
// outputs that were never registered and those that disappeared.
func TestHugo(t *testing.T) {
	binary := os.Getenv("TEST_INCREMENTAL_HUGO")
	if binary == "" {
		t.Skip("set TEST_INCREMENTAL_HUGO to the experimental binary")
	}
	root := t.TempDir()
	site := filepath.Join(root, "site")
	put(t, site, "hugo.toml", `baseURL = 'https://example.org/'
[pagination]
pagerSize = 1
`)
	put(t, site, "layouts/page.html", `{{ .Title }} {{ .Params.active }}`)
	put(t, site, "layouts/home.html", `{{ range .Site.RegularPages }}{{ .Title }}{{ end }}`)
	put(t, site, "layouts/tags/term.html", `{{ $p := .Paginate (where .Pages "Params.active" true) }}count={{ $p.TotalNumberOfElements }} {{ range $p.Pages }}{{ .Title }}{{ end }}`)
	build := func(plan, dest string) error {
		if err := os.MkdirAll(dest, 0755); err != nil {
			return err
		}
		cmd := exec.Command(binary, "--minify", "--clock", "2026-01-01T00:00:00Z", "--destination", dest)
		cmd.Dir = site
		cmd.Env = append(os.Environ(), "BOSSHUGO_EXPERIMENT="+plan)
		out, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("%w: %s", err, out)
		}
		return nil
	}
	var prev string
	for i, items := range [][]string{{"red", "red", "off"}, {"red", "red", "blue"}, {"red", "blue", "blue"}, {"red"}} {
		s := Snapshot{"frozen", map[string]Record{}, map[string][]string{
			"tags/red/index.html":  {"red", "active"},
			"tags/blue/index.html": {"blue", "active"},
		}}
		for n, color := range items {
			id := fmt.Sprintf("item%d", n)
			enabled := color != "off"
			if !enabled {
				color = "blue"
			}
			body := fmt.Sprintf("+++\ntitle = '%s'\ntags = ['%s']\nactive = %t\n+++\n", id, color, enabled)
			put(t, site, "content/"+id+".md", body)
			tags := []string{color, id}
			if enabled {
				tags = append(tags, "active")
			}
			s.Records[id] = Record{digest([]byte(body)), tags}
			s.Queries[id+"/index.html"] = []string{id}
		}
		if i == 3 {
			for _, id := range []string{"item1", "item2"} {
				if err := os.Remove(filepath.Join(site, "content", id+".md")); err != nil {
					t.Fatal(err)
				}
			}
		}
		dir := filepath.Join(root, fmt.Sprint(i))
		clean := dir + "-clean"
		if err := build("", clean); err != nil {
			t.Fatal(err)
		}
		if err := Run(t.Context(), s, Paths{Out: dir, Previous: prev, Reference: clean}, build); err != nil {
			t.Fatal(err)
		}
		got, err := inventory(filepath.Join(dir, "public"))
		if err != nil {
			t.Fatal(err)
		}
		if i == 1 {
			data, err := os.ReadFile(filepath.Join(dir, "plan.seen"))
			if err != nil {
				t.Fatal(err)
			}
			var report map[string]hook.Family
			if err := json.Unmarshal(data, &report); err != nil {
				t.Fatal(err)
			}
			if !report["tags/red/index.html"].Reused || report["tags/blue/index.html"].Reused || got["tags/red/page/2/index.html"] == "" {
				t.Fatalf("unexpected report %v", report)
			}
		}
		prev = dir
	}
}

func TestUnmodelledRead(t *testing.T) {
	// Both indexes agree on the wrong answer if an adapter omits a
	// template input. A separate clean reference must still catch this.
	root := t.TempDir()
	s := Snapshot{"theme", map[string]Record{}, map[string][]string{"a.html": {"query"}}}
	base := filepath.Join(root, "base")
	if err := Run(t.Context(), s, Paths{Out: base}, func(plan, dest string) error {
		put(t, dest, "a.html", "old navigation")
		return os.WriteFile(plan+".seen", []byte(`{"a.html":{"files":["a.html"]}}`), 0600)
	}); err != nil {
		t.Fatal(err)
	}
	clean := filepath.Join(root, "clean")
	put(t, clean, "a.html", "new navigation")
	out := filepath.Join(root, "next")
	err := Run(t.Context(), s, Paths{Out: out, Previous: base, Reference: clean}, func(plan, dest string) error {
		return os.WriteFile(plan+".seen", []byte(`{"a.html":{"files":["a.html"],"reused":true}}`), 0600)
	})
	if err == nil {
		t.Fatal("accepted stale page")
	}
	if _, err := os.Stat(filepath.Join(out, "receipt")); !os.IsNotExist(err) {
		t.Fatal("promoted mismatched run")
	}
}
