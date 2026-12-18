package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	_ "github.com/ncruces/go-sqlite3/driver"
)

type Action struct {
	Project   string `json:"project"`
	Operation string `json:"operation"`
	Path      string `json:"path"`
	Find      string `json:"find"`
	Replace   string `json:"replace"`
}
type Receipt struct {
	V         int    `json:"v"`
	ID        string `json:"id"`
	Project   string `json:"project"`
	Operation string `json:"operation"`
	Before    string `json:"before"`
	SHA       string `json:"sha256"`
	Size      int    `json:"size"`
	Line      int    `json:"line"`
	Error     string `json:"error"`
}
type Event struct {
	At    int64  `json:"at"`
	State string `json:"state"`
}
type Task struct {
	Repo    string   `json:"repo,omitempty"`
	Session string   `json:"session,omitempty"`
	Updates []Update `json:"updates,omitempty"`

	RootHash string `json:"rootHash,omitempty"`
	Prompt   string `json:"prompt,omitempty"`
	Summary  string `json:"summary,omitempty"`
	Source   string `json:"source,omitempty"`
	Thread   string `json:"thread,omitempty"`

	Action
	ID      string  `json:"id"`
	State   string  `json:"state"`
	Created int64   `json:"created"`
	Expires int64   `json:"expires"`
	Digest  string  `json:"digest"`
	Error   string  `json:"error"`
	Receipt Receipt `json:"receipt"`
	Events  []Event `json:"events"`
}
type Service struct {
	stops map[string]context.CancelFunc
	cfg   map[string]string
	slack string
	limit int

	db          *sql.DB
	mu          sync.Mutex
	busy        map[string]bool
	roots       map[string]string
	token, addr string
}

