package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type publicUser struct {
	ID             string
	Handle         string
	PublicUsername string
	AvatarFilePath string
}
type profileRow struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"count"`
	Image string `json:"image"`
}
type profilePreview struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Handle      string       `json:"handle"`
	Avatar      string       `json:"avatar"`
	Collections []profileRow `json:"collections"`
}

var validHandle = regexp.MustCompile(`^[A-Za-z0-9._-]{1,120}$`)
var profilePath = regexp.MustCompile(`^/@([A-Za-z0-9._-]{1,120})(?:/collections|/models)?/?$`)

func profileInput(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if modelID.MatchString(raw) {
		return raw, true
	}
	if u, err := url.Parse(raw); err == nil && u.Scheme == "https" && u.User == nil && (strings.EqualFold(u.Host, "www.printables.com") || strings.EqualFold(u.Host, "printables.com")) && u.RawPath == "" {
		if m := profilePath.FindStringSubmatch(u.Path); m != nil {
			return m[1], false
		}
	}
	if h := strings.TrimPrefix(raw, "@"); validHandle.MatchString(h) {
		return h, false
	}
	return "", false
}

func (c printablesClient) profile(ctx context.Context, raw string) (profilePreview, *refusal) {
	var out profilePreview
	key, numeric := profileInput(raw)
	if key == "" {
		return out, problem(400, "invalid_profile")
	}
	id := key
	if !numeric {
		var result struct {
			Errors []json.RawMessage
			Data   struct{ SearchUsers2 *struct{ Items []publicUser } }
		}
		if issue := c.graphql(ctx, `query Lookup($q:String!){searchUsers2(query:$q,limit:50){items{id handle}}}`, map[string]any{"q": key}, &result); issue != nil {
			return out, issue
		}
		if len(result.Errors) > 0 || result.Data.SearchUsers2 == nil {
			return out, problem(502, "printables_failed")
		}
		id = ""
		for _, u := range result.Data.SearchUsers2.Items {
			if strings.EqualFold(u.Handle, key) && modelID.MatchString(u.ID) {
				if id != "" && id != u.ID {
					return out, problem(404, "profile_missing")
				}
				id = u.ID
			}
		}
		if id == "" {
			return out, problem(404, "profile_missing")
		}
	}
	var r struct {
		Errors []json.RawMessage
		Data   struct {
			User            *publicUser
			UserCollections []struct {
				ID, Name     string
				Private      *bool
				PrintsCount  int
				User         publicUser
				Thumbnails11 []struct {
					NSFW  bool
					Image struct{ FilePath string }
				}
			}
		}
	}
	if issue := c.query(ctx, `query PublicProfile($id:ID!){
 user(id:$id){id handle publicUsername avatarFilePath}
 userCollections(userId:$id){id name private printsCount user{id} thumbnails11{nsfw image{filePath}}}
 }`, map[string]any{"id": id}, &r, 4<<20); issue != nil {
		return out, issue
	}
	u := r.Data.User
	if len(r.Errors) > 0 || r.Data.UserCollections == nil {
		return out, problem(502, "printables_failed")
	}
	if u == nil || u.ID != id || !validHandle.MatchString(u.Handle) || (!numeric && !strings.EqualFold(key, u.Handle)) {
		return out, problem(404, "profile_missing")
	}
	out = profilePreview{ID: id, Handle: u.Handle, Name: u.PublicUsername, Collections: []profileRow{}}
	if regexp.MustCompile(`^media/auth/avatars/[a-zA-Z0-9_-]+/[a-zA-Z0-9_-]+\.(jpg|png|jpeg|webp)$`).MatchString(u.AvatarFilePath) {
		out.Avatar = "https://media.printables.com/" + u.AvatarFilePath
	}
	seen := map[string]bool{}
	for _, item := range r.Data.UserCollections {
		if item.Private == nil || *item.Private || item.User.ID != id || seen[item.ID] || !modelID.MatchString(item.ID) || item.PrintsCount < 0 {
			continue
		}
		seen[item.ID] = true
		row := profileRow{ID: item.ID, Name: item.Name, Count: item.PrintsCount}
		for _, img := range item.Thumbnails11 {
			if !img.NSFW {
				row.Image = thumbnailURL(img.Image.FilePath)
				if row.Image != "" {
					break
				}
			}
		}
		out.Collections = append(out.Collections, row)
	}
	return out, nil
}

func (s *server) previewProfile(w http.ResponseWriter, r *http.Request, _ string) {
	var body struct {
		Profile string `json:"profile"`
	}
	if !decodePrint(w, r, &body) {
		return
	}
	profile, issue := s.printables.profile(r.Context(), body.Profile)
	if issue != nil {
		refuse(w, issue)
		return
	}
	answer(w, 200, profile)
}

// One atomic merge per source. Recheck names under the store lock, even after a retry.
func (s *libraryStore) mergeSource(principal string, preview collectionPreview) (library, *refusal, error) {
	models := make([]model, 0, len(preview.Models))
	for _, link := range preview.Models {
		item, ok := parseModel(link)
		if !ok {
			return library{}, problem(502, "printables_failed"), nil
		}
		models = append(models, item)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	lib, err := s.load(principal)
	if err != nil {
		return library{}, nil, err
	}
	_, id := collectionSource(preview.URL)
	if id == "" {
		return library{}, problem(400, "invalid_source"), nil
	}
	base := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, preview.Name))
	if base == "" {
		base = id
	}

	name := base
	for i := 0; ; i++ {
		suffix := ""
		if i > 0 {
			suffix = fmt.Sprintf(" (%s-%d)", id, i)
		}
		for len(base)+len(suffix) > 100 {
			_, size := utf8.DecodeLastRuneInString(base)
			base = base[:len(base)-size]
		}
		name = strings.TrimSpace(base) + suffix
		if !slices.ContainsFunc(lib.Collections, func(c collection) bool { return strings.EqualFold(c.Name, name) }) {
			break
		}
	}
	if issue := lib.importModels(importDraft{Name: name, Source: preview.URL}, models); issue != nil {
		return library{}, issue, nil
	}
	return lib, nil, s.save(principal, lib)
}
func (s *server) importProfile(w http.ResponseWriter, r *http.Request, principal string) {
	var body struct {
		Handle string `json:"handle"`
		ID     string `json:"id"`
	}
	if !decodePrint(w, r, &body) {
		return
	}
	if !validHandle.MatchString(body.Handle) || !modelID.MatchString(body.ID) {
		refuse(w, problem(400, "invalid_profile"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	preview, issue := s.printables.readCollection(ctx, profileSource(body.Handle, body.ID), body.Handle, maxEntries)
	if issue != nil {
		refuse(w, issue)
		return
	}
	if ctx.Err() != nil {
		return
	}
	lib, issue, err := s.store.mergeSource(principal, preview)
	if err != nil {
		failStore(w, err)
		return
	}
	if issue != nil {
		refuse(w, issue)
		return
	}
	answer(w, 200, lib)
}
