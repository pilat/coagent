//go:build integration

package webui

import (
	"encoding/json"
	"net/http"
	"strconv"
	"sync"
)

type browserPipelines struct {
	mu        sync.Mutex
	documents map[string]map[string]any
	nextID    int
}

func newBrowserPipelines() *browserPipelines {
	return &browserPipelines{
		documents: map[string]map[string]any{"17": acceptancePipeline(), "18": unlistedPipeline()},
		nextID:    19,
	}
}

func (p *browserPipelines) list(w http.ResponseWriter, r *http.Request) {
	var request struct{ WorkDir string }
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	listed := []any{}
	for _, document := range p.documents {
		folder := document["workDir"]
		if folder == request.WorkDir || request.WorkDir == "" && (folder == "/work/shop" || folder == "/work/notes") {
			listed = append(listed, document)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"pipelines": listed})
}

func (p *browserPipelines) save(w http.ResponseWriter, r *http.Request) {
	var request struct {
		WorkDir  string
		Pipeline map[string]any
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	document := request.Pipeline
	id, _ := document["id"].(string)
	revision := 1
	if id == "" || id == "0" {
		id = strconv.Itoa(p.nextID)
		p.nextID++
	} else {
		stored := p.documents[id]
		if stored == nil || stored["workDir"] != request.WorkDir {
			http.Error(w, `{"code":"not_found","message":"There is no such pipeline"}`, http.StatusNotFound)
			return
		}
		if stored["revision"] != document["revision"] {
			http.Error(w, `{"code":"aborted","message":"Changed in another tab"}`, http.StatusConflict)
			return
		}
		previous, _ := strconv.Atoi(stored["revision"].(string))
		revision += previous
	}
	document["id"] = id
	document["workDir"] = request.WorkDir
	document["revision"] = strconv.Itoa(revision)
	p.documents[id] = document
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"pipeline": document})
}

func (p *browserPipelines) remove(w http.ResponseWriter, r *http.Request) {
	var request struct{ PipelineID string }
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.documents, request.PipelineID)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{})
}
