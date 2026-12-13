package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// TestUpToDate fails if a generated file differs from what gen writes:
// after a change of a template or of a lib entry, run go run ./gen; a
// generated file is not edited by hand.
func TestUpToDate(t *testing.T) {
	t.Parallel()
	for _, l := range libs {
		for _, name := range l.files() {
			want, err := render(l, name)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join("..", l.Dir, name)
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("%s is not up to date, run: go run ./gen", path)
			}
		}
		if l.Immutable {
			path := filepath.Join("..", l.Dir, "update_test.go")
			if _, err := os.Stat(path); err == nil {
				t.Errorf("%s: %s has no updates, remove the file", path, l.Dir)
			}
		}
	}
}
