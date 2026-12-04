package hub

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"missioncontrol/backend/export"
	"missioncontrol/backend/globals"
	"missioncontrol/backend/hydrotest"
	"missioncontrol/backend/models/command"
	"missioncontrol/backend/stream"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// client is one open page.
//
// The mutex guards the socket: gorilla allows one writer at a time, and a
// broadcast and a direct reply can otherwise land together. `control` is per
// client, not global -- one operator unlocking does not hand the rocket to
// everyone else watching.
type client struct {
	conn    *websocket.Conn
	mu      sync.Mutex
	control bool
	// This page's own replay, if it has opened one. Private: what an analyst
	// watches never reaches anyone else, and the live link carries on for
	// everybody who is not replaying.
	session *session
	// This tab's simulator, if it is a sim tab that has started one.
	sim *simSession
	// The route this page is showing, as it last said. Guarded by Hub.Mu.
	page string
	// What the tab is: "live", "replay" or "sim" (frontend utils/mode), as
	// it last said; empty until it does, which counts as live. Guarded by
	// Hub.Mu. A replay or sim tab gets no live telemetry and cannot take
	// control of the live link.
	mode string
}

// live reports whether this page is a tab on the live link. Hub.Mu held.
func (c *client) live() bool { return c.mode == "" || c.mode == "live" }

// writeWait bounds one write to one page. A page that stops reading -- a
// frozen tab, a closed one whose proxy never says so -- otherwise blocks the
// write forever, and with it every broadcast, the telemetry channel, mission
// control's polling and every other page's disconnect (2026-10-05).
const writeWait = 2 * time.Second

// write sends one message to this page. The caller holds c.mu. Once a write
// times out the connection is broken for good, so the next broadcast fails
// at once and drops the page.
func (c *client) write(msg []byte) error {
	c.conn.SetWriteDeadline(time.Now().Add(writeWait))
	return c.conn.WriteMessage(websocket.TextMessage, msg)
}

