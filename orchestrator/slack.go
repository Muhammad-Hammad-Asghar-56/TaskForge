package main

import (
	"encoding/json"
	"fmt"
	"github.com/gorilla/websocket"
	"html"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

func (s *Service) configure() {
	s.cfg = map[string]string{}
	s.slack = "Offline"
	if b, e := os.ReadFile(".runtime/settings.json"); e == nil {
		must(json.Unmarshal(b, &s.cfg))
	}
	if b, e := os.ReadFile(".runtime/projects.json"); e == nil {
		var roots map[string]string
		must(json.Unmarshal(b, &roots))
		for id, p := range roots {
			if !regexp.MustCompile("^[a-z][a-z0-9-]{0,31}$").MatchString(id) || s.roots[id] != "" || !strings.HasPrefix(filepath.ToSlash(filepath.Clean(p)), "D:/Work/") {
				log.Fatal("Invalid project mapping")
			}
			s.roots[id] = p
		}
	}
	s.limit, _ = strconv.Atoi(s.cfg["MAX_PARALLEL"])
	if s.limit < 1 || s.limit > 8 {
		s.limit = 2
	}
	_, err := s.db.Exec("CREATE TABLE IF NOT EXISTS outbox(id TEXT PRIMARY KEY,body BLOB NOT NULL)")
	must(err)
}

type slackResult struct {
	OK    bool
	URL   string
	Team  string `json:"team_id"`
	TS    string
	Error string
}

func (s *Service) call(method string, values url.Values) slackResult {
	token := s.cfg["SLACK_BOT_TOKEN"]
	if method == "apps.connections.open" {
		token = s.cfg["SLACK_APP_TOKEN"]
	}
	req, _ := http.NewRequest("POST", "https://slack.com/api/"+method, strings.NewReader(values.Encode()))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := http.Client{Timeout: 10 * time.Second}
	r, e := client.Do(req)
	var result slackResult
	if e == nil {
		defer r.Body.Close()
		json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&result)
	}
	return result
}
func (s *Service) status(v string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.slack != v {
		s.slack = v
		log.Print("Slack ", v)
	}
}
func (s *Service) connectSlack() {
	for {
		s.status("Connecting")
		if res := s.call("auth.test", nil); res.OK && res.Team == s.cfg["SLACK_TEAM"] && res.Team != "" {
			opened := s.call("apps.connections.open", nil)
			if opened.OK && strings.HasPrefix(opened.URL, "wss://") {
				s.listen(opened.URL)
			}
		}
		s.status("Reconnecting")
		time.Sleep(6 * time.Second)
	}
}

type envelope struct {
	ID      string `json:"envelope_id"`
	Type    string
	Payload struct {
		Team  string `json:"team_id"`
		ID    string `json:"event_id"`
		Event struct {
			Type, User, Channel, Text, Subtype, TS string
			Bot                                    string `json:"bot_id"`
			Thread                                 string `json:"thread_ts"`
		}
	}
}

func (s *Service) listen(endpoint string) {
	c, _, e := websocket.DefaultDialer.Dial(endpoint, nil)
	if e != nil {
		return
	}
	defer c.Close()
	c.SetReadLimit(2 << 20)
	reset := func() { c.SetReadDeadline(time.Now().Add(90 * time.Second)) }
	ping := c.PingHandler()
	c.SetPingHandler(func(data string) error { reset(); return ping(data) })
	for {
		reset()
		var m envelope
		if c.ReadJSON(&m) != nil || m.Type == "disconnect" {
			return
		}
		if m.Type == "hello" {
			s.status("Connected")
		}
		if m.ID == "" {
			continue
		}
		msg := s.receive(m)
		c.SetWriteDeadline(time.Now().Add(2 * time.Second))
		if c.WriteJSON(map[string]string{"envelope_id": m.ID}) != nil {
			return
		}
		if msg != "" {
			thread := m.Payload.Event.Thread
			if thread == "" {
				thread = m.Payload.Event.TS
			}
			go s.reply(msg, thread)
		}
	}
}

