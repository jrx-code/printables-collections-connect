package main

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Geometry is the only content admitted from an author's 3MF. PrusaSlicer
// otherwise reads its settings, including temperatures and custom G-code.
func geometryOnly(src, dest string) error {
	archive, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer archive.Close()
	if len(archive.File) > 1024 {
		return fmt.Errorf("too many 3MF parts")
	}
	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer out.Close()
	project := zip.NewWriter(out)
	types := `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="model" ContentType="application/vnd.ms-package.3dmanufacturing-3dmodel+xml"/><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/></Types>`
	rels := `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Target="/3D/3dmodel.model" Id="rel0" Type="http://schemas.microsoft.com/3dmanufacturing/2013/01/3dmodel"/></Relationships>`
	for name, value := range map[string]string{"[Content_Types].xml": types, "_rels/.rels": rels} {
		entry, err := project.Create(name)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(entry, value); err != nil {
			return err
		}
	}
	found := map[string]bool{}
	const maxGeometry = 128 << 20
	var total uint64
	for _, part := range archive.File {
		name := part.Name
		if !strings.HasPrefix(name, "3D/") || path.Ext(name) != ".model" {
			continue
		}
		if path.Clean(name) != name || strings.ContainsAny(name, "\\%") || found[name] ||
			part.UncompressedSize64 > maxGeometry-total {
			return fmt.Errorf("invalid 3MF geometry")
		}
		found[name] = true
		total += part.UncompressedSize64
		reader, err := part.Open()
		if err != nil {
			return err
		}
		entry, err := project.Create(name)
		if err != nil {
			reader.Close()
			return err
		}
		n, readErr := io.Copy(entry, io.LimitReader(reader, int64(part.UncompressedSize64)+1))
		reader.Close()
		if readErr != nil || n != int64(part.UncompressedSize64) {
			return fmt.Errorf("invalid 3MF part data")
		}
	}
	if !found["3D/3dmodel.model"] {
		return fmt.Errorf("3MF has no standard model part")
	}
	return project.Close()
}

type printSettings struct {
	Binary   string `json:"slicer_binary"`
	Profiles string `json:"profiles_dir"`
	Storage  string `json:"print_storage"`
}

func (cfg printSettings) makeProject(ctx context.Context, src, dest, profile string, tool int) error {
	work := filepath.Dir(dest)
	if filepath.Ext(src) == ".3mf" {
		clean := filepath.Join(work, "geometry.3mf")
		if err := geometryOnly(src, clean); err != nil {
			return err
		}
		src = clean
	}
	ctx, cancel := context.WithTimeout(ctx, 22*time.Second)
	defer cancel()
	mesh := filepath.Join(work, "placed.3mf")
	cmd := exec.CommandContext(ctx, cfg.Binary, "--datadir", work, "--center", "125,110",
		"--export-3mf", "--output", mesh, src)
	cmd.Dir = work
	cmd.Env = []string{"HOME=" + work, "TMPDIR=" + work, "PATH=" + os.Getenv("PATH"), "LC_ALL=C"}
	if err := cmd.Run(); err != nil {
		return err
	}
	return applyProfile(mesh, dest, profile, tool)
}

func applyProfile(mesh, dest, profile string, tool int) error {
	preset, err := os.ReadFile(profile)
	if err != nil {
		return err
	}
	overrides := map[string]string{"wipe_tower": "0"}
	for _, key := range []string{"perimeter_extruder", "infill_extruder", "solid_infill_extruder",
		"support_material_extruder", "support_material_interface_extruder", "bed_temperature_extruder"} {
		overrides[key] = strconv.Itoa(tool)
	}
	var settings strings.Builder
	for line := range strings.SplitSeq(string(preset), "\n") {
		key, value, ok := strings.Cut(line, " = ")
		if !ok {
			continue
		}
		if replacement, exists := overrides[key]; exists {
			value = replacement
		}
		fmt.Fprintf(&settings, "; %s = %s\n", key, value)
	}
	if settings.Len() == 0 {
		return fmt.Errorf("empty INDX profile")
	}
	input, err := zip.OpenReader(mesh)
	if err != nil {
		return err
	}
	defer input.Close()
	file, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer file.Close()
	output := zip.NewWriter(file)
	for _, entry := range input.File {
		if entry.Name != "Metadata/Slic3r_PE.config" {
			if err := output.Copy(entry); err != nil {
				return err
			}
		}
	}
	config, err := output.Create("Metadata/Slic3r_PE.config")
	if err != nil {
		return err
	}
	if _, err := io.WriteString(config, settings.String()); err != nil {
		return err
	}
	return output.Close()
}
