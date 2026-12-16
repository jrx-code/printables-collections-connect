package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/prusa3d/prusa-connect/sdk/routesapi"
	"github.com/prusa3d/prusa-connect/sdk/wirerpc"
)

func TestModelURLs(t *testing.T) {
	for _, input := range []string{
		"https://www.printables.com/model/42-test-model",
		"https://PRINTABLES.com/model/42-test-model/files?ref=abc#top",
	} {
		item, ok := parseModel(input)
		if !ok || item.ID != "42" || item.URL != "https://www.printables.com/model/42" || item.Title != "test model" {
			t.Errorf("unexpected model for %q: %+v, %v", input, item, ok)
		}
	}
	for _, input := range []string{
		"http://printables.com/model/42", "https://printables.com.evil.example/model/42",
		"https://evil.example@www.printables.com/model/42", "https://www.printables.com:443/model/42",
		"https://www.printables.com/model/42%2ffiles", "https://www.printables.com/@profile/collections/42",
		"https://www.printables.com/model/0042", "https://www.printables.com/model/42/../43",
	} {
		if _, ok := parseModel(input); ok {
			t.Errorf("accepted %q", input)
		}
	}
}

func TestImportReusesModelsAcrossCollections(t *testing.T) {
	store := &libraryStore{}
	store.setDirectory(t.TempDir())
	importLinks := func(name, links string, replace bool) library {
		t.Helper()
		draft := importDraft{Name: name, Links: links, Replace: replace}
		models, issue := parseImport(draft)
		if issue != nil {
			t.Fatalf("parse import: %+v", issue)
		}
		lib, issue, err := store.update("alice", draft, models)
		if issue != nil || err != nil {
			t.Fatalf("store import: %+v, %v", issue, err)
		}
		return lib
	}
	importLinks("Ideas", "https://www.printables.com/model/42", false)
	importLinks("ideas", "https://www.printables.com/model/42-test-model\nhttps://printables.com/model/42\nhttps://printables.com/model/43", false)
	lib := importLinks("Workshop", "https://printables.com/model/42", false)
	if len(lib.Models) != 2 || len(lib.Collections) != 2 || !slices.Equal(lib.Collections[0].Models, []string{"42", "43"}) || lib.Models["42"].Title != "test model" {
		t.Fatalf("unexpected library: %+v", lib)
	}
	lib = importLinks("Ideas", "", true)
	if len(lib.Collections[0].Models) != 0 || len(lib.Models) != 1 || lib.Models["42"].ID != "42" {
		t.Fatalf("replacement removed the wrong models: %+v", lib)
	}
	other, err := store.read("bob")
	if err != nil || len(other.Collections) != 0 || len(other.Models) != 0 {
		t.Fatalf("catalogue leaked to another principal: %+v, %v", other, err)
	}
}

func TestImportRefusesInvalidLineWithoutSaving(t *testing.T) {
	store := &libraryStore{}
	store.setDirectory(t.TempDir())
	server := server{store: store}
	serve := routesapi.Serve(server.routes())
	body := `{"name":"Ideas","links":"https://www.printables.com/model/42\n\nhttps://example.com/model/43","replace":false}`
	request, err := json.Marshal(routesapi.Request{Method: "POST", Path: "/imports", Principal: "alice", Body: []byte(body)})
	if err != nil {
		t.Fatal(err)
	}
	value, err := serve(t.Context(), wirerpc.Call{Params: request})
	if err != nil {
		t.Fatal(err)
	}
	response := value.(routesapi.Response)
	if response.Status != 400 || !strings.Contains(string(response.Body), `"line":3`) {
		t.Fatalf("unexpected response: %s (%d)", response.Body, response.Status)
	}
	lib, err := store.read("alice")
	if err != nil || len(lib.Collections) != 0 {
		t.Fatalf("invalid import changed the catalogue: %+v, %v", lib, err)
	}
}

type partsFake struct {
	created int
	applied bool
	denied  bool
}

func (f *partsFake) Call(_ context.Context, req routesapi.CallParams) (routesapi.Response, error) {
	if req.Principal != "alice" && req.Principal != "bob" {
		return routesapi.Response{}, routesapi.ErrCallDenied
	}
	if f.denied {
		return routesapi.Response{}, routesapi.ErrCallDenied
	}
	if req.Method == http.MethodPost {
		if !strings.Contains(string(req.Body), `"printables-42"`) {
			return routesapi.Response{Status: 400}, nil
		}
		f.applied = true
		f.created++
		return routesapi.Response{Status: 201, Body: []byte(`{"part":{"id":12,"folder":0}}`)}, nil
	}
	query, _ := url.ParseQuery(req.Query)
	if f.applied && (query.Get("tag") == "printables-42" || query.Get("q") == "printables-") {
		return routesapi.Response{Status: 200, Body: []byte(`{"matched":1,"parts":[{"id":12,"folder":0,"tags":["printables-42"]}]}`)}, nil
	}
	return routesapi.Response{Status: 200, Body: []byte(`{"matched":0,"parts":[]}`)}, nil
}

