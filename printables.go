package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	printablesAPI = "https://api.printables.com/graphql/"
	maxPageBytes  = 256 << 10

	collectionQuery = `query CollectionPreview($id: ID!, $cursor: String) {
  collection(id: $id) { id name private user {handle} }
  moreCollectionModels(collectionId: $id, limit: 50, cursor: $cursor, includeDeleted: false) {
    cursor
    items { print { id slug } }
  }
}`
)

var modelID = regexp.MustCompile(`^[1-9][0-9]{0,15}$`)
var modelSlug = regexp.MustCompile(`^[A-Za-z0-9-]{1,300}$`)

type printablesClient struct {
	client   *http.Client
	endpoint string
}

func newPrintablesClient() printablesClient {
	return printablesClient{
		client: &http.Client{Timeout: 7 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
		endpoint: printablesAPI,
	}
}

type collectionPreview struct {
	Name   string   `json:"name"`
	URL    string   `json:"url"`
	Models []string `json:"models"`
}

type publicCollectionPage struct {
	Errors []json.RawMessage `json:"errors"`
	Data   struct {
		Collection *struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			Private *bool
			User    publicUser
		} `json:"collection"`
		Models *struct {
			Cursor string `json:"cursor"`
			Items  []struct {
				Print *struct {
					ID   string `json:"id"`
					Slug string `json:"slug"`
				} `json:"print"`
			} `json:"items"`
		} `json:"moreCollectionModels"`
	} `json:"data"`
}

func (c printablesClient) graphql(ctx context.Context, query string, variables map[string]any, response any) *refusal {
	return c.query(ctx, query, variables, response, maxPageBytes)
}

// All Printables operations here are reads. Retry transient upstream failures
// once, never replay a local write or ignore a longer Retry-After.
func (c printablesClient) query(ctx context.Context, query string, variables map[string]any, response any, limit int) *refusal {
	body, err := json.Marshal(struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables"`
	}{query, variables})
	if err != nil {
		return problem(500, "internal")
	}
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
		if err != nil {
			return problem(500, "internal")
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "JI-Collections/"+string(version))
		res, err := c.client.Do(req)
		if err != nil {
			return problem(502, "printables_failed")
		}
		if attempt == 0 && (res.StatusCode == 429 || res.StatusCode == 502 || res.StatusCode == 503 || res.StatusCode == 504) {
			res.Body.Close()
			wait := time.Second
			if value := res.Header.Get("Retry-After"); value != "" {
				seconds, err := strconv.Atoi(value)
				if err != nil || seconds > 5 || seconds < 0 {
					return problem(502, "printables_failed")
				}
				wait = time.Duration(seconds) * time.Second
			}
			select {
			case <-ctx.Done():
				return problem(502, "printables_failed")
			case <-time.After(wait):
				continue
			}
		}
		defer res.Body.Close()
		if res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
			return problem(404, "printables_unavailable")
		}
		if res.StatusCode != http.StatusOK {
			return problem(502, "printables_failed")
		}
		data, err := io.ReadAll(io.LimitReader(res.Body, int64(limit+1)))
		if err != nil || len(data) > limit || json.Unmarshal(data, response) != nil {
			return problem(502, "printables_failed")
		}
		return nil
	}
}

func (c printablesClient) page(ctx context.Context, id, cursor string) (publicCollectionPage, *refusal) {
	var response publicCollectionPage
	variables := map[string]any{"id": id, "cursor": nil}
	if cursor != "" {
		variables["cursor"] = cursor
	}
	if issue := c.graphql(ctx, collectionQuery, variables, &response); issue != nil {
		return response, issue
	}
	if response.Data.Collection == nil {
		return response, problem(404, "printables_unavailable")
	}
	if len(response.Errors) > 0 || response.Data.Models == nil || response.Data.Collection.ID != id || strings.TrimSpace(response.Data.Collection.Name) == "" {
		return response, problem(502, "printables_failed")
	}
	return response, nil
}

func (c printablesClient) preview(ctx context.Context, rawURL string) (collectionPreview, *refusal) {
	ctx, cancel := context.WithTimeout(ctx, 22*time.Second)
	defer cancel()
	return c.readCollection(ctx, rawURL, "", maxLinks)
}
func (c printablesClient) readCollection(ctx context.Context, rawURL, handle string, limit int) (collectionPreview, *refusal) {
	address, id := collectionSource(rawURL)
	if id == "" {
		return collectionPreview{}, problem(400, "invalid_source")
	}
	preview := collectionPreview{URL: address, Models: []string{}}
	models := map[string]bool{}
	seenCursors := map[string]bool{}
	cursor := ""
	for range limit/50 + 2 {
		result, issue := c.page(ctx, id, cursor)
		if issue != nil {
			return collectionPreview{}, issue
		}
		owner := result.Data.Collection
		if handle != "" && (result.Data.Models.Items == nil || owner.Private == nil || *owner.Private || owner.User.Handle != handle) {
			return collectionPreview{}, problem(404, "printables_unavailable")
		}
		preview.Name = result.Data.Collection.Name
		for _, row := range result.Data.Models.Items {
			if row.Print == nil || !modelID.MatchString(row.Print.ID) || models[row.Print.ID] {
				continue
			}
			if len(preview.Models) >= limit {
				if handle != "" {
					return collectionPreview{}, problem(409, "library_limit")
				}
				return collectionPreview{}, problem(409, "printables_limit")
			}
			models[row.Print.ID] = true
			slug := ""
			if modelSlug.MatchString(row.Print.Slug) {
				slug = row.Print.Slug
			}
			preview.Models = append(preview.Models, modelLink(row.Print.ID, slug))
		}
		cursor = result.Data.Models.Cursor
		if cursor == "" {
			return preview, nil
		}
		if len(cursor) > 2048 || seenCursors[cursor] {
			return collectionPreview{}, problem(502, "printables_failed")
		}
		seenCursors[cursor] = true
	}
	if handle != "" {
		return collectionPreview{}, problem(409, "library_limit")
	}
	return collectionPreview{}, problem(409, "printables_limit")
}
