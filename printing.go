package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/prusa3d/prusa-connect/sdk/deviceapi"
	"github.com/prusa3d/prusa-connect/sdk/routesapi"
	"github.com/prusa3d/prusa-connect/sdk/storageapi"
)

const slicingModule = "com.github.aux.prusa3d.server-slicing"
const queueModule = "com.github.aux.prusa3d.simple-queue"
const printFolder = "JI-Collections"
const incomingFolder = printFolder + "/incoming"

var printID = regexp.MustCompile(`^[a-f0-9]{32}$`)

type printService struct {
	settings printSettings
	scratch  string
	routes   partsCaller
	devices  *deviceapi.Client
	files    *storageapi.Client
	prepare  sync.Mutex
	mu       sync.Mutex
	drafts   map[string]printDraft
}

type printerTool struct {
	Number   int     `json:"number"`
	Nozzle   float64 `json:"nozzle"`
	Material string  `json:"material"`
	Color    string  `json:"color,omitempty"`
}

type printTarget struct {
	ID    string        `json:"id"`
	Name  string        `json:"name"`
	Tools []printerTool `json:"tools"`
}

type printInput struct {
	Device     string `json:"device"`
	Tool       int    `json:"tool"`
	Material   string `json:"material"`
	Brand      string `json:"brand"`
	Preset     string `json:"preset"`
	Plate      string `json:"plate"`
	File       string `json:"file"`
	Upload     string `json:"upload,omitempty"`
	UploadName string `json:"upload_name,omitempty"`
}

type slicedFile struct {
	Storage string  `json:"storage"`
	Path    string  `json:"path"`
	Seconds int     `json:"estimated_seconds,omitempty"`
	Grams   float64 `json:"filament_g,omitempty"`
}

type printEstimate struct {
	File     string    `json:"file,omitempty"`
	Name     string    `json:"name,omitempty"`
	Seconds  int       `json:"seconds"`
	Grams    float64   `json:"grams"`
	Nozzle   float64   `json:"nozzle"`
	Tool     int       `json:"tool"`
	Material string    `json:"material"`
	Brand    string    `json:"brand"`
	Preset   string    `json:"preset"`
	Plate    string    `json:"plate"`
	Date     time.Time `json:"date"`
}

type sliceState struct {
	Estimate *printEstimate `json:"estimate,omitempty"`
	ID       string         `json:"id"`
	State    string         `json:"state"`
	Progress int            `json:"progress"`
	Result   *slicedFile    `json:"result,omitempty"`
	Ready    bool           `json:"ready"`
	Sent     bool           `json:"sent"`
}

type printDraft struct {
	model     string
	filename  string
	estimated bool
	owner     string
	choice    printInput
	tool      printerTool
	created   time.Time
	output    string
	sent      bool
}

func (p *printService) configured() bool {
	return p != nil && p.settings.Binary != "" && p.settings.Profiles != "" && p.settings.Storage != ""
}

func (p *printService) call(ctx context.Context, owner, module, method, route string, body, result any) *refusal {
	params := routesapi.CallParams{Module: module, Principal: owner, Method: method, Path: route}
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return problem(500, "internal")
		}
		params.Body = data
		params.Headers = map[string][]string{"Content-Type": {"application/json"}}
	}
	reply, err := p.routes.Call(ctx, params)
	switch {
	case errors.Is(err, routesapi.ErrCallNotDeclared), errors.Is(err, routesapi.ErrCallUnavailable):
		return problem(503, "slicing_unavailable")
	case errors.Is(err, routesapi.ErrCallDenied), reply.Status == 401, reply.Status == 403:
		return problem(403, "permission")
	case err != nil || reply.Status < 200 || reply.Status >= 300:
		log.Printf("printing: %s %s returned %d (%v)", module, method, reply.Status, err)
		return problem(502, "slicing_failed")
	case result != nil && json.Unmarshal(reply.Body, result) != nil:
		return problem(502, "slicing_failed")
	default:
		return nil
	}
}

func value[T any](state map[string]json.RawMessage, key string) T {
	var v T
	_ = json.Unmarshal(state[key], &v)
	return v
}

