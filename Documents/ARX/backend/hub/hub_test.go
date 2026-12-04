package hub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"missioncontrol/backend/globals"
	"missioncontrol/backend/models/command"
	"missioncontrol/backend/models/packet"
	"missioncontrol/backend/models/packet/payload"
	"missioncontrol/backend/recording"
	"missioncontrol/backend/replay"

	"github.com/gorilla/websocket"
)

func serve(t *testing.T) (*Hub, string) {
	t.Helper()

	h := NewHub()
	h.Control = &Control{password: "letmein"}

	srv := httptest.NewServer(http.HandlerFunc(h.WSHandler))
	t.Cleanup(srv.Close)

	return h, "ws" + strings.TrimPrefix(srv.URL, "http")
}

func dial(t *testing.T, url string) *websocket.Conn {
	t.Helper()

	c, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { c.Close() })

	return c
}

func send(t *testing.T, c *websocket.Conn, typ string, data any) {
	t.Helper()

	body, _ := json.Marshal(data)
	msg, _ := json.Marshal(map[string]any{"type": typ, "data": json.RawMessage(body)})

	if err := c.WriteMessage(websocket.TextMessage, msg); err != nil {
		t.Fatalf("write: %v", err)
	}
}

// nextControl reads until a control message arrives.
func nextControl(t *testing.T, c *websocket.Conn) controlMsg {
	t.Helper()

	c.SetReadDeadline(time.Now().Add(2 * time.Second))

	for {
		_, msg, err := c.ReadMessage()
		if err != nil {
			t.Fatalf("read: %v", err)
		}

		var m controlMsg
		if json.Unmarshal(msg, &m) == nil && m.Type == "control" {
			return m
		}
	}
}

// Two pages at once is the point: it used to close the first when the second
// arrived, so two people watching one fill took turns without knowing why.
func TestManyPagesStayConnected(t *testing.T) {
	h, url := serve(t)

	a := dial(t, url)
	b := dial(t, url)

	nextControl(t, a)
	nextControl(t, b)

	// Both get the broadcast.
	h.Broadcast([]byte(`{"packetLoss":7}`))

	for name, c := range map[string]*websocket.Conn{"first": a, "second": b} {
		c.SetReadDeadline(time.Now().Add(2 * time.Second))
		for {
			_, msg, err := c.ReadMessage()
			if err != nil {
				t.Fatalf("%s page got no broadcast: %v", name, err)
			}
			if strings.Contains(string(msg), "packetLoss") {
				break
			}
		}
	}
}

func TestAPageStartsWatching(t *testing.T) {
	_, url := serve(t)

	if got := nextControl(t, dial(t, url)); got.Granted {
		t.Error("a page arrived already holding control")
	}
}

func TestTheWrongPasswordDoesNotUnlock(t *testing.T) {
	_, url := serve(t)
	c := dial(t, url)
	nextControl(t, c)

	send(t, c, "unlock", map[string]string{"password": "hunter2"})

	got := nextControl(t, c)
	if got.Granted {
		t.Error("the wrong password unlocked control")
	}
	if got.Reason == "" {
		t.Error("a refusal should say why")
	}
}

func TestTheRightPasswordUnlocks(t *testing.T) {
	_, url := serve(t)
	c := dial(t, url)
	nextControl(t, c)

	send(t, c, "unlock", map[string]string{"password": "letmein"})

	if got := nextControl(t, c); !got.Granted {
		t.Errorf("the right password was refused: %s", got.Reason)
	}
}

// The gate is per page. One operator unlocking must not hand the rocket to
// everyone else who happens to be watching.
func TestUnlockingOnePageDoesNotUnlockAnother(t *testing.T) {
	h, url := serve(t)

	a := dial(t, url)
	b := dial(t, url)
	nextControl(t, a)
	nextControl(t, b)

	send(t, a, "unlock", map[string]string{"password": "letmein"})
	nextControl(t, a)

	h.Mu.Lock()
	defer h.Mu.Unlock()

	unlocked := 0
	for c := range h.clients {
		if c.control {
			unlocked++
		}
	}

	if unlocked != 1 {
		t.Errorf("%d of 2 pages hold control, want 1", unlocked)
	}
}

// A refused command must not reach the rest of the backend at all.
func TestACommandFromAWatchingPageIsRefused(t *testing.T) {
	_, url := serve(t)
	c := dial(t, url)
	nextControl(t, c)

	send(t, c, "abort", map[string]any{})

	got := nextControl(t, c)
	if got.Granted || got.Reason == "" {
		t.Errorf("a locked page's abort was not refused: %+v", got)
	}
}

