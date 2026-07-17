package lvm

import (
	"os"
	"path/filepath"
	"testing"
)

// writeFakeBin creates an executable shell script named `name` inside dir,
// with the given body as its content.
func writeFakeBin(t *testing.T, dir, name, body string) {
	t.Helper()
	path := filepath.Join(dir, name)
	content := "#!/bin/sh\n" + body + "\n"
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatalf("writing fake bin %s: %v", name, err)
	}
}

// prependPath puts dir at the front of PATH for the duration of the test.
func prependPath(t *testing.T, dir string) {
	t.Helper()
	old := os.Getenv("PATH")
	if err := os.Setenv("PATH", dir+string(os.PathListSeparator)+old); err != nil {
		t.Fatalf("setting PATH: %v", err)
	}
	t.Cleanup(func() {
		os.Setenv("PATH", old)
	})
}

// fakeBinDir creates a fresh temp dir and puts it at the front of PATH.
// Returns the dir so the caller can add scripts to it.
func fakeBinDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	prependPath(t, dir)
	return dir
}
