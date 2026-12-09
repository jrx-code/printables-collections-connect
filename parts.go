package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/prusa3d/prusa-connect/sdk/routesapi"
)

const (
	partsModule = "com.github.aux.prusa3d.parts"
	partsTag    = "printables"
	sourceTag   = "printables-"
	pageSize    = 100
	maxPages    = 100
)

type partsCaller interface {
	Call(context.Context, routesapi.CallParams) (routesapi.Response, error)
}

type partsClient struct {
	call partsCaller
	mu   sync.Mutex
}

type partLink struct {
	ID     int64 `json:"id"`
	Folder int64 `json:"folder"`
}

type partRow struct {
	partLink
	Tags []string `json:"tags"`
}

type partsPage struct {
	Parts   []partRow `json:"parts"`
	Matched int       `json:"matched"`
}

type savedPart struct {
	Part    partLink `json:"part"`
	Created bool     `json:"created"`
}

func (p *partsClient) request(ctx context.Context, principal, method string, query url.Values, body []byte, expected int, result any) *refusal {
	if principal == "" {
		return problem(403, "no_principal")
	}
	params := routesapi.CallParams{
		Module: partsModule, Principal: principal, Method: method, Path: "/parts",
		Query: query.Encode(), Body: body,
	}
	if body != nil {
		params.Headers = map[string][]string{"Content-Type": {"application/json"}}
	}
	reply, err := p.call.Call(ctx, params)
	switch {
	case errors.Is(err, routesapi.ErrCallNotDeclared), errors.Is(err, routesapi.ErrCallUnavailable):
		return problem(503, "parts_unavailable")
	case errors.Is(err, routesapi.ErrCallDenied), reply.Status == 401, reply.Status == 403:
		return problem(403, "parts_forbidden")
	case err != nil, reply.Status != expected:
		return problem(502, "parts_failed")
	}
	if err := json.Unmarshal(reply.Body, result); err != nil {
		return problem(502, "parts_failed")
	}
	return nil
}

func (p *partsClient) links(ctx context.Context, principal string, models map[string]model) (map[string]partLink, *refusal) {
	links := map[string]partLink{}
	if len(models) == 0 {
		return links, nil
	}
	query := url.Values{"q": {sourceTag}, "limit": {strconv.Itoa(pageSize)}}
	for offset := 0; offset < maxPages*pageSize; offset += pageSize {
		query.Set("offset", strconv.Itoa(offset))
		var page partsPage
		if issue := p.request(ctx, principal, http.MethodGet, query, nil, http.StatusOK, &page); issue != nil {
			return nil, issue
		}
		for _, row := range page.Parts {
			for _, tag := range row.Tags {
				id, tagged := strings.CutPrefix(tag, sourceTag)
				_, imported := models[id]
				if old := links[id]; tagged && imported && row.ID > 0 && (old.ID == 0 || row.ID < old.ID) {
					links[id] = row.partLink
				}
			}
		}
		if offset+len(page.Parts) >= page.Matched || len(page.Parts) < pageSize {
			return links, nil
		}
	}
	return nil, problem(502, "parts_failed")
}

func (p *partsClient) save(ctx context.Context, principal string, item model) (savedPart, *refusal) {
	// Parts creates fresh numeric IDs on every POST. Serialize the tag lookup
	// and write so two people clicking at the same time reuse one entry.
	p.mu.Lock()
	defer p.mu.Unlock()
	if ctx.Err() != nil {
		return savedPart{}, problem(502, "parts_failed")
	}
	tag := sourceTag + item.ID
	query := url.Values{"tag": {tag}, "limit": {"2"}}
	var page partsPage
	if issue := p.request(ctx, principal, http.MethodGet, query, nil, http.StatusOK, &page); issue != nil {
		return savedPart{}, issue
	}
	if page.Matched > 1 {
		return savedPart{}, problem(409, "duplicate_parts")
	}
	if len(page.Parts) != 0 {
		if page.Parts[0].ID <= 0 {
			return savedPart{}, problem(502, "parts_failed")
		}
		return savedPart{Part: page.Parts[0].partLink}, nil
	}
	body, err := json.Marshal(struct {
		Name        string   `json:"name"`
		Summary     string   `json:"summary"`
		Description string   `json:"description"`
		Tags        []string `json:"tags"`
	}{
		Name: partTitle(item), Summary: "Printables model " + item.ID,
		Description: item.URL, Tags: []string{partsTag, tag},
	})
	if err != nil {
		return savedPart{}, problem(500, "internal")
	}
	var answer struct {
		Part partLink `json:"part"`
	}
	if issue := p.request(ctx, principal, http.MethodPost, nil, body, http.StatusCreated, &answer); issue != nil {
		return savedPart{}, issue
	}
	if answer.Part.ID <= 0 {
		return savedPart{}, problem(502, "parts_failed")
	}
	return savedPart{Part: answer.Part, Created: true}, nil
}