func now() int64 { return time.Now().UnixMilli() }
func key(n int) string {
	b := make([]byte, n)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b)
}
func hash(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func encode(v any) []byte {
	b, e := json.Marshal(v)
	if e != nil {
		panic(e)
	}
	return b
}
func (t Task) fingerprint() string {
	return hash(encode([]any{1, t.ID, t.Action, t.RootHash, t.Receipt.Before, t.Receipt.SHA, t.Expires}))
}
func must(err error) {
	if err != nil {
		panic(err)
	}
}
func (s *Service) save(t *Task, state string) {
	t.State = state
	t.Events = append(t.Events, Event{now(), state})
	_, err := s.db.Exec("INSERT INTO tasks(id,state,body) VALUES(?,?,?) ON CONFLICT(id) DO UPDATE SET state=excluded.state,body=excluded.body", t.ID, state, encode(t))
	must(err)
	if t.Source == "Slack" && (state == "review" || state == "completed" || state == "failed" || state == "expired" || state == "recovery" || state == "cancelled" || state == "partial" || state == "blocked") {
		_, err = s.db.Exec("INSERT OR IGNORE INTO outbox(id,body) VALUES(?,?)", t.ID+state, encode(t))
		must(err)
	}
}
func (s *Service) list(where string, args ...any) []Task {
	rows, err := s.db.Query("SELECT body FROM tasks "+where, args...)
	must(err)
	defer rows.Close()
	out := []Task{}
	for rows.Next() {
		var t Task
		var b []byte
		must(rows.Scan(&b))
		must(json.Unmarshal(b, &t))
		out = append(out, t)
	}
	must(rows.Err())
	return out
}
func (s *Service) recover() {
	for _, t := range s.list("WHERE state='running'") {
		t.Error = "Interrupted. Inspect the target and backup before resubmitting."
		s.save(&t, "recovery")
	}
}
func (s *Service) tick() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.list("WHERE state IN ('queued','approved','review') ORDER BY rowid") {
		if t.Expires != 0 && t.Expires <= now() {
			s.save(&t, "expired")
			continue
		}
		if t.State == "review" || s.busy[t.Project] || len(s.busy) >= s.limit {
			continue
		}
		authorized := t.State == "approved"
		s.busy[t.Project] = true
		s.save(&t, "running")
		if t.Operation == "Code" {
			if s.stops == nil {
				s.stops = map[string]context.CancelFunc{}
			}
			ctx, cancel := context.WithCancel(context.Background())
			s.stops[t.ID] = cancel
			go s.code(ctx, t)
		} else if t.Operation == "Plan" {
			go s.plan(t)
		} else {
			go s.execute(t, authorized)
		}
	}
}
func (s *Service) execute(t Task, authorized bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	op := t.Operation
	if op == "EditFile" && !authorized {
		op = "PreviewEdit"
	}
	req := map[string]any{"v": 1, "operation": op, "id": t.ID, "project": t.Project, "path": t.Path, "find": t.Find, "replace": t.Replace, "expected": t.Receipt.Before}
	var r Receipt
	state := "failed"
	if op == "EditFile" && (!authorized || t.RootHash != hash([]byte(s.root(t.Project))) || t.Digest != t.fingerprint() || now() >= t.Expires) {
		t.Error = "Approval expired or changed."
	} else {
		cmd := exec.CommandContext(ctx, "python", "-I", "runners/runner.py")
		cmd.Stdin = strings.NewReader(string(encode(req)))
		cmd.Env = []string{}
		for _, name := range []string{"SystemRoot", "TEMP", "TMP", "PATH", "LANG"} {
			if v := os.Getenv(name); v != "" {
				cmd.Env = append(cmd.Env, name+"="+v)
			}
		}
		output, err := cmd.Output()
		if err != nil || json.Unmarshal(output, &r) != nil {
			t.Error = "Runner unavailable or interrupted."
			if authorized {
				state = "recovery"
			}
		} else if r.Error != "" {
			t.Error = r.Error
			if authorized && !strings.HasPrefix(r.Error, "File changed since preview") {
				state = "recovery"
			}
		} else if r.V != 1 || r.ID != t.ID || r.Project != t.Project || r.Operation != op || len(r.SHA) != 64 || len(r.Before) != 64 {
			state = "recovery"
			t.Error = "Receipt identity mismatch."
		} else if op == "PreviewEdit" {
			t.Receipt = r
			t.RootHash = hash([]byte(s.root(t.Project)))
			t.Expires = now() + 600000
			t.Digest = t.fingerprint()
			state = "review"
		} else {
			verified := false
			if op == "GetFile" {
				b, e := os.ReadFile(filepath.Join(".runtime", "artifacts", t.ID))
				verified = e == nil && len(b) == r.Size && hash(b) == r.SHA && r.SHA == r.Before
			} else {
				b, e := os.ReadFile(filepath.Join(".runtime", "backups", t.ID))
				verified = e == nil && hash(b) == r.Before && r.Before == t.Receipt.Before && r.SHA == t.Receipt.SHA && r.SHA == hash([]byte(strings.Replace(string(b), t.Find, t.Replace, 1)))
			}
			if verified {
				t.Receipt = r
				state = "completed"
			} else {
				state = "recovery"
				t.Error = "Integrity check failed."
			}
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.save(&t, state)
	delete(s.busy, t.Project)
}
func jsonOut(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(encode(data))
}
func fail(w http.ResponseWriter, status int, message string) {
	jsonOut(w, status, map[string]string{"error": message})
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 24000))
	dec.DisallowUnknownFields()
	return dec.Decode(v) == nil && dec.Decode(new(any)) == io.EOF
}

var idPattern = regexp.MustCompile("^[0-9a-f]{24}$")

