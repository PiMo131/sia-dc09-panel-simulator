// Package server exposes the simulator over a localhost-only HTTP API with a
// server-sent-events log stream, backing the embedded web UI.
package server

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/PiMo131/sia-dc09-panel-simulator/internal/dc09"
)

const (
	sendTimeout = 4 * time.Second
	logKeep     = 200
)

// Target tells one request where the receiver lives.
type Target struct {
	Host      string `json:"host"`
	Port      int    `json:"port"`
	Transport string `json:"transport"` // "tcp" | "udp"
}

func (t *Target) validate() error {
	if t.Host == "" {
		return fmt.Errorf("receiver host is required")
	}
	if t.Port < 1 || t.Port > 65535 {
		return fmt.Errorf("receiver port must be 1-65535")
	}
	if t.Transport == "" {
		t.Transport = "tcp"
	}
	if t.Transport != "tcp" && t.Transport != "udp" {
		return fmt.Errorf("transport must be tcp or udp")
	}
	return nil
}

// LogEntry is one line in the UI's live log, broadcast over SSE.
type LogEntry struct {
	Time      string      `json:"time"` // HH:MM:SS local
	Name      string      `json:"name"` // human label, e.g. "Burglary alarm (BA) zone 3"
	Seq       int         `json:"seq"`
	Target    Target      `json:"target"`
	Result    dc09.Result `json:"result"`
	Heartbeat bool        `json:"heartbeat,omitempty"`
	Demo      bool        `json:"demo,omitempty"`
}

// Server carries all mutable state; safe for concurrent handlers.
type Server struct {
	mu       sync.Mutex
	seqs     map[string]int // per-account sequence counter 1..9999
	hbStop   chan struct{}  // non-nil while the heartbeat runner is active
	hbConfig hbConfig

	subMu   sync.Mutex
	subs    map[chan []byte]struct{}
	history [][]byte // last logKeep entries, replayed to new subscribers

	settingsPath string
	now          func() time.Time
}

type hbConfig struct {
	Enabled     bool   `json:"enabled"`
	IntervalSec int    `json:"intervalSec"`
	Account     string `json:"account"`
	Key         string `json:"key"`
	Target
}

// New returns a Server persisting settings at settingsPath.
func New(settingsPath string) *Server {
	return &Server{
		seqs:         map[string]int{},
		subs:         map[chan []byte]struct{}{},
		settingsPath: settingsPath,
		now:          time.Now,
	}
}

func (s *Server) nextSeq(account string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seqs[account] = s.seqs[account]%9999 + 1
	return s.seqs[account]
}

// ---------------------------------------------------------------- SSE hub

func (s *Server) publish(e LogEntry) {
	b, _ := json.Marshal(e)
	s.subMu.Lock()
	defer s.subMu.Unlock()
	s.history = append(s.history, b)
	if len(s.history) > logKeep {
		s.history = s.history[len(s.history)-logKeep:]
	}
	for ch := range s.subs {
		select {
		case ch <- b:
		default: // slow subscriber: drop rather than block senders
		}
	}
}

func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	ch := make(chan []byte, 64+logKeep)
	s.subMu.Lock()
	for _, b := range s.history { // replay so a page refresh keeps the log
		ch <- b
	}
	s.subs[ch] = struct{}{}
	s.subMu.Unlock()
	defer func() {
		s.subMu.Lock()
		delete(s.subs, ch)
		s.subMu.Unlock()
	}()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	fmt.Fprint(w, ": connected\n\n")
	fl.Flush()

	for {
		select {
		case <-r.Context().Done():
			return
		case b := <-ch:
			fmt.Fprintf(w, "data: %s\n\n", b)
			fl.Flush()
		}
	}
}

// ------------------------------------------------------------------ send

type sendReq struct {
	Target
	Account  string `json:"account"`
	Code     string `json:"code"`
	Zone     string `json:"zone"`
	Message  string `json:"message"`
	Receiver string `json:"receiver"`
	Line     string `json:"line"`
	MsgType  string `json:"msgType"` // "SIA-DCS" (default) or "ADM-CID"
	Key      string `json:"key"`     // AES key; "" = plaintext
	Name     string `json:"name"`    // human label from the UI picker
}

