package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

const (
	maxCollections = 100
	maxEntries     = 2000
	maxLinks       = 250
	maxSaved       = 250
	maxURLBytes    = 384
	maxLibrarySize = 2 << 20
)

var collectionPath = regexp.MustCompile(`^/@([A-Za-z0-9._-]{1,120})/collections/([1-9][0-9]{0,15})/?$`)

var modelPath = regexp.MustCompile(`^/model/([1-9][0-9]{0,15})(?:-([A-Za-z0-9-]+))?(?:/(?:files|comments|makes|remixes|collections|reviews))?/?$`)

type model struct {
	ID       string         `json:"id"`
	URL      string         `json:"url"`
	Title    string         `json:"title"`
	Estimate *printEstimate `json:"estimate,omitempty"`
}

type collection struct {
	Name   string   `json:"name"`
	Models []string `json:"models"`
	Source string   `json:"source,omitempty"`
}

type library struct {
	Collections []collection     `json:"collections"`
	Saved       []string         `json:"saved,omitempty"`
	Models      map[string]model `json:"models"`
}

type importDraft struct {
	Name    string `json:"name"`
	Links   string `json:"links"`
	Replace bool   `json:"replace"`
	Source  string `json:"source,omitempty"`
}

func emptyLibrary() library {
	return library{Collections: []collection{}, Models: map[string]model{}}
}

func parseModel(value string) (model, bool) {
	if len(value) > maxURLBytes {
		return model{}, false
	}
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "https" || u.User != nil ||
		(!strings.EqualFold(u.Host, "www.printables.com") && !strings.EqualFold(u.Host, "printables.com")) {
		return model{}, false
	}
	match := modelPath.FindStringSubmatch(u.EscapedPath())
	if match == nil {
		return model{}, false
	}
	id, slug := match[1], match[2]
	title := strings.Join(strings.Fields(strings.ReplaceAll(slug, "-", " ")), " ")
	item := model{ID: id, URL: modelLink(id, ""), Title: title}
	if item.Title != "" {
		item.Title = partTitle(item)
	}
	return item, true
}

// modelLink is the public page of a model, kept for display and for parseModel.
func modelLink(id, slug string) string {
	link := "https://www.printables.com/model/" + id
	if slug != "" {
		link += "-" + slug
	}
	return link
}

// collectionSource returns a canonical Printables URL and its global collection ID.
func collectionSource(value string) (string, string) {
	u, err := url.Parse(strings.TrimSpace(value))
	if err != nil || u.Scheme != "https" || u.User != nil ||
		(!strings.EqualFold(u.Host, "www.printables.com") && !strings.EqualFold(u.Host, "printables.com")) {
		return "", ""
	}
	match := collectionPath.FindStringSubmatch(u.Path)
	if match == nil || strings.Contains(strings.ToLower(u.RawPath), "%2f") {
		return "", ""
	}
	return "https://www.printables.com/@" + match[1] + "/collections/" + match[2], match[2]
}

func parseImport(draft importDraft) ([]model, *refusal) {
	if draft.Name == "" || len(draft.Name) > 100 || strings.ContainsFunc(draft.Name, unicode.IsControl) {
		return nil, problem(400, "invalid_name")
	}
	var models []model
	count := 0
	for line, value := range strings.Split(draft.Links, "\n") {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		count++
		if count > maxLinks {
			return nil, problem(400, "too_many_links")
		}
		item, ok := parseModel(value)
		if !ok {
			return nil, &refusal{Status: 400, Code: "invalid_link", Line: line + 1}
		}
		models = append(models, item)
	}
	if len(models) == 0 && !draft.Replace && draft.Source == "" {
		return nil, problem(400, "no_links")
	}
	return models, nil
}

