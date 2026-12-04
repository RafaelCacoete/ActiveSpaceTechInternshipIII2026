package analysis

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// OverviewPoints is the buckets in a recording's overview: about one per
// pixel across a wide plot, two rows each.
const OverviewPoints = 2000

// MaxPoints bounds what one window request may ask for.
const MaxPoints = 20000

// cacheBudget is how much decoded recording the cache keeps, in bytes. An
// hour of a cortex card at 100 Hz is about 50 MB of columns.
const cacheBudget = 512 << 20

// cache keeps the recordings being analysed decoded: every zoom asks for a
// window of one, and a long card takes seconds to decode.
var cache = struct {
	sync.Mutex
	entries map[string]*entry
}{entries: map[string]*entry{}}

type entry struct {
	mod  time.Time
	size int64
	used time.Time

	ready    chan struct{} // closed when decoded (or failed)
	err      error
	series   *Series
	overview []byte // its Overview as JSON, the same on every load
	bytes    int64
}

// open is the recording at path decoded, from the cache when the file has
// not changed. Two pages asking at once share one decode.
func open(path string) (*entry, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	cache.Lock()
	e, ok := cache.entries[path]
	if !ok || !e.mod.Equal(info.ModTime()) || e.size != info.Size() {
		e = &entry{mod: info.ModTime(), size: info.Size(), ready: make(chan struct{})}
		cache.entries[path] = e
		cache.Unlock()
		e.decode(path)
		cache.Lock()
		if e.err != nil {
			delete(cache.entries, path)
		}
		evict(path)
	}
	e.used = time.Now()
	cache.Unlock()

	<-e.ready
	return e, e.err
}

func (e *entry) decode(path string) {
	defer close(e.ready)
	s, err := Decode(path, filepath.Base(path))
	if err != nil {
		e.err = err
		return
	}
	e.series = s
	e.bytes = int64(len(s.T)) * int64(8+4*len(s.Channels)+len(s.Valves)+2)
	e.overview, e.err = json.Marshal(overview(s))
}

// evict drops the least recently used recordings until the rest fit the
// budget, never the one just asked for. Called with the lock held.
func evict(keep string) {
	for {
		var total int64
		var oldest string
		for k, e := range cache.entries {
			total += e.bytes
			if k != keep && (oldest == "" || e.used.Before(cache.entries[oldest].used)) {
				oldest = k
			}
		}
		if total <= cacheBudget || oldest == "" {
			return
		}
		delete(cache.entries, oldest)
	}
}

// ChannelInfo is a channel without its values.
type ChannelInfo struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Unit    string `json:"unit"`
	Group   string `json:"group"`
	Derived bool   `json:"derived,omitempty"`
	HasData bool   `json:"hasData"`
}

// Overview is what the page loads first: everything but the frames, which
// come as a thinned window of the whole recording.
type Overview struct {
	File        string        `json:"file"`
	StartUnixMs int64         `json:"startUnixMs"`
	DurationMs  int64         `json:"durationMs"`
	EndMs       int64         `json:"endMs"` // the last STATUS frame
	Frames      int           `json:"frames"`
	RateHz      float64       `json:"rateHz"` // frames per second, on average
	Channels    []ChannelInfo `json:"channels"`
	Phases      []Phase       `json:"phases"`
	Commands    []Command     `json:"commands"`
	Events      []Event       `json:"events"`
	Summary     []Metric      `json:"summary"`
	Overview    *Window       `json:"overview"`
}

func overview(s *Series) *Overview {
	o := &Overview{
		File: s.File, StartUnixMs: s.StartUnixMs, DurationMs: s.DurationMs, EndMs: s.End(),
		Frames: len(s.T), Phases: phases(s), Commands: s.Commands,
		Events: findEvents(s), Summary: summarise(s),
	}
	if o.Phases == nil {
		o.Phases = []Phase{}
	}
	if o.Commands == nil {
		o.Commands = []Command{}
	}
	if o.Events == nil {
		o.Events = []Event{}
	}
	if len(s.T) > 1 && s.End() > s.T[0] {
		o.RateHz = math.Round(float64(len(s.T)-1)/(float64(s.End()-s.T[0])/1000)*10) / 10
	}
	ids := make([]string, len(s.Channels))
	for i, c := range s.Channels {
		ids[i] = c.ID
		o.Channels = append(o.Channels, ChannelInfo{c.ID, c.Label, c.Unit, c.Group, c.Derived, hasData(c)})
	}
	o.Overview = window(s, 0, s.End(), OverviewPoints, ids)
	return o
}

// query reads the window parameters every request but the overview takes.
type query struct {
	from, to int64
	points   int
	ids      []string
}

func parse(r *http.Request, s *Series) (query, error) {
	q := r.URL.Query()
	out := query{from: 0, to: s.End(), points: OverviewPoints}
	num := func(k string, into *int64) error {
		if v := q.Get(k); v != "" {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
				return fmt.Errorf("%s=%q is not a number", k, v)
			}
			*into = int64(math.Round(f))
		}
		return nil
	}
	if err := num("from", &out.from); err != nil {
		return out, err
	}
	if err := num("to", &out.to); err != nil {
		return out, err
	}
	if out.to < out.from {
		return out, fmt.Errorf("from is after to")
	}
	if v := q.Get("points"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return out, fmt.Errorf("points=%q", v)
		}
		out.points = min(n, MaxPoints)
	}
	for _, id := range strings.Split(q.Get("ids"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			out.ids = append(out.ids, id)
		}
	}
	return out, nil
}

