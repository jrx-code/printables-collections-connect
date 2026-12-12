package main

import (
	"crypto/rand"
	"encoding/hex"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/prusa3d/prusa-connect/sdk/deviceapi"
	"github.com/prusa3d/prusa-connect/sdk/storageapi"
)

func (s *server) printModel(w http.ResponseWriter, r *http.Request, owner string) (model, bool) {
	lib, err := s.store.read(owner)
	if err != nil {
		failStore(w, err)
		return model{}, false
	}
	record, ok := lib.Models[r.PathValue("id")]
	if !ok {
		refuse(w, problem(404, "model_missing"))
	}
	return record, ok
}

func (s *server) printOptions(w http.ResponseWriter, r *http.Request, owner string) {
	item, ok := s.printModel(w, r, owner)
	if !ok {
		return
	}
	p := s.printing
	if !p.configured() {
		refuse(w, problem(503, "slicing_unavailable"))
		return
	}
	var slicers struct {
		Installed []struct {
			Version string `json:"version"`
		} `json:"installed"`
	}
	if issue := p.call(r.Context(), owner, slicingModule, http.MethodGet, "/slicers", nil, &slicers); issue != nil {
		refuse(w, issue)
		return
	}
	if !slices.ContainsFunc(slicers.Installed, func(entry struct {
		Version string `json:"version"`
	}) bool {
		return entry.Version == "2.9.7"
	}) {
		refuse(w, problem(503, "slicing_unavailable"))
		return
	}
	files, issue := s.printables.files(r.Context(), item.ID)
	if issue != nil {
		refuse(w, issue)
		return
	}
	targets, issue := p.options(r.Context(), owner)
	if issue != nil {
		refuse(w, issue)
		return
	}
	answer(w, http.StatusOK, map[string]any{"files": files, "printers": targets, "storage": p.settings.Storage})
}

func (s *server) preparePrint(w http.ResponseWriter, r *http.Request, owner string) {
	item, ok := s.printModel(w, r, owner)
	if !ok {
		return
	}
	p := s.printing
	if !p.configured() {
		refuse(w, problem(503, "slicing_unavailable"))
		return
	}
	var input printInput
	if !decodePrint(w, r, &input) {
		return
	}
	profile := input.profileFile(p.settings.Profiles)
	if profile == "" || input.Device == "" || input.Tool < 1 || input.Tool > 4 ||
		(input.Upload == "" && !modelID.MatchString(input.File)) {
		refuse(w, problem(400, "bad_request"))
		return
	}
	_, tool, issue := p.validateTool(r.Context(), owner, input)
	if issue != nil {
		refuse(w, issue)
		return
	}
	if !p.prepare.TryLock() {
		refuse(w, problem(429, "slicing_busy"))
		return
	}
	defer p.prepare.Unlock()
	var selected printableFile
	ext := modelExtension(input.Upload)
	if input.Upload == "" {
		files, issue := s.printables.files(r.Context(), item.ID)
		if issue != nil {
			refuse(w, issue)
			return
		}
		index := slices.IndexFunc(files, func(f printableFile) bool { return f.ID == input.File })
		if index >= 0 {
			selected = files[index]
			ext = modelExtension(selected.Name)
		}
	}
	if ext == "" {
		refuse(w, problem(400, "invalid_model_file"))
		return
	}
	var nonce [16]byte
	rand.Read(nonce[:])
	id := hex.EncodeToString(nonce[:])
	work, err := os.MkdirTemp("", "ji-collection-")
	if err != nil {
		failStore(w, err)
		return
	}
	defer os.RemoveAll(work)
	inputPath := filepath.Join(work, "model"+ext)
	source, err := os.Create(inputPath)
	if err != nil {
		failStore(w, err)
		return
	}
	if input.Upload != "" {
		issue = p.readUpload(r.Context(), owner, input.Upload, ext, source)
	} else {
		issue = s.printables.download(r.Context(), item.ID, selected, source)
	}
	closeErr := source.Close()
	if issue != nil {
		refuse(w, issue)
		return
	}
	if closeErr != nil {
		failStore(w, closeErr)
		return
	}
	project := filepath.Join(work, "prepared.3mf")
	if err := p.settings.makeProject(r.Context(), inputPath, project, profile, tool.Number); err != nil {
		refuse(w, problem(422, "project_failed"))
		return
	}
	prepared, err := os.Open(project)
	if err != nil {
		failStore(w, err)
		return
	}
	defer prepared.Close()
	info, err := prepared.Stat()
	if err != nil || info.Size() == 0 {
		refuse(w, problem(422, "project_failed"))
		return
	}
	storage := p.settings.Storage
	sourcePath := path.Join(printFolder, "projects", id+".3mf")
	if _, err := p.files.Write(r.Context(), storageapi.WriteParams{
		Principal: owner, Storage: storage, Path: sourcePath, Size: info.Size(),
	}, prepared); err != nil {
		failStore(w, err)
		return
	}
	output := path.Join(printFolder, "prints", item.ID+"-T"+strconv.Itoa(tool.Number)+"-"+id[:12]+".bgcode")
	var job sliceState
	request := map[string]any{
		"source": map[string]string{"storage": storage, "path": sourcePath},
		"output": map[string]string{"storage": storage, "path": output},
		"format": "bgcode", "slicer": "2.9.7",
	}
	if issue := p.call(r.Context(), owner, slicingModule, http.MethodPost, "/jobs", request, &job); issue != nil {
		refuse(w, issue)
		return
	}
	if job.ID == "" {
		refuse(w, problem(502, "slicing_failed"))
		return
	}
	filename := selected.Name
	if input.Upload != "" {
		input.File = ""
		filename = path.Base(input.UploadName)
		if filename == "." || modelExtension(filename) != ext || strings.ContainsAny(filename, "\\") {
			filename = ""
		}
	}
	if len(filename) > 250 {
		filename = ""
	}
	p.remember(job, printDraft{owner: owner, model: item.ID, filename: filename,
		choice: input, tool: tool, created: time.Now(), output: output})
	answer(w, http.StatusAccepted, job)
}