func (c *client) send(v any) error {
	msg, err := json.Marshal(v)
	if err != nil {
		return err
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	return c.write(msg)
}

type Hub struct {
	Mu sync.Mutex
	// Every open page. It used to be a single connection, and opening a
	// second one silently closed the first -- two people watching the same
	// fill would take turns without knowing why.
	clients map[*client]struct{}

	Control *Control
	// The one page holding control, if any. Control is exclusive: two people
	// commanding the same rocket, neither knowing the other had, is how a
	// valve moves twice.
	controller *client

	// Whether mission control has been told to poll ignition. pollMu keeps
	// the on/off commands in the order they were decided.
	pollMu       sync.Mutex
	ignitionPoll bool

}

// ArmPage and FlightPage are the routes ignition is watched from. ARX polls
// ignition only while the page holding control is showing one: anywhere else
// nobody is looking, and every poll is air time cortex does not get.
const (
	ArmPage    = "/arm"
	FlightPage = "/flight"
)

// watchesIgnition says whether a route needs Sparky's report.
func watchesIgnition(path string) bool {
	return path == ArmPage || path == FlightPage
}

// pageCommand is a page saying which route it is showing.
type pageCommand struct {
	Path string `json:"path"`
	Mode string `json:"mode"`
}

func NewHub() *Hub {
	h := &Hub{
		clients: make(map[*client]struct{}),
		Control: NewControl(),
	}
	return h
}

// Messages the server sends that are NOT telemetry. Telemetry carries no
// "type", so a client can tell them apart by its presence.
type controlMsg struct {
	Type    string `json:"type"` // "control"
	Granted bool   `json:"granted"`
	Reason  string `json:"reason,omitempty"`
	// Whether somebody else is holding control, so a watching page can say
	// "taken" rather than "wrong password".
	Held bool `json:"held"`
}

type presenceMsg struct {
	Type    string `json:"type"` // "presence"
	Viewers int    `json:"viewers"`
	// Whether somebody -- possibly this page -- is holding control.
	Held bool `json:"controlHeld"`
}

func (h *Hub) Run() {
	defer close(globals.Live.Commands)

	leaks := hydrotest.NewMonitor()
	started := time.Now()

	for data := range globals.Live.Telemetry {
		data.Hydrotest = leaks.Update(time.Since(started).Seconds(), data.Status)

		msg, err := json.Marshal(data)
		if err != nil {
			log.Printf("Error marshaling telemetry: %v", err)
			continue
		}

		h.Broadcast(msg)
	}
}

// Broadcast sends one message to every open page.
//
// A client that will not take it is dropped rather than retried: the page has
// gone, and holding its slot open stops nothing else.
func (h *Hub) Broadcast(msg []byte) {
	// Every live tab gets live frames. A replay or a simulator is a tab of
	// its own (frontend utils/mode) that draws only its own stream, so it is
	// spared the 20 Hz it would throw away.
	h.Mu.Lock()
	targets := make([]*client, 0, len(h.clients))
	for c := range h.clients {
		if c.live() {
			targets = append(targets, c)
		}
	}
	h.Mu.Unlock()

	var dead []*client

	for _, c := range targets {
		c.mu.Lock()
		err := c.write(msg)
		c.mu.Unlock()

		if err != nil {
			dead = append(dead, c)
		}
	}

	for _, c := range dead {
		log.Printf("Dropping a disconnected page: %v", c.conn.RemoteAddr())
		h.remove(c)
		c.conn.Close()
	}
}

func (h *Hub) add(c *client) int {
	h.Mu.Lock()
	h.clients[c] = struct{}{}
	n := len(h.clients)
	h.Mu.Unlock()

	return n
}

func (h *Hub) remove(c *client) int {
	h.Mu.Lock()
	delete(h.clients, c)
	n := len(h.clients)
	h.Mu.Unlock()

	return n
}

// announcePresence tells everyone how many pages are open, so an operator can
// see they are not alone on the link.
func (h *Hub) announcePresence(n int) {
	msg, err := json.Marshal(presenceMsg{
		Type:    "presence",
		Viewers: n,
		Held:    h.controlHeld(),
	})
	if err != nil {
		return
	}

	h.Broadcast(msg)
}

// TODO: Restrict origins
var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

// unlockCommand is the message that asks for control.
type unlockCommand struct {
	Password string `json:"password"`
}

// handleSessionCommand deals with the things that are this page's own
// business -- listing recordings and driving its private playhead -- and
// reports whether it took the message.
func (h *Hub) handleSessionCommand(c *client, wc command.WebCommand) bool {
	switch wc.Type {
	case "list_logs":
		c.send(currentLogs())

	// The library: open to any page, like replay. A star protects a
	// recording from deletion, so deleting needs no password either.
	case "star_log", "delete_log":
		var req struct {
			File string `json:"file"`
			On   bool   `json:"on"`
		}
		if err := json.Unmarshal(wc.Data, &req); err != nil {
			return true
		}
		var err error
		if wc.Type == "star_log" {
			err = stream.SetStar(req.File, req.On)
		} else {
			err = stream.DeleteLog(req.File)
		}
		if err != nil {
			c.send(noticeMsg{Type: "notice", Text: err.Error()})
			return true
		}
		log.Printf("%v: %s %s", c.conn.RemoteAddr(), wc.Type, req.File)
		// Everyone's list changes, not only this page's.
		if msg, err := json.Marshal(currentLogs()); err == nil {
			h.sendAll(msg)
		}

	case "open_replay":
		var open struct {
			File string `json:"file"`
		}
		if err := json.Unmarshal(wc.Data, &open); err != nil {
			return true
		}
		h.openReplay(c, open.File)

	case "replay_control":
		var ctl struct {
			Action command.ReplayAction `json:"action"`
			Value  float64              `json:"value"`
		}
		if err := json.Unmarshal(wc.Data, &ctl); err != nil {
			return true
		}
		h.replayControl(c, ctl.Action, ctl.Value)

	case "replay_backfill":
		var req struct {
			At float64 `json:"at"`
		}
		if err := json.Unmarshal(wc.Data, &req); err != nil {
			return true
		}
		h.replayBackfill(c, req.At)

	default:
		return false
	}

	return true
}

// logsMsg answers list_logs for one page.
type logsMsg struct {
	Type    string   `json:"type"` // "logs"
	Logs    []string `json:"logs"`
	Starred []string `json:"starred"`
}

// noticeMsg is something the page should tell its user, and nothing more.
type noticeMsg struct {
	Type string `json:"type"` // "notice"
	Text string `json:"text"`
}

func currentLogs() logsMsg {
	return logsMsg{Type: "logs", Logs: stream.ListLogs(), Starred: stream.Starred()}
}

// sendAll sends one message to every open page, live or not.
func (h *Hub) sendAll(msg []byte) {
	h.Mu.Lock()
	targets := make([]*client, 0, len(h.clients))
	for c := range h.clients {
		targets = append(targets, c)
	}
	h.Mu.Unlock()
	for _, c := range targets {
		c.mu.Lock()
		c.write(msg)
		c.mu.Unlock()
	}
}

// safeLogPath turns a name from the wire into a path inside the log
// directory. A client does not get to name a path: ../../etc/passwd is a
// perfectly good file name otherwise.
func safeLogPath(name string) (string, error) {
	clean := filepath.Base(name)
	if clean == "." || clean == string(filepath.Separator) || clean == "" {
		return "", fmt.Errorf("%q is not a recording", name)
	}

	return filepath.Join(stream.LogDir, clean), nil
}

// CSVHandler serves a recording's telemetry as CSV: GET /api/logs/csv?file=NAME.
//
// Plain HTTP rather than a websocket message so the browser downloads it as a
// file, and so it needs no session: exporting a recording does not open it,
// and nothing about it can reach a board.
func CSVHandler(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("file")
	path, err := safeLogPath(name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// Rendered in memory first: a recording that fails halfway must be an
	// error, not a CSV that silently stops.
	var buf strings.Builder
	if err := export.StatusCSV(path, &buf); err != nil {
		log.Printf("Could not export %s: %v", name, err)
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	out := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)) + ".csv"
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", out))
	_, _ = w.Write([]byte(buf.String()))
}

// AnalysisHandler serves one of package analysis's views of a recording,
// GET /api/logs/{series,window,stats,correlate}?file=NAME&...: the overview,
// a thinned window, window statistics, a correlation. Same safeLogPath as
// replay, so a name is only ever a file in the log directory.
func AnalysisHandler(serve func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path, err := safeLogPath(r.URL.Query().Get("file"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		serve(w, r, path)
	}
}

// NotesHandler keeps the analysis page's notes on a recording next to it, as
// NAME.notes.json, so the whole team sees the same ones: GET returns them,
// PUT replaces them. Bounded, and only ever beside a recording that exists.
func NotesHandler(w http.ResponseWriter, r *http.Request) {
	path, err := safeLogPath(r.URL.Query().Get("file"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if _, err := os.Stat(path); err != nil {
		http.Error(w, "no such recording", http.StatusNotFound)
		return
	}
	notes := strings.TrimSuffix(path, filepath.Ext(path)) + ".notes.json"

	switch r.Method {
	case http.MethodGet:
		b, err := os.ReadFile(notes)
		if err != nil {
			b = []byte("[]")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	case http.MethodPut:
		b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil || !json.Valid(b) {
			http.Error(w, "notes must be JSON", http.StatusBadRequest)
			return
		}
		if err := os.WriteFile(notes, b, 0o644); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "GET or PUT", http.StatusMethodNotAllowed)
	}
}

var hydrotestResults = &hydrotest.Results{Path: filepath.Join(stream.LogDir, "hydrotest_results.json")}

// HydrotestResultsHandler lists the leak measurements the crew kept and adds to
// them. Like the recordings' notes, it needs no control: it reaches no board.
func HydrotestResultsHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		all, err := hydrotestResults.List()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(all)
	case http.MethodPost:
		var res hydrotest.Result
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&res); err != nil {
			http.Error(w, "a result must be JSON", http.StatusBadRequest)
			return
		}
		if err := hydrotestResults.Add(res); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "GET or POST", http.StatusMethodNotAllowed)
	}
}

