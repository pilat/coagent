//go:build integration

package webui

import (
	"encoding/json"
	"maps"
	"net/http"
	"strings"
	"sync/atomic"
)

func registerBrowserBoxAnswers(mux *http.ServeMux) {
	boxes := []map[string]any{
		{"workDir": "/work/shop", "projectName": "shop", "image": "image:old", "containerId": strings.Repeat("a", 64)},
		{
			"workDir":     "/work/shop",
			"projectName": "shop",
			"image":       "node:22",
			"forImage":    "node:22",
			"containerId": strings.Repeat("b", 64),
		},
		{"workDir": "/work/gone", "projectName": "gone", "image": "image:old", "containerId": strings.Repeat("c", 64)},
	}
	var boxStopped atomic.Bool
	mux.HandleFunc("POST /coagent.v1.DiscoveryService/ListBoxes", func(w http.ResponseWriter, _ *http.Request) {
		shop := maps.Clone(boxes[0])
		shop["running"] = !boxStopped.Load()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"boxes": []map[string]any{shop, boxes[1], boxes[2]}, "defaultBoxImage": "image:new",
		})
	})
	mux.HandleFunc("POST /coagent.v1.DiscoveryService/StopBox", func(w http.ResponseWriter, _ *http.Request) {
		boxStopped.Store(true)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{}"))
	})
	mux.HandleFunc("POST /probe-start-shop-box", func(w http.ResponseWriter, _ *http.Request) {
		boxStopped.Store(false)
		w.WriteHeader(http.StatusNoContent)
	})
}
