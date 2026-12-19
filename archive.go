// Command archive writes reproducible release archives and their SHA-256 manifest.
package main

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
)

func pack(out io.Writer, root, platform string) error {
	gz := gzip.NewWriter(out)
	tw := tar.NewWriter(gz)
	for _, entry := range []struct {
		source, name string
		mode         int64
	}{
		{"bin/" + platform + "/hugo", "hugo", 0755},
		{"src/LICENSE", "LICENSE", 0644},
		{"LICENSE-Brotli", "LICENSE-Brotli", 0644},
		{"compiler/LICENSE", "LICENSE-Rocketwind", 0644},
		{"compiler/testdata/upstream/LICENSE", "LICENSE-Tailwind", 0644},
	} {
		data, err := os.ReadFile(filepath.Join(root, entry.source))
		if err != nil {
			return err
		}
		if err := tw.WriteHeader(&tar.Header{Name: entry.name, Size: int64(len(data)), Mode: entry.mode}); err != nil {
			return err
		}
		if _, err := tw.Write(data); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}

func main() {
	if len(os.Args) < 4 {
		log.Fatal("usage: archive build-directory version platform ...")
	}
	root, version := os.Args[1], os.Args[2]
	dir := filepath.Join(root, "dist")
	if err := os.MkdirAll(dir, 0755); err != nil {
		log.Fatal(err)
	}
	var sums strings.Builder
	for _, platform := range os.Args[3:] {
		name := fmt.Sprintf("hugo_withdeploy_%s_%s.tar.gz", version, platform)
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			log.Fatal(err)
		}
		h := sha256.New()
		err = pack(io.MultiWriter(f, h), root, platform)
		closeErr := f.Close()
		if err != nil {
			log.Fatal(err)
		}
		if closeErr != nil {
			log.Fatal(closeErr)
		}
		sums.WriteString(fmt.Sprintf("%x  %s\n", h.Sum(nil), name))
	}
	if err := os.WriteFile(filepath.Join(dir, "hugo_"+version+"_checksums.txt"), []byte(sums.String()), 0644); err != nil {
		log.Fatal(err)
	}
	fmt.Print(sums.String())
}
