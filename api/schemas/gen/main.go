// Command gen copies the generated JSON Schemas from the Zod package into this
// package's data/ folder, where go:embed can reach them.
//
// Run it with `go generate ./schemas` from api/, after `bun run generate` in
// packages/annotation-schema. It makes data/ mirror the source exactly,
// removing a file whose type no longer exists. schemas_test.go fails if data/
// differs from the source, so forgetting to run it is a red test.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// go generate runs this with api/schemas as the working directory.
const (
	source = "../../packages/annotation-schema/schemas"
	dest   = "data"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "gen:", err)
		os.Exit(1)
	}
}

func run() error {
	entries, err := os.ReadDir(source)
	if err != nil {
		return fmt.Errorf("read %s: %w (run from api/schemas via go generate)", source, err)
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	want := map[string]bool{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".schema.json") {
			continue
		}
		want[e.Name()] = true
		body, err := os.ReadFile(filepath.Join(source, e.Name()))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dest, e.Name()), body, 0o644); err != nil {
			return err
		}
		fmt.Println("copied", e.Name())
	}
	stale, err := os.ReadDir(dest)
	if err != nil {
		return err
	}
	for _, e := range stale {
		if strings.HasSuffix(e.Name(), ".schema.json") && !want[e.Name()] {
			if err := os.Remove(filepath.Join(dest, e.Name())); err != nil {
				return err
			}
			fmt.Println("removed", e.Name())
		}
	}
	return nil
}
