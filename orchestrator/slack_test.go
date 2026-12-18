package main

import (
	"database/sql"
	"encoding/json"
	"strings"
	"testing"
)

func TestSlack(t *testing.T) {
	t.Chdir(t.TempDir())
	db, e := sql.Open("sqlite3", ":memory:")
	must(e)
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, e = db.Exec("CREATE TABLE tasks(id TEXT PRIMARY KEY,state TEXT,body BLOB)")
	must(e)
	s := Service{db: db, roots: map[string]string{"alpha": "fixtures/alpha"}}
	s.configure()
	s.cfg = map[string]string{"SLACK_TEAM": "T", "SLACK_USER": "U", "SLACK_DM": "D"}
	var m envelope
	must(json.Unmarshal([]byte(`{"type":"events_api","payload":{"event_id":"e1","team_id":"T","event":{"type":"message","user":"U","channel":"D","ts":"1.0","text":"alpha Get brief.txt"}}}`), &m))
	for i := 0; i < 4; i++ {
		bad := m
		switch i {
		case 0:
			bad.Payload.Team = "X"
		case 1:
			bad.Payload.Event.User = "X"
		case 2:
			bad.Payload.Event.Channel = "Y"
		case 3:
			bad.Payload.Event.Bot = "bot"
		}
		if s.receive(bad) != "" || len(s.list("")) != 0 {
			t.Fatal("unauthorized")
		}
	}
	if !strings.Contains(s.receive(m), "planning") || s.receive(m) != "" || len(s.list("")) != 1 {
		t.Fatal("dedup")
	}
	m.Payload.Event.Thread = "1.0"
	m.Payload.Event.TS = "2.0"
	m.Payload.ID = "e2"
	m.Payload.Event.Text = "edit brief.txt"
	if !strings.Contains(s.receive(m), "planning") {
		t.Fatal("thread")
	}
	task := s.list("ORDER BY rowid DESC")[0]
	task.Action = Action{Project: "alpha", Operation: "EditFile", Path: "brief.txt", Find: "x", Replace: "y"}
	task.Expires = now() + 60000
	task.Digest = task.fingerprint()
	s.save(&task, "review")
	m.Payload.ID = "e3"
	m.Payload.Event.Text = "approve wrong"
	if !strings.Contains(s.receive(m), "Invalid") {
		t.Fatal("bad digest")
	}
	m.Payload.ID = "e4"
	m.Payload.Event.Text = "approve " + task.Digest[:16]
	if !strings.HasPrefix(s.receive(m), "Approved") || !strings.Contains(s.receive(m), "Invalid") {
		t.Fatal("replay")
	}
	if valid(Action{Operation: "GetFile", Path: "../outside"}) || valid(Action{Operation: "Shell", Path: "brief.txt"}) {
		t.Fatal("invalid action")
	}

	m.Payload.ID = "e5"
	m.Payload.Event.Thread = ""
	m.Payload.Event.TS = "5.0"
	m.Payload.Event.Text = "<https://github.com/Example/MyProject|Example/MyProject>\nEnhance login"
	if !strings.Contains(s.receive(m), "coding task queued") {
		t.Fatal("repository intake")
	}
	m.Payload.ID = "e6"
	m.Payload.Event.Thread = "5.0"
	m.Payload.Event.Text = "https://github.com/another/repo"
	if !strings.Contains(s.receive(m), "another repository") {
		t.Fatal("thread escape")
	}
	m.Payload.ID = "e7"
	m.Payload.Event.Text = "stop"
	if !strings.Contains(s.receive(m), "Stop requested") {
		t.Fatal("cancel queued turn")
	}

	m.Payload.ID = "e8"
	m.Payload.Event.Thread = ""
	m.Payload.Event.TS = "8.0"
	m.Payload.Event.Text = "```<https://github.com/Owner/Test_App>\n\nImplement daily comparisons.```"
	if !strings.Contains(s.receive(m), "coding task queued") {
		t.Fatal("fenced repository link")
	}
	failed := s.list("ORDER BY rowid DESC LIMIT 1")[0]
	if failed.Prompt != "Implement daily comparisons." {
		t.Fatal(failed.Prompt)
	}
	s.save(&failed, "failed")
	m.Payload.Event.Thread = "8.0"
	for _, note := range []string{"i have make it public now start working", "retry"} {
		m.Payload.ID = note
		m.Payload.Event.Text = note
		if !strings.Contains(s.receive(m), "retrying the original") {
			t.Fatal("retry")
		}
		next := s.list("ORDER BY rowid DESC LIMIT 1")[0]
		if strings.Count(next.Prompt, failed.Prompt) != 1 || next.Repo != failed.Repo || next.Project != failed.Project || !strings.Contains(next.Prompt, note) {
			t.Fatal("lost original request")
		}
		s.save(&next, "failed")
	}
	m.Payload.ID = "e11"
	m.Payload.Event.Text = "Instead update README only."
	s.receive(m)
	if s.list("ORDER BY rowid DESC LIMIT 1")[0].Prompt != m.Payload.Event.Text {
		t.Fatal("replayed replaced request")
	}
}