func (h *Hub) WSHandler(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("Upgrade error: %v", err)
		return
	}

	c := &client{conn: conn}
	n := h.add(c)
	log.Printf("Page connected from %v (%d open)", conn.RemoteAddr(), n)

	// Say straight away that this page is watching and not commanding, so the
	// UI can show the lock without waiting to be refused.
	c.send(controlMsg{Type: "control", Granted: false, Held: h.controlHeld()})
	h.announcePresence(n)

	defer func() {
		h.releaseControl(c)
		h.updateIgnitionPoll()

		c.mu.Lock()
		s := c.session
		c.session = nil
		c.mu.Unlock()

		if s != nil {
			s.close()
		}

		c.mu.Lock()
		ss := c.sim
		c.sim = nil
		c.mu.Unlock()
		if ss != nil {
			ss.close()
		}

		n := h.remove(c)
		conn.Close()
		log.Printf("Page disconnected from %v (%d open)", conn.RemoteAddr(), n)
		h.announcePresence(n)
	}()

	for {
		messageType, payload, err := conn.ReadMessage()
		if err != nil {
			log.Printf("Read error: %v", err)
			break
		}

		if messageType != websocket.TextMessage {
			continue
		}

		var wc command.WebCommand
		if err := json.Unmarshal(payload, &wc); err != nil {
			log.Printf("Failed to parse command envelope: %v", err)
			continue
		}

		if wc.Type == "unlock" {
			h.handleUnlock(c, wc.Data)
			h.updateIgnitionPoll()
			continue
		}

		if wc.Type == "release" {
			h.releaseControl(c)
			c.send(controlMsg{Type: "control", Granted: false, Held: h.controlHeld()})
			h.updateIgnitionPoll()
			continue
		}

		// Any page may say where it is; only the controller's matters.
		if wc.Type == "page" {
			var p pageCommand
			if err := json.Unmarshal(wc.Data, &p); err != nil {
				continue
			}
			h.Mu.Lock()
			changed := c.page != p.Path
			c.page = p.Path
			c.mode = p.Mode
			h.Mu.Unlock()
			h.updateIgnitionPoll()

			// A sim tab polls its Sparky from its own launch page.
			c.mu.Lock()
			ss := c.sim
			c.mu.Unlock()
			if ss != nil && changed {
				ss.command(&command.IgnitionPollCommand{Enabled: watchesIgnition(p.Path)})
			}
			continue
		}

		// Analysis is private, so it needs no control: one person can walk a
		// recording while another runs the fill.
		if h.handleSessionCommand(c, wc) {
			continue
		}

		if h.handleSimCommand(c, wc) {
			continue
		}

		// A sim tab's commands go to its own rocket, and need no password:
		// they cannot reach hardware. Never to the live link.
		c.mu.Lock()
		ss := c.sim
		c.mu.Unlock()
		if ss != nil {
			if cmd, ok := decodeCommand(wc); ok {
				ss.command(cmd)
			}
			continue
		}

		// Everything left reaches the rocket.
		if !c.control {
			log.Printf("Refused %s from a watching page at %v", wc.Type, conn.RemoteAddr())
			c.send(controlMsg{
				Type:    "control",
				Granted: false,
				Held:    h.controlHeld(),
				Reason:  "This page is watching. Unlock control to send commands.",
			})
			continue
		}

		cmd, ok := decodeCommand(wc)
		if !ok {
			continue
		}

		if globals.Live.Commands != nil {
			globals.Live.Commands <- cmd
		}
	}
}