func targetDevice(d deviceapi.Device) (printTarget, bool) {
	t := printTarget{ID: d.ID, Name: d.Name, Tools: []printerTool{}}
	// The shipped setup is the operator's 4-tool CORE One/+ INDX HF0.4 preset.
	if !d.Connected || d.Retired || value[int](d.State, "/tool_count") < 4 ||
		!strings.EqualFold(strings.ReplaceAll(d.Model, "_", ""), "COREONEINDX") || !slices.Contains(d.Capabilities, "core.command.start_print#tool_mapping") {
		return t, false
	}
	for i := range 4 {
		prefix := fmt.Sprintf("/tools/%d", i)
		if !value[bool](d.State, prefix+"/enabled") {
			continue
		}
		const material = "/material_package_instance/package/material/"
		t.Tools = append(t.Tools, printerTool{
			Number: i + 1, Nozzle: value[float64](d.State, prefix+"/features/nozzle_diameter"),
			Material: value[string](d.State, prefix+material+"abbreviation"),
			Color:    value[string](d.State, prefix+material+"primary_color/color_rgba"),
		})
	}
	return t, true
}

func (p *printService) validateTool(ctx context.Context, owner string, in printInput) (deviceapi.Device, printerTool, *refusal) {
	d, err := p.devices.Get(ctx, deviceapi.GetParams{Principal: owner, ID: in.Device})
	if err != nil {
		return d, printerTool{}, problem(409, "tool_changed")
	}
	t, ok := targetDevice(d)
	i := slices.IndexFunc(t.Tools, func(t printerTool) bool { return t.Number == in.Tool })
	if !ok || i < 0 || t.Tools[i].Nozzle != 0.4 ||
		!strings.EqualFold(t.Tools[i].Material, in.Material) {
		return d, printerTool{}, problem(409, "tool_changed")
	}
	return d, t.Tools[i], nil
}

func (p *printService) options(ctx context.Context, owner string) ([]printTarget, *refusal) {
	var targets = []printTarget{}
	for offset := 0; offset < 1000; {
		page, err := p.devices.List(ctx, deviceapi.ListParams{Principal: owner, Limit: 100, Offset: offset})
		if err != nil {
			return nil, problem(503, "slicing_unavailable")
		}
		for _, device := range page.Items {
			if target, ok := targetDevice(device); ok {
				targets = append(targets, target)
			}
		}
		offset += len(page.Items)
		if offset >= page.Total || len(page.Items) == 0 {
			break
		}
	}
	return targets, nil
}

func (p *printService) readUpload(ctx context.Context, owner, upload, ext string, dst *os.File) *refusal {
	if !strings.HasSuffix(upload, ext) || !printID.MatchString(strings.TrimSuffix(upload, ext)) {
		return problem(400, "bad_request")
	}
	src := path.Join(incomingFolder, upload)
	info, err := p.files.Stat(ctx, storageapi.StatParams{Principal: owner, Storage: p.settings.Storage, Path: src})
	if err != nil || info.Size <= 0 || info.Size > maxModelBytes {
		return problem(400, "invalid_model_file")
	}
	buf := make([]byte, storageapi.MaxFetchBytes)
	for offset := int64(0); offset < info.Size; {
		length := min(len(buf), int(info.Size-offset))
		n, err := p.files.Fetch(ctx, storageapi.FetchParams{
			Principal: owner, Storage: p.settings.Storage, Path: src, Offset: offset, Length: length,
		}, buf[:length])
		if err != nil || n <= 0 {
			return problem(400, "invalid_model_file")
		}
		if _, err := dst.Write(buf[:n]); err != nil {
			return problem(500, "internal")
		}
		offset += int64(n)
	}
	return nil
}

func (p *printService) remember(job sliceState, draft printDraft) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.drafts == nil {
		p.drafts = make(map[string]printDraft)
	}
	for id, existing := range p.drafts {
		if time.Since(existing.created) > 2*time.Hour {
			delete(p.drafts, id)
		}
	}
	p.drafts[job.ID] = draft
}

func decodePrint(w http.ResponseWriter, r *http.Request, input any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(input) != nil || decoder.Decode(new(any)) != io.EOF {
		refuse(w, problem(400, "bad_request"))
		return false
	}
	return true
}
