package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestPreviewPrintablesPages(t *testing.T) {
	calls := make(chan string, 3)
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Variables struct {
				ID     string  `json:"id"`
				Cursor *string `json:"cursor"`
			} `json:"variables"`
		}
		if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&request) != nil || request.Variables.ID != "54487" || r.Header.Get("Cookie") != "" {
			w.WriteHeader(400)
			return
		}
		if request.Variables.Cursor == nil {
			calls <- "initial"
			_, _ = w.Write([]byte(`{"data":{"collection":{"id":"54487","name":"Original Prusa printable parts"},"moreCollectionModels":{"cursor":"next","items":[{"print":{"id":"100","slug":"model-a"}},{"print":null}]}}}`))
			return
		}
		calls <- *request.Variables.Cursor
		_, _ = w.Write([]byte(`{"data":{"collection":{"id":"54487","name":"Original Prusa printable parts"},"moreCollectionModels":{"cursor":"","items":[{"print":{"id":"100","slug":"model-a"}},{"print":{"id":"101","slug":"model-b"}}]}}}`))
	}))
	defer remote.Close()
	client := printablesClient{client: remote.Client(), endpoint: remote.URL}
	if _, issue := client.preview(t.Context(), "https://example.com/@owner/collections/54487"); issue == nil || issue.Code != "invalid_source" {
		t.Fatalf("bad source should fail before sending: %+v", issue)
	}
	preview, issue := client.preview(t.Context(), "https://printables.com/@Prusa3D/collections/54487?ref=web")
	if issue != nil || preview.Name != "Original Prusa printable parts" || preview.URL != "https://www.printables.com/@Prusa3D/collections/54487" {
		t.Fatalf("wrong preview: %+v, %+v", preview, issue)
	}
	want := []string{"https://www.printables.com/model/100-model-a", "https://www.printables.com/model/101-model-b"}
	if !slices.Equal(preview.Models, want) {
		t.Fatalf("models = %v, want %v", preview.Models, want)
	}
	if len(calls) != 2 || <-calls != "initial" || <-calls != "next" {
		t.Fatal("preview did not request exactly the two pages")
	}
}

func TestPreviewPrintablesRefusesPartialData(t *testing.T) {
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"errors":[{"message":"upstream failed"}],"data":{"collection":{"id":"42","name":"Collection"},"moreCollectionModels":{"cursor":"","items":[{"print":{"id":"100","slug":"incomplete"}}]}}}`))
	}))
	defer remote.Close()
	client := printablesClient{client: remote.Client(), endpoint: remote.URL}
	preview, issue := client.preview(t.Context(), "https://www.printables.com/@owner/collections/42")
	if issue == nil || issue.Code != "printables_failed" || len(preview.Models) != 0 {
		t.Fatalf("partial data was returned: %+v, %+v", preview, issue)
	}
}