// decodeCommand turns a page's message into a command for mission control.
func decodeCommand(wc command.WebCommand) (command.ICommand, bool) {
	t, exists := command.CommandRegistry[wc.Type]
	if !exists {
		log.Printf("Unknown command type: %s", wc.Type)
		return nil, false
	}

	cmd := reflect.New(t).Interface().(command.ICommand)
	if err := json.Unmarshal(wc.Data, cmd); err != nil {
		log.Printf("Failed to parse command data for %s: %v", wc.Type, err)
		return nil, false
	}

	// Dropped here rather than downstream: a command that cannot be
	// encoded honestly must never reach the queue, where it would be
	// retried on every timeout.
	if v, ok := cmd.(command.Validator); ok {
		if err := v.Validate(); err != nil {
			log.Printf("Rejected %s: %v", wc.Type, err)
			return nil, false
		}
	}
	return cmd, true
}

func (h *Hub) handleUnlock(c *client, data json.RawMessage) {
	var u unlockCommand
	if err := json.Unmarshal(data, &u); err != nil {
		c.send(controlMsg{Type: "control", Granted: false, Reason: "Malformed unlock"})
		return
	}

	h.Mu.Lock()
	live := c.live()
	h.Mu.Unlock()
	if !live {
		c.send(controlMsg{Type: "control", Granted: false, Reason: "A replay or simulator tab cannot take control of the live link"})
		return
	}

	if !h.Control.Allows(u.Password) {
		log.Printf("Wrong control password from %v", c.conn.RemoteAddr())
		c.send(controlMsg{Type: "control", Granted: false, Reason: "Wrong password"})
		return
	}

	h.Mu.Lock()
	holder := h.controller
	if holder == nil || holder == c {
		h.controller = c
		c.control = true
	}
	h.Mu.Unlock()

	if holder != nil && holder != c {
		// Refused rather than taken. A hand-over the holder did not agree to
		// is how a valve gets moved twice by two people who each thought they
		// were alone; the holder releases, or their page closes.
		log.Printf("Control already held by %v; refused %v", holder.conn.RemoteAddr(), c.conn.RemoteAddr())
		c.send(controlMsg{
			Type:    "control",
			Granted: false,
			Held:    true,
			Reason:  "Another page holds control. It must release it first.",
		})
		return
	}

	log.Printf("Control taken by %v", c.conn.RemoteAddr())
	c.send(controlMsg{Type: "control", Granted: true})
	h.announcePresence(h.viewerCount())
}

