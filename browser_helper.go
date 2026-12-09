package main

import (
	"archive/zip"
	"bytes"
	"embed"
	"net/http"
)

//go:embed browser-helper/manifest.json browser-helper/*.js
var browserHelper embed.FS

func downloadBrowserHelper(w http.ResponseWriter, _ *http.Request, _ string) {
	var content bytes.Buffer
	archive := zip.NewWriter(&content)
	for _, name := range []string{"manifest.json", "worker.js", "bridge.js", "printables.js"} {
		data, err := browserHelper.ReadFile("browser-helper/" + name)
		if err != nil {
			refuse(w, problem(500, "internal"))
			return
		}
		entry, err := archive.Create("ji-collections-printables-helper/" + name)
		if err != nil {
			refuse(w, problem(500, "internal"))
			return
		}
		if _, err := entry.Write(data); err != nil {
			refuse(w, problem(500, "internal"))
			return
		}
	}
	if err := archive.Close(); err != nil {
		refuse(w, problem(500, "internal"))
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="ji-collections-printables-helper-0.2.0.zip"`)
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = w.Write(content.Bytes())
}
