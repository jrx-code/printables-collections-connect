package main

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrintProjectUsesOnlyTrustedSettings(t *testing.T) {
	dir := t.TempDir()
	author := filepath.Join(dir, "model.3mf")
	file, err := os.Create(author)
	if err != nil {
		t.Fatal(err)
	}
	out := zip.NewWriter(file)
	for name, body := range map[string]string{
		"3D/3dmodel.model":             "<model/>",
		"Metadata/Slic3r_PE.config":    "; start_gcode = M112\n",
		"3D/Submodels/component.model": "<model/>",
		"_rels/.rels":                  "<untrusted/>",
	} {
		entry, err := out.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	clean := filepath.Join(dir, "geometry.3mf")
	if err := geometryOnly(author, clean); err != nil {
		t.Fatal(err)
	}
	input, err := zip.OpenReader(clean)
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	if _, err := input.Open("Metadata/Slic3r_PE.config"); err == nil {
		t.Fatal("geometry retains the author's slicer settings")
	}
	component, err := input.Open("3D/Submodels/component.model")
	if err != nil {
		t.Fatal(err)
	}
	component.Close()
	preset := filepath.Join(dir, "trusted.ini")
	if err := os.WriteFile(preset, []byte("layer_height = 0.25\nperimeter_extruder = 1\nbed_temperature_extruder = 0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(dir, "print.3mf")
	if err := applyProfile(clean, project, preset, 2); err != nil {
		t.Fatal(err)
	}
	checked, err := zip.OpenReader(project)
	if err != nil {
		t.Fatal(err)
	}
	defer checked.Close()
	settings, err := checked.Open("Metadata/Slic3r_PE.config")
	if err != nil {
		t.Fatal(err)
	}
	defer settings.Close()
	data, err := io.ReadAll(settings)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, line := range []string{"; layer_height = 0.25", "; perimeter_extruder = 2", "; bed_temperature_extruder = 2"} {
		if !strings.Contains(text, line) {
			t.Fatalf("expected %q in %q", line, text)
		}
	}
}