// Control is exclusive. Two people commanding the same rocket, neither knowing
// the other had, is how a valve gets moved twice.
func TestOnlyOnePageMayHoldControl(t *testing.T) {
	_, url := serve(t)

	a := dial(t, url)
	b := dial(t, url)
	nextControl(t, a)
	nextControl(t, b)

	send(t, a, "unlock", map[string]string{"password": "letmein"})
	if got := nextControl(t, a); !got.Granted {
		t.Fatalf("the first page was refused: %s", got.Reason)
	}

	send(t, b, "unlock", map[string]string{"password": "letmein"})
	got := nextControl(t, b)

	if got.Granted {
		t.Error("the second page took control while the first held it")
	}
	if !got.Held {
		t.Error("the refusal should say control is held, not that the password is wrong")
	}
}

// Held control has to come back, or a closed laptop locks the pad out.
func TestReleasingHandsControlOn(t *testing.T) {
	_, url := serve(t)

	a := dial(t, url)
	b := dial(t, url)
	nextControl(t, a)
	nextControl(t, b)

	send(t, a, "unlock", map[string]string{"password": "letmein"})
	nextControl(t, a)

	send(t, a, "release", map[string]any{})
	nextControl(t, a)

	send(t, b, "unlock", map[string]string{"password": "letmein"})
	if got := nextControl(t, b); !got.Granted {
		t.Errorf("control did not pass on after being released: %s", got.Reason)
	}
}

func TestAClosedPageGivesControlBack(t *testing.T) {
	h, url := serve(t)

	a := dial(t, url)
	nextControl(t, a)
	send(t, a, "unlock", map[string]string{"password": "letmein"})
	nextControl(t, a)

	a.Close()

	// The handler notices on its next read.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if !h.controlHeld() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}

	t.Error("control is still held after the page closed")
}

// Analysis is private, so it needs no control: one person walks a recording
// while another runs the fill.
func TestReplayNeedsNoControl(t *testing.T) {
	_, url := serve(t)

	c := dial(t, url)
	nextControl(t, c)

	send(t, c, "list_logs", map[string]any{})

	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	for {
		_, msg, err := c.ReadMessage()
		if err != nil {
			t.Fatalf("a watching page could not list recordings: %v", err)
		}

		var m struct {
			Type string `json:"type"`
		}
		json.Unmarshal(msg, &m)

		if m.Type == "logs" {
			return
		}
		if m.Type == "control" {
			t.Fatal("listing recordings was refused as a command")
		}
	}
}

// replayingClient opens a page, gives it a session with a recording loaded
// through open, and returns the page's socket.
func replayingClient(t *testing.T, before func(*session)) (*Hub, *websocket.Conn) {
	t.Helper()
	h, c, _ := replayingClientOn(t, before, writeTinyRecording(t))
	return h, c
}

// replayingClientOn is replayingClient with the recording at path open.
func replayingClientOn(t *testing.T, before func(*session), path string) (*Hub, *websocket.Conn, *session) {
	t.Helper()

	h, url := serve(t)
	c := dial(t, url)
	nextControl(t, c)

	h.Mu.Lock()
	var cl *client
	for k := range h.clients {
		cl = k
	}
	h.Mu.Unlock()

	s := newSession()
	if before != nil {
		before(s)
	}
	go s.run(cl)
	t.Cleanup(s.close)

	cl.mu.Lock()
	cl.session = s
	cl.mu.Unlock()

	if err := s.open(path); err != nil {
		t.Fatalf("open: %v", err)
	}

	return h, c, s
}

type wireMsg struct {
	Type       string          `json:"type"`
	PacketLoss int             `json:"packetLoss"`
	Status     json.RawMessage `json:"status"`
	Replay     struct {
		Active bool `json:"active"`
	} `json:"replay"`
}

func readMsg(t *testing.T, c *websocket.Conn) (wireMsg, string) {
	t.Helper()

	_, raw, err := c.ReadMessage()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var m wireMsg
	json.Unmarshal(raw, &m)
	return m, string(raw)
}

// A page that has not said it is a replay tab is live, and a live page with a
// recording open gets both streams apart: the live link untagged, its replay
// tagged "replay".
func TestAReplayingPageGetsBothStreamsApart(t *testing.T) {
	h, c := replayingClient(t, nil)

	h.Broadcast([]byte(`{"packetLoss":800}`))

	var live, replay bool
	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	for !live || !replay {
		m, raw := readMsg(t, c)

		switch {
		case strings.Contains(raw, `"packetLoss":800`):
			if m.Type != "" {
				t.Fatalf("live telemetry carried type %q", m.Type)
			}
			live = true
		case m.Type == "replay":
			if !m.Replay.Active {
				t.Fatal("a replay message without an active recording")
			}
			if m.PacketLoss == 800 {
				t.Fatal("live numbers leaked into the replay")
			}
			replay = true
		}
	}
}