func TestSaveDeduplicatesConcurrentRequests(t *testing.T) {
	fake := &partsFake{}
	client := &partsClient{call: fake}
	item, _ := parseModel("https://www.printables.com/model/42")
	var work sync.WaitGroup
	for _, principal := range []string{"alice", "bob"} {
		work.Go(func() {
			result, issue := client.save(t.Context(), principal, item)
			if issue != nil || result.Part.ID != 12 {
				t.Errorf("save yielded %+v, %+v", result, issue)
			}
		})
	}
	work.Wait()
	if fake.created != 1 {
		t.Fatalf("created %d Parts entries", fake.created)
	}
	links, issue := client.links(t.Context(), "alice", map[string]model{"42": item})
	if issue != nil || links["42"].ID != 12 {
		t.Fatalf("parts links: %+v, %+v", links, issue)
	}
	fake.denied = true
	if _, issue := client.save(t.Context(), "bob", item); issue == nil || issue.Status != 403 {
		t.Fatalf("expected the signed-in user's access rules, got %+v", issue)
	}
}

func TestPublishedOpenAPI(t *testing.T) {
	fragment, err := routesapi.ParseFragment(openAPI)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(fragment.Paths(), []string{"/collection-preview", "/imports", "/library", "/models/{id}/details", "/models/{id}/part", "/models/{id}/prepare-print", "/models/{id}/print-options", "/models/{id}/save", "/parts-links", "/print-jobs/{job}", "/profile-import", "/profile-preview", "/thumbnails"}) {
		t.Fatalf("unexpected API paths: %v", fragment.Paths())
	}
}

func TestLocaleFilesAreFlatAndHaveMatchingKeys(t *testing.T) {
	read := func(locale string) map[string]string {
		t.Helper()
		data, err := os.ReadFile("ui/src/locales/" + locale + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var messages map[string]string
		if err := json.Unmarshal(data, &messages); err != nil {
			t.Fatalf("Connect expects a flat dictionary for %s: %v", locale, err)
		}
		return messages
	}
	base := read("en")
	placeholder := regexp.MustCompile(`\{[a-zA-Z0-9_]+\}`)
	for _, locale := range []string{"pl", "cs", "de"} {
		t.Run(locale, func(t *testing.T) {
			messages := read(locale)
			if len(base) != len(messages) {
				t.Errorf("catalogue has %d keys, expected %d", len(messages), len(base))
			}
			for key, source := range base {
				translated := messages[key]
				if strings.TrimSpace(translated) == "" {
					t.Errorf("missing translation for %q", key)
					continue
				}
				want := placeholder.FindAllString(source, -1)
				got := placeholder.FindAllString(translated, -1)
				slices.Sort(want)
				slices.Sort(got)
				if !slices.Equal(want, got) {
					t.Errorf("%q placeholders = %v, want %v", key, got, want)
				}
			}
		})
	}
}

func TestCollectionSourceLinksAnExistingCollection(t *testing.T) {
	lib := emptyLibrary()
	item, _ := parseModel("https://printables.com/model/42")
	if issue := lib.importModels(importDraft{Name: "Workshop"}, []model{item}); issue != nil {
		t.Fatal(issue)
	}
	source, id := collectionSource("https://printables.com/@profile/collections/13/?utm_source=share")
	if source != "https://www.printables.com/@profile/collections/13" || id != "13" {
		t.Fatalf("unexpected collection source %q (%q)", source, id)
	}
	if issue := lib.importModels(importDraft{Name: "Workshop", Source: source}, []model{item}); issue != nil {
		t.Fatal(issue)
	}
	if issue := lib.importModels(importDraft{Name: "Renamed", Source: "https://www.printables.com/@new-profile/collections/13", Replace: true}, nil); issue != nil {
		t.Fatal(issue)
	}
	if len(lib.Collections) != 1 || lib.Collections[0].Name != "Workshop" || len(lib.Models) != 0 {
		t.Fatalf("source update created a duplicate or left models: %+v", lib)
	}
	if issue := lib.importModels(importDraft{Name: "Workshop", Source: "https://www.printables.com/@profile/collections/14"}, nil); issue == nil || issue.Code != "collection_name_taken" {
		t.Fatalf("different source was merged: %+v", issue)
	}
	for _, invalid := range []string{"https://printables.com.evil.example/@profile/collections/13", "https://printables.com/@profile/collections", "https://printables.com/@profile%2fcollections%2f13"} {
		if url, _ := collectionSource(invalid); url != "" {
			t.Errorf("accepted %q", invalid)
		}
	}
}
