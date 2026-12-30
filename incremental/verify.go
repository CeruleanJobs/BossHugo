package incremental

import (
	"fmt"
	"io/fs"
	"os"
)

// Check both directions. An equal count can hide a missing file and a
// resurrected pager. This is intentionally independent of the query model.
func inventory(root string) (map[string]string, error) {
	dir := os.DirFS(root)
	files := map[string]string{}
	err := fs.WalkDir(dir, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("unexpected output type at %q", path)
		}
		data, err := fs.ReadFile(dir, path)
		if err != nil {
			return err
		}
		files[path] = digest(data)
		return nil
	})
	return files, err
}

func verify(root, reference string) error {
	got, err := inventory(root)
	if err != nil {
		return err
	}
	want, err := inventory(reference)
	if err != nil {
		return err
	}
	for path, sum := range want {
		if got[path] != sum {
			return fmt.Errorf("missing or changed output %q", path)
		}
	}
	for path := range got {
		if _, ok := want[path]; !ok {
			return fmt.Errorf("unexpected output %q", path)
		}
	}
	return nil
}