// Opening a recording must not show what the session held before: the first
// replay message of the new recording carries nothing from the old one.
func TestOpeningARecordingStartsTheTelemetryOver(t *testing.T) {
	_, c := replayingClient(t, func(s *session) {
		s.telem.PacketLoss = 7
		s.telem.Status = &command.ParsedStatusResponse{}
	})

	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	for {
		m, raw := readMsg(t, c)
		if m.Type != "replay" || !m.Replay.Active {
			continue
		}
		if string(m.Status) != "null" || m.PacketLoss != 0 {
			t.Fatalf("the previous recording survived the open: %s", raw)
		}
		return
	}
}

func writeTinyRecording(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	path := filepath.Join(dir, "tiny.arxlog")

	w, err := recording.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w.WriteAt(0, recording.DirRX, []byte{0x55})
	w.WriteAt(time.Second, recording.DirRX, []byte{0x55})
	w.Close()

	return path
}

// nextPoll waits for the hub to tell mission control to poll ignition or stop,
// skipping anything else on the channel. ok is false if nothing came.
func nextPoll(t *testing.T) (enabled, ok bool) {
	t.Helper()

	deadline := time.After(500 * time.Millisecond)
	for {
		select {
		case cmd := <-globals.Live.Commands:
			if p, isPoll := cmd.(*command.IgnitionPollCommand); isPoll {
				return p.Enabled, true
			}
		case <-deadline:
			return false, false
		}
	}
}

func drainCommands() {
	for {
		select {
		case <-globals.Live.Commands:
		default:
			return
		}
	}
}

// Ignition is polled only while the page holding control is on the launch
// page: unlocking elsewhere does not start it, arriving there does, and
// leaving, releasing or closing the page stops it.
func TestIgnitionIsPolledOnlyFromTheControllingArmPage(t *testing.T) {
	drainCommands()
	_, url := serve(t)

	a := dial(t, url)
	nextControl(t, a)

	send(t, a, "page", map[string]string{"path": ArmPage})
	if _, ok := nextPoll(t); ok {
		t.Fatal("a watching page on launch started the polls")
	}

	send(t, a, "unlock", map[string]string{"password": "letmein"})
	nextControl(t, a)
	if on, ok := nextPoll(t); !ok || !on {
		t.Fatalf("unlocking on launch did not start the polls (got %v, %v)", on, ok)
	}

	send(t, a, "page", map[string]string{"path": "/fill"})
	if on, ok := nextPoll(t); !ok || on {
		t.Fatalf("leaving launch did not stop the polls (got %v, %v)", on, ok)
	}

	send(t, a, "page", map[string]string{"path": ArmPage})
	if on, ok := nextPoll(t); !ok || !on {
		t.Fatalf("coming back to launch did not start the polls (got %v, %v)", on, ok)
	}

	send(t, a, "release", map[string]any{})
	nextControl(t, a)
	if on, ok := nextPoll(t); !ok || on {
		t.Fatalf("releasing control did not stop the polls (got %v, %v)", on, ok)
	}

	send(t, a, "unlock", map[string]string{"password": "letmein"})
	nextControl(t, a)
	nextPoll(t)

	a.Close()
	if on, ok := nextPoll(t); !ok || on {
		t.Fatalf("closing the page did not stop the polls (got %v, %v)", on, ok)
	}
}

// Somebody else watching the launch page does not start the polls while the
// controller is on another page.
func TestAWatchingArmPageDoesNotStartThePolls(t *testing.T) {
	drainCommands()
	_, url := serve(t)

	a := dial(t, url)
	b := dial(t, url)
	nextControl(t, a)
	nextControl(t, b)

	send(t, a, "page", map[string]string{"path": "/fill"})
	send(t, a, "unlock", map[string]string{"password": "letmein"})
	nextControl(t, a)
	send(t, b, "page", map[string]string{"path": ArmPage})

	if _, ok := nextPoll(t); ok {
		t.Error("polls started with the controller on the filling page")
	}
}

