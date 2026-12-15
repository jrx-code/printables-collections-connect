package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// scratchName is the folder inside the module data directory that holds the
// downloaded model and PrusaSlicer's working files while a print is prepared.
const scratchName = "scratch"

// staleScratch is how old a leftover working folder must be before it is
// removed; a running preparation never takes that long.
const staleScratch = 24 * time.Hour

// prepareScratch creates the scratch folder in the data directory and removes
// working folders an interrupted run left behind.
func prepareScratch(data string) (string, error) {
	if data == "" {
		return "", errors.New("the module needs its data directory")
	}
	dir := filepath.Join(data, scratchName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "ji-collection-") {
			continue
		}
		if info, err := entry.Info(); err == nil && time.Since(info.ModTime()) > staleScratch {
			os.RemoveAll(filepath.Join(dir, entry.Name()))
		}
	}
	return dir, nil
}

// scratchDir returns a new working folder for one print preparation.
func (p *printService) scratchDir() (string, error) {
	if p.scratch == "" {
		return "", errors.New("module data directory is unavailable")
	}
	return os.MkdirTemp(p.scratch, "ji-collection-")
}
