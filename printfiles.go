package main

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"slices"
	"strings"
	"time"
)

const maxModelBytes = 32 << 20

type printableFile struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Size int64  `json:"fileSize"`
}

func modelExtension(name string) string {
	switch ext := strings.ToLower(path.Ext(name)); ext {
	case ".stl", ".3mf":
		return ext
	default:
		return ""
	}
}

type modelDetails struct {
	Name    string          `json:"name"`
	Summary string          `json:"summary"`
	Author  string          `json:"author"`
	License string          `json:"license"`
	Files   []printableFile `json:"files"`
}

func (c printablesClient) details(ctx context.Context, id string) (modelDetails, *refusal) {
	var response struct {
		Data struct {
			Print *struct {
				ID      string          `json:"id"`
				Name    string          `json:"name"`
				Summary string          `json:"summary"`
				Files   []printableFile `json:"stls"`
				User    struct {
					Name string `json:"publicUsername"`
				} `json:"user"`
				License struct {
					Name string `json:"name"`
				} `json:"license"`
			} `json:"print"`
		} `json:"data"`
	}
	const query = `query ModelDetails($id: ID!) {
		print(id: $id) { id name summary user { publicUsername } license { name } stls { id name fileSize } }
	}`
	if issue := c.graphql(ctx, query, map[string]any{"id": id}, &response); issue != nil {
		return modelDetails{}, issue
	}
	print := response.Data.Print
	if print == nil || print.ID != id {
		return modelDetails{}, problem(404, "printables_unavailable")
	}
	result := modelDetails{Name: print.Name, Summary: strings.TrimSpace(print.Summary),
		Author: print.User.Name, License: print.License.Name, Files: []printableFile{}}
	for _, file := range print.Files {
		if modelID.MatchString(file.ID) && modelExtension(file.Name) != "" && file.Size > 0 {
			result.Files = append(result.Files, file)
		}
	}
	return result, nil
}

func (c printablesClient) files(ctx context.Context, id string) ([]printableFile, *refusal) {
	details, issue := c.details(ctx, id)
	return slices.DeleteFunc(details.Files, func(file printableFile) bool { return file.Size > maxModelBytes }), issue
}

func (c printablesClient) download(ctx context.Context, id string, file printableFile, dst *os.File) *refusal {
	var response struct {
		Data struct {
			Download struct {
				OK     bool `json:"ok"`
				Output struct {
					Link string `json:"link"`
				} `json:"output"`
			} `json:"getDownloadLink"`
		} `json:"data"`
	}
	const query = `mutation ModelDownload($model: ID!, $file: ID!) {
		getDownloadLink(printId: $model, id: $file, fileType: stl, source: model_detail) { ok output { link } }
	}`
	if issue := c.graphql(ctx, query, map[string]any{"model": id, "file": file.ID}, &response); issue != nil {
		return issue
	}
	link := response.Data.Download.Output.Link
	address, err := url.Parse(link)
	if !response.Data.Download.OK || err != nil || address.Scheme != "https" || address.Host != "files.printables.com" ||
		address.User != nil || !strings.HasPrefix(address.Path, "/media/prints/") {
		return problem(409, "download_in_browser")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return problem(409, "download_in_browser")
	}
	client := *c.client
	client.Timeout = 25 * time.Second
	res, err := client.Do(req)
	if err != nil {
		return problem(409, "download_in_browser")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return problem(409, "download_in_browser")
	}
	written, err := io.Copy(dst, io.LimitReader(res.Body, maxModelBytes+1))
	if err != nil || written != file.Size {
		return problem(409, "download_in_browser")
	}
	return nil
}