// A page that stops reading must not stop the others. Its writes used to have
// no deadline, so once its socket buffers filled, Broadcast blocked for good:
// telemetry backed up, mission control stopped polling, and every other
// page froze on its last frame (2026-10-05).
func TestAPageThatStopsReadingIsDropped(t *testing.T) {
	h, url := serve(t)

	stuck := dial(t, url) // never read from again
	live := dial(t, url)

	deadline := time.Now().Add(5 * writeWait)
	for h.viewerCount() < 2 {
		if time.Now().After(deadline) {
			t.Fatal("pages never registered")
		}
		time.Sleep(10 * time.Millisecond)
	}

	// The live page keeps reading, as a page does.
	go func() {
		for {
			if _, _, err := live.ReadMessage(); err != nil {
				return
			}
		}
	}()

	frame := []byte(`{"pad":"` + strings.Repeat("x", 64*1024) + `"}`)

	done := make(chan struct{})
	go func() {
		// Far more than any socket buffer holds.
		for i := 0; i < 2000 && h.viewerCount() == 2; i++ {
			h.Broadcast(frame)
		}
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * writeWait):
		t.Fatal("Broadcast blocked on a page that stopped reading")
	}

	if n := h.viewerCount(); n != 1 {
		t.Fatalf("%d pages open, want the stuck one dropped and 1 left", n)
	}
	_ = stuck
}

// A replay tab draws only its replay, so the hub does not send it the live
// link, and it cannot take control of the live rocket.
func TestAReplayTabGetsNoLiveTelemetryAndNoControl(t *testing.T) {
	h, c := replayingClient(t, nil)
	send(t, c, "page", map[string]any{"path": "/fill", "mode": "replay"})

	// The page message is handled before the unlock, which is answered.
	send(t, c, "unlock", map[string]any{"password": "rocket2627"})
	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	for {
		m, raw := readMsg(t, c)
		if m.Type != "control" {
			continue
		}
		if strings.Contains(raw, `"granted":true`) {
			t.Fatal("a replay tab took control")
		}
		break
	}

	h.Broadcast([]byte(`{"packetLoss":800}`))
	c.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	for {
		_, raw, err := c.ReadMessage()
		if err != nil {
			return // nothing live arrived
		}
		if strings.Contains(string(raw), `"packetLoss":800`) {
			t.Fatal("a replay tab was sent live telemetry")
		}
	}
}

// After a seek the charts get the stretch before it, decoded with a parser of
// its own, ending at the playhead.
func TestASeekBackfillsTheChartsBeforeIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "demo.arxlog")
	w, err := recording.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	frame := statusFrame(t)
	for i := 0; i < 50; i++ { // 10 Hz for 5 s
		w.WriteAt(time.Duration(i)*100*time.Millisecond, recording.DirRX, frame)
	}
	w.Close()

	p := replay.NewPlayer(make(chan []byte, 64))
	if err := p.Load(path); err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	msg := backfill(p, 2*time.Second)
	if msg.Type != "replay_backfill" || msg.At != 2000 {
		t.Fatalf("got %s at %d", msg.Type, msg.At)
	}
	if len(msg.Frames) != 20 {
		t.Fatalf("want the 20 frames before 2 s, got %d", len(msg.Frames))
	}
	if last := msg.Frames[len(msg.Frames)-1].T; last != 1900 {
		t.Fatalf("last frame at %d ms, want 1900", last)
	}
}

func statusFrame(t *testing.T) []byte {
	t.Helper()
	b, err := packet.CortexStatusAck(payload.RocketData{})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// A cortex card replays at most a STATUS per ReplayEvery of recording time,
// not its 100 Hz: the live UI is built for the link's 20.
func TestA100HzRecordingReplaysAtTheLinksRate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "card.arxlog")
	w, err := recording.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	frame := statusFrame(t)
	for i := 0; i < 200; i++ { // 100 Hz for 2 s
		w.WriteAt(time.Duration(i)*10*time.Millisecond, recording.DirRX, frame)
	}
	w.Close()

	_, c, s := replayingClientOn(t, nil, path)
	s.player.SetSpeed(4)
	s.player.Play()

	n := 0
	c.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		_, raw, err := c.ReadMessage()
		if err != nil {
			break // the deadline: it has long finished
		}
		var m wireMsg
		json.Unmarshal(raw, &m)
		if m.Type == "replay" && string(m.Status) != "null" {
			n++
		}
	}
	// 2 s / 40 ms is 50, plus the transport ticks; every frame would be 200.
	if n < 30 || n > 90 {
		t.Fatalf("%d statuses for 200 frames", n)
	}
}

func TestIgnitionIsWatchedFromTheLaunchPagesOnly(t *testing.T) {
	for _, path := range []string{ArmPage, FlightPage} {
		if !watchesIgnition(path) {
			t.Errorf("%s should watch ignition", path)
		}
	}
	for _, path := range []string{"/fill", "/recovery", "/launch", "/v2/arm", ""} {
		if watchesIgnition(path) {
			t.Errorf("%s should not watch ignition", path)
		}
	}
}
