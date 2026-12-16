package main

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/prusa3d/prusa-connect/sdk/routesapi"
)

const maxImportBody = 128 << 10

type server struct {
	store      *libraryStore
	parts      partsClient
	printables printablesClient
	printing   *printService
}

type refusal struct {
	Status int    `json:"status"`
	Code   string `json:"code"`
	Line   int    `json:"line,omitempty"`
}

func problem(status int, code string) *refusal { return &refusal{Status: status, Code: code} }

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /library", asPrincipal(s.getLibrary))
	mux.HandleFunc("POST /profile-preview", asPrincipal(s.previewProfile))
	mux.HandleFunc("POST /profile-import", asPrincipal(s.importProfile))
	mux.HandleFunc("POST /imports", asPrincipal(s.importLinks))
	mux.HandleFunc("POST /collection-preview", asPrincipal(s.previewPrintables))
	mux.HandleFunc("POST /thumbnails", asPrincipal(s.modelThumbnails))
	mux.HandleFunc("POST /models/{id}/save", asPrincipal(s.saveProject))
	mux.HandleFunc("GET /parts-links", asPrincipal(s.getPartsLinks))
	mux.HandleFunc("POST /models/{id}/part", asPrincipal(s.savePart))
	mux.HandleFunc("GET /models/{id}/details", asPrincipal(s.modelDetails))
	mux.HandleFunc("GET /models/{id}/print-options", asPrincipal(s.printOptions))
	mux.HandleFunc("POST /models/{id}/prepare-print", asPrincipal(s.preparePrint))
	mux.HandleFunc("GET /print-jobs/{job}", asPrincipal(s.printJob))
	mux.HandleFunc("POST /print-jobs/{job}", asPrincipal(s.printJob))
	return mux
}

func asPrincipal(next func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		principal := routesapi.PrincipalOf(r)
		if strings.TrimSpace(principal) == "" {
			refuse(w, problem(403, "no_principal"))
			return
		}
		next(w, r, principal)
	}
}

func (s *server) getLibrary(w http.ResponseWriter, _ *http.Request, principal string) {
	lib, err := s.store.read(principal)
	if err != nil {
		failStore(w, err)
		return
	}
	answer(w, http.StatusOK, lib)
}

func (s *server) importLinks(w http.ResponseWriter, r *http.Request, principal string) {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxImportBody))
	decoder.DisallowUnknownFields()
	var draft importDraft
	if err := decoder.Decode(&draft); err != nil {
		var sizeError *http.MaxBytesError
		if errors.As(err, &sizeError) {
			refuse(w, problem(413, "import_too_large"))
			return
		}
		refuse(w, problem(400, "bad_request"))
		return
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		refuse(w, problem(400, "bad_request"))
		return
	}
	draft.Name = strings.TrimSpace(draft.Name)
	if draft.Source != "" {
		normalized, _ := collectionSource(draft.Source)
		if normalized == "" {
			refuse(w, problem(400, "invalid_source"))
			return
		}
		draft.Source = normalized
	}
	models, issue := parseImport(draft)
	if issue != nil {
		refuse(w, issue)
		return
	}
	lib, issue, err := s.store.update(principal, draft, models)
	if issue != nil {
		refuse(w, issue)
		return
	}
	if err != nil {
		failStore(w, err)
		return
	}
	answer(w, http.StatusOK, lib)
}

func (s *server) modelDetails(w http.ResponseWriter, r *http.Request, principal string) {
	item, ok := s.printModel(w, r, principal)
	if !ok {
		return
	}
	details, issue := s.printables.details(r.Context(), item.ID)
	if issue != nil {
		refuse(w, issue)
		return
	}
	answer(w, http.StatusOK, details)
}

func (s *server) saveProject(w http.ResponseWriter, r *http.Request, principal string) {
	lib, issue, err := s.store.saveProject(principal, r.PathValue("id"))
	if issue != nil {
		refuse(w, issue)
		return
	}
	if err != nil {
		failStore(w, err)
		return
	}
	answer(w, http.StatusOK, lib)
}

func (s *server) getPartsLinks(w http.ResponseWriter, r *http.Request, principal string) {
	lib, err := s.store.read(principal)
	if err != nil {
		failStore(w, err)
		return
	}
	links, issue := s.parts.links(r.Context(), principal, lib.Models)
	if issue != nil {
		refuse(w, issue)
		return
	}
	answer(w, http.StatusOK, links)
}

func (s *server) savePart(w http.ResponseWriter, r *http.Request, principal string) {
	lib, err := s.store.read(principal)
	if err != nil {
		failStore(w, err)
		return
	}
	item, found := lib.Models[r.PathValue("id")]
	if !found {
		refuse(w, problem(404, "model_missing"))
		return
	}
	result, issue := s.parts.save(r.Context(), principal, item)
	if issue != nil {
		refuse(w, issue)
		return
	}
	answer(w, http.StatusOK, result)
}

func failStore(w http.ResponseWriter, err error) {
	log.Printf("collections data: %T", err)
	refuse(w, problem(500, "internal"))
}

func refuse(w http.ResponseWriter, issue *refusal) {
	document := struct {
		Type   string         `json:"type"`
		Title  string         `json:"title"`
		Status int            `json:"status"`
		Code   string         `json:"code"`
		Params map[string]int `json:"params,omitempty"`
	}{Type: "about:blank", Title: http.StatusText(issue.Status), Status: issue.Status,
		Code: "printables-collections/" + strings.ToUpper(issue.Code)}
	if issue.Line > 0 {
		document.Params = map[string]int{"line": issue.Line}
	}
	writeJSON(w, "application/problem+json", issue.Status, document)
}

func answer(w http.ResponseWriter, status int, value any) {
	writeJSON(w, "application/json", status, value)
}

func writeJSON(w http.ResponseWriter, contentType string, status int, value any) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("response could not be written: %T", err)
	}
}

func (s *server) previewPrintables(w http.ResponseWriter, r *http.Request, _ string) {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	var input struct {
		URL string `json:"url"`
	}
	if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF {
		refuse(w, problem(400, "bad_request"))
		return
	}
	result, issue := s.printables.preview(r.Context(), input.URL)
	if issue != nil {
		refuse(w, issue)
		return
	}
	answer(w, http.StatusOK, result)
}