func (rq *sendReq) validate() error {
	if err := rq.Target.validate(); err != nil {
		return err
	}
	rq.Account = strings.ToUpper(strings.TrimSpace(rq.Account))
	if rq.Account == "" {
		return fmt.Errorf("account id is required")
	}
	rq.Code = strings.ToUpper(strings.TrimSpace(rq.Code))
	if rq.Code == "" {
		return fmt.Errorf("event code is required")
	}
	for _, f := range []string{rq.Account, rq.Code, rq.Zone, rq.Message, rq.Receiver, rq.Line} {
		if strings.ContainsAny(f, "[]|\r\n") {
			return fmt.Errorf("fields may not contain [ ] | or newlines")
		}
	}
	if rq.MsgType == "" {
		rq.MsgType = dc09.TypeSIA
	}
	if rq.MsgType != dc09.TypeSIA && rq.MsgType != dc09.TypeADM {
		return fmt.Errorf("message type must be %s or %s", dc09.TypeSIA, dc09.TypeADM)
	}
	if rq.Key != "" {
		if err := dc09.ValidateKey(rq.Key); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) doSend(rq sendReq, heartbeat, demo bool) (LogEntry, error) {
	seq := s.nextSeq(rq.Account)
	var frame []byte
	var err error
	if heartbeat {
		frame, err = dc09.BuildNull(seq, rq.Account, rq.Receiver, rq.Line, rq.Key, s.now())
	} else {
		frame, err = dc09.BuildFrame(seq, dc09.Event{
			Account: rq.Account, Code: rq.Code, Zone: rq.Zone,
			Message: rq.Message, Receiver: rq.Receiver, Line: rq.Line,
			Type: rq.MsgType, Key: rq.Key,
		}, s.now())
	}
	if err != nil {
		return LogEntry{}, err
	}
	res := dc09.Send(rq.Transport, rq.Host, rq.Port, frame, sendTimeout)
	name := rq.Name
	if name == "" {
		if heartbeat {
			name = "Heartbeat (NULL)"
		} else {
			name = rq.Code
			if rq.Zone != "" {
				name += " zone " + rq.Zone
			}
		}
	}
	entry := LogEntry{
		Time: s.now().Format("15:04:05"), Name: name, Seq: seq,
		Target: rq.Target, Result: res, Heartbeat: heartbeat, Demo: demo,
	}
	s.publish(entry)
	return entry, nil
}

func (s *Server) handleSend(w http.ResponseWriter, r *http.Request) {
	var rq sendReq
	if err := json.NewDecoder(r.Body).Decode(&rq); err != nil {
		http.Error(w, "bad JSON: "+err.Error(), http.StatusBadRequest)
		return
	}
	if err := rq.validate(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	entry, err := s.doSend(rq, rq.Code == "NULL", false)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, entry)
}

// ------------------------------------------------------------------ demo

var demoSteps = []struct {
	name, code, zone string
	heartbeat        bool
}{
	{"Burglary alarm (BA) zone 3", "BA", "3", false},
	{"Fire alarm (FA) zone 12", "FA", "12", false},
	{"Battery fault (YT)", "YT", "", false},
	{"Heartbeat (NULL)", "", "", true},
	{"Disarm (OP) user 5", "OP", "5", false},
	{"Burglary restore (BR) zone 3", "BR", "3", false},
}

func (s *Server) handleDemo(w http.ResponseWriter, r *http.Request) {
	var rq sendReq
	if err := json.NewDecoder(r.Body).Decode(&rq); err != nil {
		http.Error(w, "bad JSON: "+err.Error(), http.StatusBadRequest)
		return
	}
	rq.Code = "XX" // per-step below; keep validate() happy
	if err := rq.validate(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	entries := make([]LogEntry, 0, len(demoSteps))
	for i, st := range demoSteps {
		if i > 0 {
			time.Sleep(700 * time.Millisecond)
		}
		step := rq
		step.Name, step.Code, step.Zone = st.name, st.code, st.zone
		entry, err := s.doSend(step, st.heartbeat, true)
		if err != nil { // e.g. no CID equivalent — skip, keep the demo going
			continue
		}
		entries = append(entries, entry)
	}
	ok := 0
	for _, e := range entries {
		if e.Result.Kind == "ACK" {
			ok++
		}
	}
	writeJSON(w, map[string]any{"entries": entries, "acked": ok, "total": len(entries)})
}

// -------------------------------------------------------------- heartbeat

func (s *Server) handleHeartbeat(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		s.mu.Lock()
		cfg := s.hbConfig
		s.mu.Unlock()
		writeJSON(w, cfg)
		return
	}
	var cfg hbConfig
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		http.Error(w, "bad JSON: "+err.Error(), http.StatusBadRequest)
		return
	}
	if cfg.Enabled {
		if err := cfg.Target.validate(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		cfg.Account = strings.ToUpper(strings.TrimSpace(cfg.Account))
		if cfg.Account == "" {
			http.Error(w, "account id is required", http.StatusBadRequest)
			return
		}
		if cfg.Key != "" {
			if err := dc09.ValidateKey(cfg.Key); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
		}
		if cfg.IntervalSec < 5 {
			cfg.IntervalSec = 5
		}
	}

	s.mu.Lock()
	if s.hbStop != nil {
		close(s.hbStop)
		s.hbStop = nil
	}
	s.hbConfig = cfg
	if cfg.Enabled {
		stop := make(chan struct{})
		s.hbStop = stop
		go s.runHeartbeat(cfg, stop)
	}
	s.mu.Unlock()
	writeJSON(w, cfg)
}

func (s *Server) runHeartbeat(cfg hbConfig, stop chan struct{}) {
	rq := sendReq{Target: cfg.Target, Account: cfg.Account, Key: cfg.Key, Name: "Heartbeat (NULL)"}
	s.doSend(rq, true, false) // one immediately, then on the interval
	t := time.NewTicker(time.Duration(cfg.IntervalSec) * time.Second)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			s.doSend(rq, true, false)
		}
	}
}

