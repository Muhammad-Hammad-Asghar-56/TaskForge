package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var projectsDir = "D:/Work/WFH-V2-Projects"

var gitURL = regexp.MustCompile(`(?i)https://github\.com/([a-z0-9][a-z0-9-]{0,38})/([a-z0-9_][a-z0-9._-]{0,99})/?$`)
var slackLink = regexp.MustCompile(`<(https://[^|> ]+)(?:\|[^>]*)?>`)
var markdownLink = regexp.MustCompile(`\[[^\]\n]*\]\((https://github\.com/[^ )\n]+)\)`)
var slugChars = regexp.MustCompile("[^a-z0-9]+")

func repository(txt string) (string, string, string) {
	txt = strings.TrimSpace(txt)
	if strings.HasPrefix(txt, "```") && strings.HasSuffix(txt, "```") && len(txt) >= 6 {
		txt = strings.TrimSpace(txt[3 : len(txt)-3])
	}
	txt = markdownLink.ReplaceAllString(slackLink.ReplaceAllString(txt, "$1"), "$1")
	for _, token := range strings.Fields(txt) {
		word := strings.Trim(strings.Trim(token, "`"), "()<>.,;\"")
		match := gitURL.FindStringSubmatch(word)
		if match == nil || match[0] != word {
			continue
		}
		name := strings.TrimSuffix(strings.ToLower(match[2]), ".git")
		if name == "" || strings.Contains(name, "..") {
			continue
		}
		origin := "https://github.com/" + strings.ToLower(match[1]) + "/" + name
		slug := strings.Trim(slugChars.ReplaceAllString(name, "-"), "-")
		if slug == "" || slug[0] < 'a' {
			slug = "repo-" + slug
		}
		if len(slug) > 21 {
			slug = slug[:21]
		}
		return slug + "-" + hash([]byte(origin))[:9], origin, strings.TrimSpace(strings.Replace(txt, token, "", 1))
	}
	return "", "", txt
}

func (s *Service) root(id string) string { s.mu.Lock(); defer s.mu.Unlock(); return s.roots[id] }
func safeDir(p string) bool {
	a, e := filepath.Abs(p)
	if e != nil {
		return false
	}
	b, e := filepath.EvalSymlinks(a)
	if e != nil || !strings.EqualFold(a, b) {
		return false
	}
	info, e := os.Stat(a)
	return e == nil && info.IsDir()
}
func gitCommand(ctx context.Context, dir string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "core.hooksPath=NUL", "-c", "credential.interactive=false", "-c", "http.followRedirects=false", "-c", "protocol.allow=never", "-c", "protocol.https.allow=always"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(agentEnv(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=NUL")
	return cmd
}
func (s *Service) checkout(parent context.Context, t Task) (string, error) {
	root := s.root(t.Project)
	if t.Repo == "" {
		if root == "" || !safeDir(root) {
			return "", errors.New("Project folder is missing or redirected.")
		}
		return filepath.Abs(root)
	}
	id, url, _ := repository(t.Repo)
	if id != t.Project || url != t.Repo {
		return "", errors.New("Invalid GitHub repository.")
	}
	if os.MkdirAll(projectsDir, 0700) != nil || !safeDir(projectsDir) {
		return "", errors.New("Cannot open the projects directory.")
	}
	target := filepath.Join(projectsDir, id)
	ctx, cancel := context.WithTimeout(parent, 4*time.Minute)
	defer cancel()
	if root != "" && !strings.EqualFold(filepath.Clean(root), target) {
		return "", errors.New("Project name collision.")
	}
	if _, err := os.Lstat(target); os.IsNotExist(err) {
		if root != "" {
			return "", errors.New("Registered folder missing. Restore it before retrying.")
		}
		temp, e := os.MkdirTemp(projectsDir, ".clone-")
		if e != nil {
			return "", errors.New("Cannot create checkout.")
		}
		defer os.RemoveAll(temp)
		if gitCommand(ctx, projectsDir, "clone", "--quiet", "--no-recurse-submodules", "--", url+".git", temp).Run() != nil {
			return "", errors.New("Clone failed. Check the public GitHub URL and connection. Private credentials are disabled. After fixing access, reply retry in this thread to rerun the original request.")
		}
		if os.Rename(temp, target) != nil {
			return "", errors.New("Cannot install checkout. Existing folder preserved.")
		}
	}
	if !safeDir(target) || !safeDir(filepath.Join(target, ".git")) {
		return "", errors.New("Unexpected checkout directory.")
	}
	actual, e := gitCommand(ctx, target, "remote", "get-url", "origin").Output()
	if e != nil || strings.TrimSpace(string(actual)) != url+".git" {
		return "", errors.New("Origin mismatch. Existing folder preserved.")
	}
	if root == "" {
		s.mu.Lock()
		defer s.mu.Unlock()
		registry := map[string]string{}
		file := ".runtime/projects.json"
		if b, e := os.ReadFile(file); e == nil {
			if json.Unmarshal(b, &registry) != nil || registry == nil {
				return "", errors.New("Invalid registry.")
			}
		} else if !os.IsNotExist(e) {
			return "", e
		}
		registry[id] = filepath.ToSlash(target)
		if os.WriteFile(file+".tmp", encode(registry), 0600) != nil || os.Rename(file+".tmp", file) != nil {
			return "", errors.New("Could not save project registration.")
		}
		s.roots[id] = registry[id]
	}
	return target, nil
}
