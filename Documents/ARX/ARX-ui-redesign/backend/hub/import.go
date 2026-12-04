package hub

import (
	"encoding/json"
	"io"
	"log"
	"missioncontrol/backend/stream"
	"net/http"
	"strconv"
	"time"
)

// ImportHandler adds a log made elsewhere to the library: POST
// /api/logs/import, multipart field "file", and "modified", the file's
// last-modified time in ms (the browser knows it; the upload does not carry
// it). An .arxlog goes in as it is; an ARX CSV export or a cortex SD log is
// converted to one.
//
// It only ever writes a new file in the log folder under a name it chooses,
// and reaches no board.
func (h *Hub) ImportHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, stream.MaxImportBytes+64<<10)
	f, hdr, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "no file, or larger than 512 MB", http.StatusBadRequest)
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, stream.MaxImportBytes+1))
	if err != nil || len(data) > stream.MaxImportBytes {
		http.Error(w, "file larger than 512 MB", http.StatusBadRequest)
		return
	}

	var modified time.Time
	if ms, err := strconv.ParseInt(r.FormValue("modified"), 10, 64); err == nil && ms > 0 {
		modified = time.UnixMilli(ms)
	}

	got, err := stream.Import(data, hdr.Filename, modified)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	log.Printf("Imported %s as %s (%s)", hdr.Filename, got.File, got.Kind)

	if msg, err := json.Marshal(currentLogs()); err == nil {
		h.sendAll(msg)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(got)
}