// --------------------------------------------------------------- settings

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		b, err := os.ReadFile(s.settingsPath)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte("{}"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	case http.MethodPut, http.MethodPost:
		b, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))
		if err != nil || !json.Valid(b) {
			http.Error(w, "settings must be valid JSON", http.StatusBadRequest)
			return
		}
		if err := os.MkdirAll(filepath.Dir(s.settingsPath), 0o755); err == nil {
			err = os.WriteFile(s.settingsPath, b, 0o644)
		}
		if err != nil {
			http.Error(w, "could not save settings: "+err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]bool{"saved": true})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// ------------------------------------------------------------------ wiring

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// guard rejects cross-origin browser calls (DNS-rebinding / hostile pages);
// the app itself always calls same-origin so Origin is absent or local.
func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if o := r.Header.Get("Origin"); o != "" &&
			!strings.HasPrefix(o, "http://127.0.0.1:") &&
			!strings.HasPrefix(o, "http://localhost:") {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Handler returns the full HTTP handler; ui is the embedded web UI root.
func (s *Server) Handler(ui fs.FS) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/send", s.handleSend)
	mux.HandleFunc("POST /api/demo", s.handleDemo)
	mux.HandleFunc("/api/heartbeat", s.handleHeartbeat)
	mux.HandleFunc("/api/settings", s.handleSettings)
	mux.HandleFunc("GET /api/stream", s.handleStream)
	// Delays the page's load event when the UI is opened with ?shot=1, so
	// headless-browser screenshots capture the fully rendered state.
	mux.HandleFunc("GET /api/screenshot-wait", func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(1500 * time.Millisecond)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.Handle("/", http.FileServerFS(ui))
	return guard(mux)
}