// releaseControl hands control back, whether the page asked to or simply went
// away.
func (h *Hub) releaseControl(c *client) {
	h.Mu.Lock()
	released := h.controller == c
	if released {
		h.controller = nil
	}
	c.control = false
	h.Mu.Unlock()

	if released {
		log.Printf("Control released by %v", c.conn.RemoteAddr())
		h.announcePresence(h.viewerCount())
	}
}

// updateIgnitionPoll tells mission control to poll ignition or stop, when that
// has changed: on while the page holding control is on ArmPage or FlightPage.
func (h *Hub) updateIgnitionPoll() {
	h.pollMu.Lock()
	defer h.pollMu.Unlock()

	h.Mu.Lock()
	want := h.controller != nil && watchesIgnition(h.controller.page)
	h.Mu.Unlock()

	if want == h.ignitionPoll {
		return
	}
	h.ignitionPoll = want

	if globals.Live.Commands != nil {
		globals.Live.Commands <- &command.IgnitionPollCommand{Enabled: want}
	}
}

func (h *Hub) controlHeld() bool {
	h.Mu.Lock()
	defer h.Mu.Unlock()

	return h.controller != nil
}

func (h *Hub) viewerCount() int {
	h.Mu.Lock()
	defer h.Mu.Unlock()

	return len(h.clients)
}
