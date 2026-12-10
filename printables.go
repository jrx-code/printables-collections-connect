package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const (
	printablesAPI     = "https://api.printables.com/graphql/"
	maxPageBytes      = 256 << 10
	maxPagesForImport = 6
	collectionQuery   = `query CollectionPreview($id: ID!, $cursor: String) {
  collection(id: $id) { id name }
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
			ID   string `json:"id"`
			Name string `json:"name"`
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
	body, err := json.Marshal(struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables"`
	}{query, variables})
	if err != nil {
		return problem(500, "internal")
	}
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
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
		return problem(404, "printables_unavailable")
	}
	if res.StatusCode != http.StatusOK {
		return problem(502, "printables_failed")
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxPageBytes+1))
	if err != nil || len(data) > maxPageBytes || json.Unmarshal(data, response) != nil {
		return problem(502, "printables_failed")
	}
	return nil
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
	address, id := collectionSource(rawURL)
	if id == "" {
		return collectionPreview{}, problem(400, "invalid_source")
	}
	ctx, cancel := context.WithTimeout(ctx, 22*time.Second)
	defer cancel()
	preview := collectionPreview{URL: address, Models: []string{}}
	models := map[string]bool{}
	seenCursors := map[string]bool{}
	cursor := ""
	for range maxPagesForImport {
		result, issue := c.page(ctx, id, cursor)
		if issue != nil {
			return collectionPreview{}, issue
		}
		preview.Name = result.Data.Collection.Name
		for _, row := range result.Data.Models.Items {
			if row.Print == nil || !modelID.MatchString(row.Print.ID) || models[row.Print.ID] {
				continue
			}
			if len(preview.Models) >= maxLinks {
				return collectionPreview{}, problem(409, "printables_limit")
			}
			models[row.Print.ID] = true
			link := fmt.Sprintf("https://www.printables.com/model/%s", row.Print.ID)
			if modelSlug.MatchString(row.Print.Slug) {
				link += "-" + row.Print.Slug
			}
			preview.Models = append(preview.Models, link)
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
	return collectionPreview{}, problem(409, "printables_limit")
}
