package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRegistration(t *testing.T) {
	id, url, msg := repository("<https://github.com/Example/Test_App.git|GitHub>\nfix the UI")
	if url != "https://github.com/example/test_app" || msg != "fix the UI" || !strings.HasPrefix(id, "test-app-") {
		t.Fatal(id, url, msg)
	}
	same, _, _ := repository("https://github.com/example/test_app")
	other, _, _ := repository("https://github.com/other/test_app")
	if id != same || id == other {
		t.Fatal("collision")
	}
	for _, bad := range []string{"https://evil.org/example/test_app", "https://github.com/user/name/tree/main", "https://github.com/user/name?token=1", "https://github.com/user/../../etc", "https://github.com@evil.io/user/name"} {
		if id, _, _ := repository(bad); id != "" {
			t.Fatal(bad)
		}
	}
}
func TestLiveCoding(t *testing.T) {
	if os.Getenv("WFH_LIVE_TEST") != "yes" {
		t.Skip("uses public GitHub and two Codex turns")
	}
	schema, e := os.ReadFile("../contracts/coding.json")
	must(e)
	work := t.TempDir()
	t.Chdir(work)
	must(os.Mkdir(".runtime", 0700))
	must(os.Mkdir("contracts", 0700))
	must(os.WriteFile("contracts/coding.json", schema, 0600))
	old := projectsDir
	defer func() { projectsDir = old }()
	projectsDir = filepath.Join(work, "checkouts")
	db, e := sql.Open("sqlite3", ".runtime/worker.sqlite")
	must(e)
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, e = db.Exec("CREATE TABLE tasks(id TEXT PRIMARY KEY,state TEXT,body BLOB)")
	must(e)
	s := Service{db: db, roots: map[string]string{}, busy: map[string]bool{}}
	s.configure()
	s.cfg = map[string]string{"SLACK_TEAM": "T", "SLACK_USER": "U", "SLACK_DM": "D"}
	var m envelope
	m.Type = "events_api"
	p := &m.Payload
	p.ID = "one"
	p.Team = "T"
	p.Event.Channel = "D"
	p.Event.Type = "message"
	p.Event.User = "U"
	p.Event.TS = "1.0"
	p.Event.Text = "<https://github.com/octocat/Hello-World|Hello-World> Create hello.py printing hello, run it with python and verify. Remember test word ginkgo73 for the next turn without saving it to disk."
	run := func() Task {
		if !strings.Contains(s.receive(m), "coding task queued") {
			t.Fatal("routing")
		}
		s.tick()
		for i := 0; i < 600; i++ {
			time.Sleep(300 * time.Millisecond)
			s.mu.Lock()
			task := s.list("ORDER BY rowid DESC LIMIT 1")[0]
			s.mu.Unlock()
			if task.State == "running" {
				continue
			}
			t.Log(task.State, task.Error, task.Summary)
			if task.State != "completed" {
				t.Fatal(task.Error)
			}
			return task
		}
		t.Fatal("timeout")
		return Task{}
	}
	first := run()
	if _, e := os.Stat(filepath.Join(s.roots[first.Project], "hello.py")); e != nil {
		t.Fatal(e)
	}
	p.ID = "two"
	p.Event.Thread = "1.0"
	p.Event.TS = "2.0"
	p.Event.Text = "Report my remembered test word in the summary. No file changes."
	second := run()
	if first.Session == "" || first.Session != second.Session || !strings.Contains(second.Summary, "ginkgo73") {
		t.Fatal("session")
	}
	var count int
	must(db.QueryRow("SELECT count(*) FROM outbox").Scan(&count))
	if count < 6 {
		t.Fatal("missing progress")
	}
	t.Log("outbox events", count)
}