func (s *Service) api(w http.ResponseWriter, r *http.Request) {
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+s.token)) != 1 {
		fail(w, 401, "Local session required.")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.URL.Path == "/api/tasks" {
		if r.Method == "GET" {
			jsonOut(w, 200, map[string]any{"tasks": s.list("ORDER BY rowid DESC LIMIT 100"), "projects": s.roots, "slack": s.slack, "provider": provider()})
			return
		}
		var in struct {
			Action
			Prompt string `json:"prompt"`
		}
		if r.Method != "POST" || !decode(w, r, &in) || s.roots[in.Project] == "" || !((in.Operation == "Plan" || in.Operation == "Code") && len(strings.TrimSpace(in.Prompt)) > 0 && len(in.Prompt) <= 4000 || valid(in.Action) && in.Prompt == "") {
			fail(w, 400, "Check the project, file and operation.")
			return
		}
		if len(s.list("WHERE state IN ('running','queued','approved','review') LIMIT 10")) >= 10 {
			fail(w, 429, "Queue full. Finish or cancel pending tasks.")
			return
		}
		t := Task{ID: key(12), Created: now(), Action: in.Action, Prompt: in.Prompt, Source: "Dashboard"}
		if t.Operation == "Code" {
			t.Thread = "dashboard-" + t.Project
		}
		s.save(&t, "queued")
		jsonOut(w, 202, t)
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/tasks/"), "/")
	if len(parts) != 2 || !idPattern.MatchString(parts[0]) || !strings.HasPrefix(r.URL.Path, "/api/tasks/") {
		fail(w, 404, "Unknown route.")
		return
	}
	rows := s.list("WHERE id=?", parts[0])
	if len(rows) != 1 {
		fail(w, 404, "Unknown task.")
		return
	}
	t := rows[0]
	if parts[1] == "artifact" && r.Method == "GET" && t.State == "completed" && t.Operation == "GetFile" {
		data, e := os.ReadFile(filepath.Join(".runtime", "artifacts", t.ID))
		if e != nil || hash(data) != t.Receipt.SHA {
			fail(w, 409, "Artifact unavailable or modified.")
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write(data)
		return
	}
	if r.Method != "POST" {
		fail(w, 405, "Action unavailable.")
		return
	}
	switch parts[1] {
	case "approve":
		var d struct {
			Digest string `json:"digest"`
		}
		if !decode(w, r, &d) || t.State != "review" || t.Expires <= now() || d.Digest != t.Digest || t.fingerprint() != d.Digest {
			fail(w, 409, "Approval invalid or expired.")
			return
		}
		s.save(&t, "approved")
	case "cancel":
		if r.ContentLength != 0 && !decode(w, r, &struct{}{}) {
			fail(w, 400, "Unexpected cancellation data.")
			return
		}
		if stop := s.stops[t.ID]; stop != nil && t.State == "running" {
			stop()
			jsonOut(w, 202, t)
			return
		}
		if t.State != "review" && t.State != "queued" && t.State != "approved" {
			fail(w, 409, "Task is no longer pending.")
			return
		}
		s.save(&t, "cancelled")
	default:
		fail(w, 404, "Unknown action.")
		return
	}
	jsonOut(w, 200, t)
}
func main() {
	must(os.MkdirAll(".runtime", 0700))
	addr := os.Getenv("V2_PORT")
	if addr == "" {
		addr = "8792"
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:"+addr)
	must(err)
	db, err := sql.Open("sqlite3", ".runtime/v2.sqlite")
	must(err)
	db.SetMaxOpenConns(1)
	_, err = db.Exec("CREATE TABLE IF NOT EXISTS tasks(id TEXT PRIMARY KEY,state TEXT NOT NULL,body BLOB NOT NULL)")
	must(err)
	s := &Service{db: db, busy: map[string]bool{}, token: key(32), addr: ln.Addr().String()}
	b, err := os.ReadFile("projects.json")
	must(err)
	must(json.Unmarshal(b, &s.roots))
	for id, root := range s.roots {
		if root != "fixtures/"+id || !regexp.MustCompile("^[a-z][a-z0-9-]{0,31}$").MatchString(id) {
			log.Fatal("Invalid fixture registry")
		}
	}
	s.configure()
	s.recover()
	if s.cfg["SLACK_ENABLED"] == "true" {
		go s.connectSlack()
		go s.deliver()
	}
	ui := http.FileServer(http.Dir("dashboard/dist"))
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != s.addr || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+s.addr) {
			http.Error(w, "Local requests only", 403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			s.api(w, r)
			return
		}
		ui.ServeHTTP(w, r)
	})
	must(os.WriteFile(".runtime/session", []byte("http://"+s.addr+"/#"+s.token), 0600))
	go func() {
		for {
			s.tick()
			time.Sleep(400 * time.Millisecond)
		}
	}()
	log.Println("TaskForge listening on", s.addr)
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second}
	if err = srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
