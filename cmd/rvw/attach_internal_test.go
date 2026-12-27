//go:build darwin

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCopyReportsWhatPbcopySaid(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pbcopy"), []byte("#!/bin/sh\necho 'no clipboard here'\nexit 3\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	err := copyText(t.Context(), "text")
	if err == nil || !strings.Contains(err.Error(), "pbcopy") || !strings.HasSuffix(err.Error(), ": no clipboard here") {
		t.Errorf("copyText returned %v; want an error that names pbcopy and ends with its output", err)
	}
}
