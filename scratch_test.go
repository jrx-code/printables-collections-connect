package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestScratchStaysInDataDirectory(t *testing.T) {
	data := t.TempDir()
	dir, err := prepareScratch(data)
	if err != nil {
		t.Fatal(err)
	}
	p := &printService{scratch: dir}
	work, err := p.scratchDir()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(work, filepath.Join(data, scratchName)+string(filepath.Separator)) {
		t.Fatalf("scratch %q is outside the data directory %q", work, data)
	}
}

func TestScratchNeedsDataDirectory(t *testing.T) {
	if _, err := (&printService{}).scratchDir(); err == nil {
		t.Fatal("scratch without a data directory must fail")
	}
	if _, err := prepareScratch(""); err == nil {
		t.Fatal("empty data directory must fail")
	}
}

func TestScratchRemovesOnlyStaleLeftovers(t *testing.T) {
	data := t.TempDir()
	dir := filepath.Join(data, scratchName)
	old := filepath.Join(dir, "ji-collection-old")
	fresh := filepath.Join(dir, "ji-collection-fresh")
	other := filepath.Join(dir, "keep-me")
	for _, d := range []string{old, fresh, other} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Now().Add(-2 * staleScratch)
	for _, d := range []string{old, other} {
		if err := os.Chtimes(d, past, past); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := prepareScratch(data); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("stale working folder was kept")
	}
	for _, d := range []string{fresh, other} {
		if _, err := os.Stat(d); err != nil {
			t.Fatalf("%s was removed: %v", d, err)
		}
	}
}
