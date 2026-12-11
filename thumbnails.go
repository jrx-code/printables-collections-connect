package main

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"unicode"
)

const thumbnailBatchSize = 24
const printablesThumbnailBatchSize = 12

func (s *server) modelThumbnails(w http.ResponseWriter, r *http.Request, principal string) {
	var request struct {
		IDs []string `json:"ids"`
	}
	if !decodePrint(w, r, &request) {
		return
	}
	if len(request.IDs) == 0 || len(request.IDs) > thumbnailBatchSize {
		refuse(w, problem(400, "bad_request"))
		return
	}
	lib, err := s.store.read(principal)
	if err != nil {
		failStore(w, err)
		return
	}
	ids := make([]string, 0, len(request.IDs))
	for _, id := range request.IDs {
		if _, ok := lib.Models[id]; ok && modelID.MatchString(id) && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	images := make(map[string]string, len(ids))
	for batch := range slices.Chunk(ids, printablesThumbnailBatchSize) {
		resolved, issue := s.printables.thumbnails(r.Context(), batch)
		if issue != nil {
			refuse(w, issue)
			return
		}
		for id, thumbnail := range resolved {
			images[id] = thumbnail
		}
	}
	answer(w, http.StatusOK, images)
}

func (c printablesClient) thumbnails(ctx context.Context, ids []string) (map[string]string, *refusal) {
	images := make(map[string]string, len(ids))
	if len(ids) == 0 {
		return images, nil
	}
	var query strings.Builder
	query.WriteString("query ModelThumbnails {")
	for _, id := range ids {
		fmt.Fprintf(&query, `p%s: print(id: "%s") { image { filePath } }`, id, id)
	}
	query.WriteByte('}')
	var result struct {
		Data map[string]struct {
			Image struct {
				FilePath string `json:"filePath"`
			} `json:"image"`
		} `json:"data"`
	}
	if issue := c.graphql(ctx, query.String(), nil, &result); issue != nil {
		return nil, issue
	}
	if result.Data == nil {
		return nil, problem(502, "printables_failed")
	}
	for _, id := range ids {
		if thumbnail := thumbnailURL(result.Data["p"+id].Image.FilePath); thumbnail != "" {
			images[id] = thumbnail
		}
	}
	return images, nil
}

func thumbnailURL(source string) string {
	if len(source) > 1024 || !strings.HasPrefix(source, "media/prints/") ||
		path.Clean(source) != source || strings.ContainsAny(source, "\\?#%") ||
		strings.ContainsFunc(source, unicode.IsControl) {
		return ""
	}
	folder, filename := path.Split(source)
	ext := path.Ext(filename)
	format := strings.ToLower(strings.TrimPrefix(ext, "."))
	switch format {
	case "jpeg":
		format = "jpg"
	case "jpg", "png", "webp":
	default:
		return ""
	}
	out := url.URL{Scheme: "https", Host: "media.printables.com",
		Path: "/" + path.Join(folder, "thumbs/inside/320x240", format, strings.TrimSuffix(filename, ext)+".webp")}
	return out.String()
}
