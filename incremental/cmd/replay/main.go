// Command replay runs the experimental, one-shot Hugo binary offline.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	inc "github.com/CeruleanJobs/BossHugo/incremental"
)

func main() {
	binary := flag.String("hugo", "", "path to hugo-incremental")
	input := flag.String("snapshot", "", "current JSON snapshot")
	reference := flag.String("reference", "", "optional clean build to verify before accepting the run")
	prev := flag.String("previous", "", "optional previous successful run directory")
	out := flag.String("out", "", "new run directory (outside the site)")
	clock := flag.String("clock", "", "fixed RFC3339 clock")
	flag.Parse()
	if *binary == "" || *input == "" || *out == "" || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if _, err := time.Parse(time.RFC3339, *clock); err != nil {
		log.Fatal(err)
	}
	bin, err := filepath.Abs(*binary)
	if err != nil {
		log.Fatal(err)
	}
	dir, err := filepath.Abs(*out)
	if err != nil {
		log.Fatal(err)
	}
	raw, err := os.ReadFile(*input)
	if err != nil {
		log.Fatal(err)
	}
	var snapshot inc.Snapshot
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&snapshot); err != nil {
		log.Fatal(err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		log.Fatal("trailing snapshot data")
	}
	executable, err := os.ReadFile(bin)
	if err != nil {
		log.Fatal(err)
	}
	snapshot.Global, err = inc.BuildKey(snapshot.Global, *clock, sha256.Sum256(executable))
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	err = inc.Run(ctx, snapshot, inc.Paths{Out: dir, Previous: *prev, Reference: *reference}, func(plan, dest string) error {
		cmd := exec.CommandContext(ctx, bin, "--minify", "--clock", *clock, "--logLevel", "info", "--destination", dest)
		cmd.Env = append(os.Environ(), "BOSSHUGO_EXPERIMENT="+plan)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		return cmd.Run()
	})
	if err != nil {
		log.Fatal(fmt.Errorf("discard failed run %q: %w", dir, err))
	}
}