var retryCheckout = regexp.MustCompile(`(?i)\b(retry|try again|start working|now start|continue|proceed|resume|public now|now public|made it public|make it public)\b`)
var codingVerb = regexp.MustCompile(`(?i)^(please +)?(implement|develop|enhance|refactor|debug|build|fix|redesign|test|review|audit|create|update|add)\b`)

func (s *Service) receive(m envelope) string {
	p := m.Payload
	e := p.Event
	if m.Type != "events_api" || p.ID == "" || p.Team == "" || p.Team != s.cfg["SLACK_TEAM"] || e.Type != "message" || e.Bot != "" || e.Subtype != "" || e.User == "" || e.User != s.cfg["SLACK_USER"] || e.Channel == "" || e.Channel != s.cfg["SLACK_DM"] || e.TS == "" {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id := hash([]byte(p.Team + p.ID))[:24]
	if len(s.list("WHERE id=?", id)) != 0 {
		return ""
	}
	txt := strings.TrimSpace(html.UnescapeString(e.Text))
	txt = strings.TrimPrefix(txt, "v2 ")
	if len(txt) >= 10 && strings.EqualFold(txt[:10], "taskforge ") {
		txt = strings.TrimSpace(txt[10:])
	}
	parts := strings.Fields(txt)
	if len(parts) == 0 {
		return ""
	}
	if txt == "stop" && e.Thread != "" {
		for _, job := range s.list("WHERE state IN ('queued','running') ORDER BY rowid") {
			if job.Source == "Slack" && job.Thread == e.Thread && job.Operation == "Code" {
				if job.State == "queued" {
					s.save(&job, "cancelled")
				} else if stop := s.stops[job.ID]; stop != nil {
					stop()
				}
				return "Stop requested for #" + job.ID[:8] + ". Check local changes before continuing."
			}
		}
		return "No active coding turn in this thread."
	}
	if parts[0] == "approve" || parts[0] == "cancel" {
		if len(parts) != 2 {
			return "Use the exact approval or cancellation code from the preview."
		}
		for _, t := range s.list("WHERE state='review'") {
			if t.Source == "Slack" && t.Expires > now() && t.Digest == t.fingerprint() && parts[1] == t.Digest[:16] {
				if parts[0] == "approve" {
					s.save(&t, "approved")
					return "Approved. Verifying the project file."
				}
				s.save(&t, "cancelled")
				return ""
			}
		}
		return "Invalid or expired approval code."
	}
	project := parts[0]
	prompt := strings.TrimSpace(strings.TrimPrefix(txt, project))
	thread := e.TS
	operation := "Plan"
	repo := ""
	bound := false
	var pending Task
	if e.Thread != "" {
		thread = e.Thread
		for _, prev := range s.list("WHERE json_extract(CAST(body AS TEXT),'$.thread')=? ORDER BY rowid DESC LIMIT 1", thread) {
			if prev.Source == "Slack" {
				bound = true
				project = prev.Project
				prompt = txt
				repo = prev.Repo
				if prev.Operation == "Code" && prev.State == "failed" && prev.Repo != "" && prev.Session == "" && prev.RootHash == "" {
					pending = prev
				}
				if prev.Operation == "Code" {
					operation = "Code"
				}
			}
		}
	}
	name, origin, request := repository(txt)
	if bound && origin != "" && name != project {
		return "This thread belongs to " + project + ". Send a new top-level DM for another repository."
	}
	if origin != "" {
		project = name
		repo = origin
		prompt = request
		operation = "Code"
		if prompt == "" {
			prompt = "Inspect this checkout and summarize its structure and how to run it. Make no changes."
		}
	} else if strings.HasPrefix(prompt, "code ") {
		operation = "Code"
		prompt = strings.TrimSpace(strings.TrimPrefix(prompt, "code "))
	} else if strings.HasPrefix(prompt, "file ") {
		operation = "Plan"
		prompt = strings.TrimSpace(strings.TrimPrefix(prompt, "file "))
	} else if (!bound && strings.HasPrefix(s.roots[project], projectsDir+"/")) || codingVerb.MatchString(prompt) {
		operation = "Code"
	}
	resumed := ""
	if pending.ID != "" && operation == "Code" && (retryCheckout.MatchString(prompt) || (origin != "" && request == "")) && !strings.Contains(strings.ToLower(prompt), "instead") {
		resumed = pending.ID[:8]
		original := strings.SplitN(pending.Prompt, "\n\nCheckout retry note: ", 2)[0]
		if origin != "" && request == "" {
			prompt = original
		} else {
			prompt = original + "\n\nCheckout retry note: " + prompt
		}
	}
	if (s.roots[project] == "" && repo == "") || prompt == "" || (len(prompt) > 4000 && resumed == "") {
		names := []string{}
		for n := range s.roots {
			names = append(names, n)
		}
		sort.Strings(names)
		return "TaskForge • " + strings.Join(names, ", ") + "\nSend a public GitHub URL and task, or use PROJECT code TASK. File example\nalpha Get a snapshot of brief.txt\nReply in that thread to reuse the project."
	}
	if len(s.list("WHERE state IN ('queued','running','approved','review') LIMIT 10")) >= 10 {
		return "Queue full. Finish or cancel a task first."
	}
	t := Task{ID: id, Created: now(), Action: Action{Project: project, Operation: operation}, Repo: repo, Prompt: prompt, Thread: thread, Source: "Slack"}
	s.save(&t, "queued")
	if operation == "Code" {
		if resumed != "" {
			return "TaskForge • " + project + " • retrying the original request from #" + resumed + " as #" + id[:8]
		}
		return "TaskForge • " + project + " • coding task queued #" + id[:8] + ". Reply in this thread to continue."
	}
	return "TaskForge • " + project + " • planning #" + id[:8]
}
func (s *Service) reply(msg, thread string) bool {
	return s.call("chat.postMessage", url.Values{"channel": {s.cfg["SLACK_DM"]}, "text": {msg}, "thread_ts": {thread}, "mrkdwn": {"false"}, "parse": {"none"}, "unfurl_links": {"false"}, "unfurl_media": {"false"}}).OK
}
func describe(t Task) string {
	if t.Operation == "Code" {
		prefix := "TaskForge • #" + t.ID[:8] + " • " + t.Project + " • " + t.State + "\n"
		if t.State == "running" && len(t.Updates) > 0 {
			return prefix + t.Updates[len(t.Updates)-1].Text
		}
		return prefix + t.Error + t.Summary
	}
	info := fmt.Sprintf("TaskForge • #%s • %s • %s • %s\n%s", t.ID[:8], t.Project, t.State, t.Path, t.Error)
	if t.State == "review" {
		return info + fmt.Sprintf("Line %d\nFind %q\nReplace with %q\nConfirm within 10 minutes\napprove %s\nor cancel %s", t.Receipt.Line, t.Find, t.Replace, t.Digest[:16], t.Digest[:16])
	}
	if t.State == "completed" {
		if t.Operation == "GetFile" {
			info += "Download the snapshot in Open TaskForge.cmd.\n"
		}
		info += "Verified SHA-256 " + t.Receipt.SHA
	}
	return info
}
func (s *Service) deliver() {
	for {
		time.Sleep(time.Second)
		s.mu.Lock()
		ready := s.slack == "Connected"
		s.mu.Unlock()
		if !ready {
			continue
		}
		var id string
		var data []byte
		var t Task
		if s.db.QueryRow("SELECT id,body FROM outbox ORDER BY rowid LIMIT 1").Scan(&id, &data) != nil || json.Unmarshal(data, &t) != nil {
			continue
		}
		if (t.State == "review" && now() >= t.Expires) || s.reply(describe(t), t.Thread) {
			s.db.Exec("DELETE FROM outbox WHERE id=?", id)
		} else {
			log.Print("Slack delivery pending")
			time.Sleep(time.Minute)
		}
	}
}
