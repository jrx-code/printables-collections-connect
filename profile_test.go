package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProfileLookup(t *testing.T) {
	for _, bad := range []string{"http://www.printables.com/@test", "https://user@printables.com/@test", "https://printables.com.evil/@test", "https://www.printables.com/@abc/collections/1", "https://www.printables.com/@abc%2Fcollections", "bad name"} {
		if v, _ := profileInput(bad); v != "" {
			t.Errorf("accepted %q", bad)
		}
	}
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Variables map[string]string }
		if json.NewDecoder(r.Body).Decode(&req) != nil || r.Header.Get("Cookie") != "" {
			w.WriteHeader(400)
			return
		}
		switch {
		case req.Variables["q"] != "":
			fmt.Fprint(w, `{"data":{"searchUsers2":{"items":[{"id":"99","handle":"maker2"},{"id":"16","handle":"Maker"}]}}}`)
		case req.Variables["id"] == "16":
			fmt.Fprint(w, `{"data":{"user":{"id":"16","handle":"Maker"},"userCollections":[
    {"id":"1","name":"Public","private":false,"printsCount":3,"user":{"id":"16"}},
    {"id":"1","name":"Duplicate","private":false,"user":{"id":"16"}},
    {"id":"2","name":"Private","private":true,"user":{"id":"16"}},
    {"id":"3","name":"Other","private":false,"user":{"id":"8"}}]}}`)
		default:
			fmt.Fprint(w, `{"data":{"user":null,"userCollections":[]}}`)
		}
	}))
	defer remote.Close()
	client := printablesClient{client: remote.Client(), endpoint: remote.URL}
	for _, key := range []string{"maker", "@Maker", "https://www.printables.com/@Maker/collections?from=test", "16"} {
		p, e := client.profile(t.Context(), key)
		if e != nil || len(p.Collections) != 1 || p.Collections[0].Count != 3 || p.Handle != "Maker" {
			t.Fatalf("profile %q: %+v %v", key, p, e)
		}
	}
	for _, key := range []string{"make", "123"} {
		if _, e := client.profile(t.Context(), key); e == nil || e.Code != "profile_missing" {
			t.Fatal("unmatched profile accepted")
		}
	}
}

func TestProfileMergePreservesLibrary(t *testing.T) {
	s := libraryStore{}
	s.setDirectory(t.TempDir())
	preview := collectionPreview{Name: "Test", URL: profileSource("maker", "1"), Models: []string{modelLink("4", "local")}}
	if _, e, err := s.update("a", importDraft{Name: "Test"}, []model{{ID: "3", Title: "Original"}}); err != nil || e != nil {
		t.Fatal(err, e)
	}
	merge := func() library {
		l, e, err := s.mergeSource("a", preview)
		if err != nil || e != nil {
			t.Fatal(err, e)
		}
		return l
	}
	a := merge()
	if len(a.Collections) != 2 || a.Collections[0].Source != "" || a.Collections[1].Name == "Test" {
		t.Fatal("local name collision")
	}
	preview.Name = "Renamed remotely"
	preview.Models = []string{modelLink("5", "second")}
	a = merge()
	if len(a.Collections) != 2 || len(a.Collections[1].Models) != 2 || a.Collections[1].Name == preview.Name {
		t.Fatal("overwrote local metadata")
	}
	preview.URL = profileSource("maker", "2")
	preview.Name = strings.Repeat("ą", 80)
	merge()
	a = merge()
	if len(a.Collections) != 3 || len(a.Models) != 3 || len(a.Collections[2].Name) > 100 || a.Collections[2].Models[0] != "5" {
		t.Fatal("membership or deduplication")
	}
	other, err := s.read("b")
	if err != nil || len(other.Collections) != 0 {
		t.Fatal("cross-account leak")
	}
}

func TestProfileRetryAndOwner(t *testing.T) {
	attempts := 0
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(429)
			return
		}
		fmt.Fprint(w, `{"data":{"collection":{"id":"1","name":"Public","private":false,"user":{"handle":"Maker"}},"moreCollectionModels":{"items":[],"cursor":null}}}`)
	}))
	defer remote.Close()
	c := printablesClient{client: remote.Client(), endpoint: remote.URL}
	for _, owner := range []string{"Maker", "Other"} {
		_, issue := c.readCollection(t.Context(), profileSource(owner, "1"), owner, maxEntries)
		if (issue == nil) != (owner == "Maker") {
			t.Fatal(owner, issue)
		}
	}
}
