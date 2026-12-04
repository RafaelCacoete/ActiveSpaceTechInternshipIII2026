package hub

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// TrainingDir holds who has done which lesson, so an instructor can see it
// from any machine on the pad network.
const TrainingDir = "training"

var trainingMu sync.Mutex

// TrainingHandler is the operators' progress: GET returns everyone's, PUT
// with ?operator=NAME replaces that operator's. The value is the frontend's
// to shape (training/progress.ts); this only keeps it.
func TrainingHandler(w http.ResponseWriter, r *http.Request) {
	path := filepath.Join(TrainingDir, "progress.json")

	trainingMu.Lock()
	defer trainingMu.Unlock()

	all := map[string]json.RawMessage{}
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &all)
	}

	switch r.Method {
	case http.MethodGet:
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(all)

	case http.MethodPut:
		op := strings.TrimSpace(r.URL.Query().Get("operator"))
		if op == "" || len(op) > 64 {
			http.Error(w, "an operator name, up to 64 characters", http.StatusBadRequest)
			return
		}
		b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil || !json.Valid(b) {
			http.Error(w, "progress must be JSON", http.StatusBadRequest)
			return
		}
		all[op] = b
		out, _ := json.MarshalIndent(all, "", "  ")
		if err := os.MkdirAll(TrainingDir, 0o755); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if err := os.WriteFile(path, out, 0o644); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)

	default:
		http.Error(w, "GET or PUT", http.StatusMethodNotAllowed)
	}
}