func (l *library) importModels(draft importDraft, models []model) *refusal {
	at := -1
	if draft.Source != "" {
		_, id := collectionSource(draft.Source)
		at = slices.IndexFunc(l.Collections, func(c collection) bool {
			_, held := collectionSource(c.Source)
			return id == held
		})
	}
	if at < 0 {
		at = slices.IndexFunc(l.Collections, func(c collection) bool { return strings.EqualFold(c.Name, draft.Name) })
		if at >= 0 && draft.Source != "" && l.Collections[at].Source != "" {
			return problem(409, "collection_name_taken")
		}
	}
	if at < 0 {
		if len(l.Collections) >= maxCollections {
			return problem(409, "library_limit")
		}
		if len(models) == 0 && draft.Source == "" {
			return problem(400, "no_links")
		}
		at = len(l.Collections)
		l.Collections = append(l.Collections, collection{Name: draft.Name, Models: []string{}})
	}
	c := &l.Collections[at]
	if draft.Source != "" {
		c.Source = draft.Source
	}
	if draft.Replace {
		c.Models = []string{}
	}
	members := make(map[string]bool, len(c.Models)+len(models))
	for _, id := range c.Models {
		members[id] = true
	}
	for _, item := range models {
		if !members[item.ID] {
			c.Models = append(c.Models, item.ID)
			members[item.ID] = true
		}
		old, held := l.Models[item.ID]
		if !held {
			l.Models[item.ID] = item
		} else if old.Title == "" && item.Title != "" {
			old.Title = item.Title
			l.Models[item.ID] = old
		}
	}
	used := make(map[string]model, len(l.Models))
	for _, id := range l.Saved {
		used[id] = l.Models[id]
	}
	entryCount := 0
	for _, c := range l.Collections {
		entryCount += len(c.Models)
		for _, id := range c.Models {
			used[id] = l.Models[id]
		}
	}
	if entryCount > maxEntries {
		return problem(409, "library_limit")
	}
	l.Models = used
	return nil
}

// A Connect principal owns one catalogue. A single process writes these files.
// A temporary file in the same directory keeps an interrupted write invisible.
type libraryStore struct {
	mu  sync.Mutex
	dir string
}

func (s *libraryStore) setDirectory(dir string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dir = dir
}

func (s *libraryStore) read(principal string) (library, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load(principal)
}

func (s *libraryStore) update(principal string, draft importDraft, models []model) (library, *refusal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	lib, err := s.load(principal)
	if err != nil {
		return library{}, nil, err
	}
	if issue := lib.importModels(draft, models); issue != nil {
		return library{}, issue, nil
	}
	return lib, nil, s.save(principal, lib)
}

func (s *libraryStore) saveProject(principal, id string) (library, *refusal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	lib, err := s.load(principal)
	if err != nil {
		return library{}, nil, err
	}
	if _, found := lib.Models[id]; !found {
		return library{}, problem(404, "model_missing"), nil
	}
	if slices.Contains(lib.Saved, id) {
		return lib, nil, nil
	}
	if len(lib.Saved) >= maxSaved {
		return library{}, problem(409, "saved_limit"), nil
	}
	lib.Saved = append(lib.Saved, id)
	return lib, nil, s.save(principal, lib)
}

func (s *libraryStore) recordEstimate(principal, id string, estimate printEstimate) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	lib, err := s.load(principal)
	if err != nil {
		return err
	}
	item, found := lib.Models[id]
	if !found || (item.Estimate != nil && !estimate.Date.After(item.Estimate.Date)) {
		return nil
	}
	item.Estimate = &estimate
	lib.Models[id] = item
	return s.save(principal, lib)
}

func (s *libraryStore) filename(principal string) string {
	return filepath.Join(s.dir, fmt.Sprintf("collections-%x.json", sha256.Sum256([]byte(principal))))
}

func (s *libraryStore) load(principal string) (library, error) {
	if s.dir == "" {
		return library{}, errors.New("module data directory is unavailable")
	}
	f, err := os.Open(s.filename(principal))
	if errors.Is(err, os.ErrNotExist) {
		return emptyLibrary(), nil
	}
	if err != nil {
		return library{}, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxLibrarySize+1))
	if err != nil {
		return library{}, err
	}
	lib := emptyLibrary()
	if len(data) > maxLibrarySize || json.Unmarshal(data, &lib) != nil || lib.Models == nil || lib.Collections == nil {
		return library{}, errors.New("catalogue file is invalid")
	}
	return lib, nil
}

func (s *libraryStore) save(principal string, lib library) error {
	data, err := json.Marshal(lib)
	if err != nil {
		return err
	}
	if len(data) > maxLibrarySize {
		return errors.New("catalogue file exceeds its limit")
	}
	f, err := os.CreateTemp(s.dir, "collections-*.pending")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.Write(data)
	syncErr := f.Sync()
	if err := errors.Join(writeErr, syncErr, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), s.filename(principal))
}

func partTitle(item model) string {
	if item.Title == "" {
		return "Printables " + item.ID
	}
	for len(item.Title) > 120 {
		_, size := utf8.DecodeLastRuneInString(item.Title)
		item.Title = item.Title[:len(item.Title)-size]
	}
	return strings.TrimSpace(item.Title)
}

func profileSource(handle, id string) string {
	return "https://www.printables.com/@" + handle + "/collections/" + id
}