// load opens the recording for a request, or answers it with the error.
func load(w http.ResponseWriter, path string) (*entry, bool) {
	e, err := open(path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return nil, false
	}
	return e, true
}

// ServeOverview answers GET /api/logs/series?file=: the recording's
// Overview.
func ServeOverview(w http.ResponseWriter, r *http.Request, path string) {
	if e, ok := load(w, path); ok {
		Write(w, r, e.overview)
	}
}

// ServeWindow answers GET /api/logs/window?file=&from=&to=&points=&ids=: the
// channels named over [from, to] ms, thinned to points buckets unless every
// frame fits. With format=csv it is every frame of them instead, as a file.
func ServeWindow(w http.ResponseWriter, r *http.Request, path string) {
	e, ok := load(w, path)
	if !ok {
		return
	}
	q, err := parse(r, e.series)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if r.URL.Query().Get("format") == "csv" {
		serveCSV(w, e.series, q)
		return
	}
	writeJSON(w, r, window(e.series, q.from, q.to, q.points, q.ids))
}

// ServeStats answers GET /api/logs/stats?file=&from=&to=&ids=: each channel's
// WindowStats over [from, to], from every frame; null where it has none.
func ServeStats(w http.ResponseWriter, r *http.Request, path string) {
	e, ok := load(w, path)
	if !ok {
		return
	}
	q, err := parse(r, e.series)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	out := map[string]*WindowStats{}
	for _, id := range q.ids {
		if c := e.series.Channel(id); c != nil {
			out[id] = windowStats(e.series.T, c.Values, float64(q.from), float64(q.to))
		}
	}
	writeJSON(w, r, out)
}

// Correlation is a correlate answer: the cross-correlation (null without
// enough overlap), r at zero lag, and the two channels on one grid for the
// scatter.
type Correlation struct {
	Result *CrossCorrelation `json:"result"`
	At0    Num               `json:"at0"`
	Xs     column            `json:"xs"`
	Ys     column            `json:"ys"`
}

// ServeCorrelate answers GET /api/logs/correlate?file=&a=&b=&from=&to=&maxLag=.
func ServeCorrelate(w http.ResponseWriter, r *http.Request, path string) {
	e, ok := load(w, path)
	if !ok {
		return
	}
	q, err := parse(r, e.series)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s := e.series
	ca, cb := s.Channel(r.URL.Query().Get("a")), s.Channel(r.URL.Query().Get("b"))
	if ca == nil || cb == nil {
		http.Error(w, "a and b must name channels", http.StatusBadRequest)
		return
	}
	from, to := float64(q.from), float64(q.to)
	maxLag := math.Min(20000, (to-from)/3)
	if v, err := strconv.ParseFloat(r.URL.Query().Get("maxLag"), 64); err == nil && v >= 0 {
		maxLag = math.Min(v, 60000)
	}
	out := Correlation{Result: crossCorrelate(s.T, ca.Values, cb.Values, from, to, maxLag), At0: Num(math.NaN())}
	if out.Result != nil {
		for _, p := range out.Result.Curve {
			if p.Lag == 0 {
				out.At0 = p.R
			}
		}
	}
	step := math.Max(50, (to-from)/2000)
	out.Xs = toColumn(resample(s.T, ca.Values, from, to, step))
	out.Ys = toColumn(resample(s.T, cb.Values, from, to, step))
	writeJSON(w, r, out)
}

func toColumn(v []float64) column {
	c := make(column, len(v))
	for i, x := range v {
		c[i] = float32(x)
	}
	return c
}

// serveCSV writes every frame of the channels named over the window.
func serveCSV(w http.ResponseWriter, s *Series, q query) {
	var chans []*Channel
	for _, id := range q.ids {
		if c := s.Channel(id); c != nil {
			chans = append(chans, c)
		}
	}
	var b bytes.Buffer
	b.WriteString("t_s,time_utc")
	for _, c := range chans {
		fmt.Fprintf(&b, ",%s (%s)", c.ID, c.Unit)
	}
	b.WriteByte('\n')
	var cell []byte
	for i := lowerBound(s.T, float64(q.from)); i < len(s.T) && s.T[i] <= q.to; i++ {
		fmt.Fprintf(&b, "%.3f,%s", float64(s.T[i])/1000,
			time.UnixMilli(s.StartUnixMs+s.T[i]).UTC().Format("2006-01-02T15:04:05.000Z"))
		for _, c := range chans {
			b.WriteByte(',')
			if v := c.Values[i]; !isGap(v) {
				cell = appendNum(cell[:0], float64(v))
				b.Write(cell)
			}
		}
		b.WriteByte('\n')
	}
	name := fmt.Sprintf("%s_T%d-%ds.csv", strings.TrimSuffix(s.File, filepath.Ext(s.File)),
		int64(math.Round(float64(q.from)/1000)), int64(math.Round(float64(q.to)/1000)))
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	w.Write(b.Bytes())
}

func writeJSON(w http.ResponseWriter, r *http.Request, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	Write(w, r, body)
}

// Write sends body, gzipped when the browser takes it: an overview is a
// megabyte or two of JSON and compresses about tenfold. X-Body-Length is the
// size before gzip, which is what the browser counts as it arrives, so the
// page can show how far along the download is.
func Write(w http.ResponseWriter, r *http.Request, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Body-Length", strconv.Itoa(len(body)))
	w.Header().Set("Cache-Control", "no-cache")
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.Header().Set("Content-Encoding", "gzip")
		gz, _ := gzip.NewWriterLevel(w, gzip.BestSpeed)
		gz.Write(body)
		gz.Close()
		return
	}
	w.Write(body)
}