func (in printInput) profileFile(dir string) string {
	if !slices.Contains([]string{"draft", "hq"}, in.Preset) ||
		!slices.Contains([]string{"standard", "cryogrip"}, in.Plate) ||
		!slices.Contains([]string{"generic", "prusament"}, in.Brand) ||
		!slices.Contains([]string{"PLA", "PETG"}, in.Material) {
		return ""
	}
	return filepath.Join(dir, strings.Join([]string{in.Preset, in.Plate, in.Brand, in.Material}, "-")+".ini")
}

func validPrintOutput(expected, actual string) bool {
	// Server Slicing prefixes filenames with a hash of the destination.
	return path.Dir(expected) == path.Dir(actual) &&
		strings.HasSuffix(path.Base(actual), "-"+path.Base(expected))
}

func (s *server) printJob(w http.ResponseWriter, r *http.Request, owner string) {
	p := s.printing
	if !p.configured() {
		refuse(w, problem(503, "slicing_unavailable"))
		return
	}
	action := ""
	if r.Method == http.MethodPost {
		var input struct {
			Action string `json:"action"`
		}
		if !decodePrint(w, r, &input) {
			return
		}
		action = input.Action
		if action != "print" && action != "queue" {
			refuse(w, problem(400, "bad_request"))
			return
		}
	}
	id := r.PathValue("job")
	p.mu.Lock()
	defer p.mu.Unlock()
	draft, ok := p.drafts[id]
	if !ok || draft.owner != owner || time.Since(draft.created) > 2*time.Hour {
		refuse(w, problem(404, "print_job_expired"))
		return
	}
	var job sliceState
	if issue := p.call(r.Context(), owner, slicingModule, http.MethodGet, "/jobs/"+id, nil, &job); issue != nil {
		refuse(w, issue)
		return
	}
	done := job.State == "done" && job.Result != nil &&
		validPrintOutput(draft.output, job.Result.Path) && job.Result.Storage == p.settings.Storage
	if done && (job.Result.Seconds > 0 || job.Result.Grams > 0) {
		in := draft.choice
		job.Estimate = &printEstimate{File: in.File, Name: draft.filename, Seconds: job.Result.Seconds,
			Grams: job.Result.Grams, Nozzle: draft.tool.Nozzle, Tool: in.Tool, Material: in.Material,
			Brand: in.Brand, Preset: in.Preset, Plate: in.Plate, Date: draft.created}
		if !draft.estimated {
			if err := s.store.recordEstimate(owner, draft.model, *job.Estimate); err != nil {
				log.Printf("could not save print estimate: %T", err)
			} else {
				draft.estimated = true
				p.drafts[id] = draft
			}
		}
	}
	d, live, toolIssue := p.validateTool(r.Context(), owner, draft.choice)
	job.Ready = toolIssue == nil && d.Ready && slices.Contains(d.Accepts, "core.command.start_print")
	job.Sent = draft.sent
	if action == "" || draft.sent {
		answer(w, http.StatusOK, job)
		return
	}
	if toolIssue != nil || draft.tool != live {
		refuse(w, problem(409, "tool_changed"))
		return
	}
	if !done {
		refuse(w, problem(409, "slicing_failed"))
		return
	}
	if action == "queue" {
		request := map[string]string{"storage": job.Result.Storage, "path": job.Result.Path}
		if issue := p.call(r.Context(), owner, queueModule, http.MethodPost, "/printers/"+draft.choice.Device+"/entries", request, nil); issue != nil {
			refuse(w, issue)
			return
		}
	} else {
		if !job.Ready {
			refuse(w, problem(409, "printer_not_ready"))
			return
		}
		_, err := p.devices.Print(r.Context(), deviceapi.PrintParams{
			Principal: owner, ID: draft.choice.Device, Source: job.Result.Path,
			Path: "usb/" + path.Base(job.Result.Path), Storage: job.Result.Storage, KeepBoth: true,
		})
		if err != nil {
			refuse(w, problem(409, "print_not_sent"))
			return
		}
	}
	draft.sent = true
	p.drafts[id] = draft
	job.Sent = true
	answer(w, http.StatusOK, job)
}
