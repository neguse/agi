package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLiveSessions(t *testing.T) {
	home := t.TempDir()
	sessions := filepath.Join(home, ".claude", "sessions")
	write(t, filepath.Join(sessions, "1.json"), `{"pid":1,"sessionId":"old","kind":"interactive","updatedAt":100}`)
	write(t, filepath.Join(sessions, "2.json"), `{"pid":2,"sessionId":"new","kind":"interactive","updatedAt":200}`)
	write(t, filepath.Join(sessions, "4.json"), `{"pid":4,"sessionId":"bg","kind":"background","updatedAt":400}`)
	write(t, filepath.Join(sessions, "5.json"), `{"pid":5,"sessionId":"no terminal","kind":"interactive","updatedAt":500}`)
	write(t, filepath.Join(sessions, "6.json"), `{"pid":66,"sessionId":"other pid","kind":"interactive","updatedAt":600}`)
	// t3 の claude は sessions/3.json を書く前か、もう消した
	fg := map[string]int{"t1": 1, "t2": 2, "t3": 3, "t4": 4, "t6": 6}
	var got []string
	for _, l := range liveSessions(home, fg) {
		got = append(got, l.terminal+" "+l.SessionID)
	}
	if want := []string{"t2 new", "t1 old"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestReadTranscript(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	write(t, path, strings.Join([]string{
		`{"type":"system","content":"\"entrypoint\":\"sdk-cli\" inside a string"}`,
		`{"type":"user","cwd":"/w/first","entrypoint":"cli","message":{"content":"hi"}}`,
		`{"type":"user","cwd":"/w/later","entrypoint":"cli"}`,
		`{"type":"ai-title","aiTitle":"old title"}`,
		`{"type":"last-prompt","lastPrompt":"latest\nprompt"}`,
		`{"type":"ai-title","aiTitle":"new title"}`,
	}, "\n"))
	got, err := readTranscript(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := (transcript{entrypoint: "cli", cwd: "/w/first", title: "new title"}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestTitleOrder(t *testing.T) {
	for _, c := range []struct {
		name  string
		lines []string
		want  string
	}{
		{"a name beats the AI title", []string{`{"type":"custom-title","customTitle":"mine"}`, `{"type":"ai-title","aiTitle":"ai"}`}, "mine"},
		{"the last prompt when untitled", []string{`{"type":"last-prompt","lastPrompt":"  fix\tthe   build "}`}, "fix the build"},
		{"a dash when nothing is there", []string{`{"type":"user","entrypoint":"cli","cwd":"/w"}`}, "-"},
		{"long titles are cut", []string{`{"type":"ai-title","aiTitle":"` + strings.Repeat("あ", 70) + `"}`}, strings.Repeat("あ", 60)},
	} {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "s.jsonl")
			write(t, path, strings.Join(c.lines, "\n")+"\n")
			got, err := readTranscript(path)
			if err != nil {
				t.Fatal(err)
			}
			if got.title != c.want {
				t.Errorf("got %q, want %q", got.title, c.want)
			}
		})
	}
}

func TestStoppedSessions(t *testing.T) {
	home := t.TempDir()
	projects := filepath.Join(home, ".claude", "projects")
	w := filepath.ToSlash(home)
	gone := filepath.ToSlash(filepath.Join(home, "gone"))
	now := time.Now()
	for i, s := range []struct{ dir, id, entrypoint, cwd string }{
		{"-w-a", "a1", "cli", w},
		{"-w-a", "a2", "sdk-cli", w},
		{"-w-b", "b1", "cli", w},
		{"-w-gone", "g1", "cli", gone},
		{"-w-b", "b2", "cli", w},
		{"-w-b", "b3", "cli", w},
	} {
		path := filepath.Join(projects, s.dir, s.id+".jsonl")
		write(t, path, `{"type":"user","cwd":"`+s.cwd+`","entrypoint":"`+s.entrypoint+`"}`+"\n")
		// 後に並べたものほど新しい
		mod := now.Add(time.Duration(i) * time.Minute)
		if err := os.Chtimes(path, mod, mod); err != nil {
			t.Fatal(err)
		}
	}
	// 会話の記録の下にある sub-agent の記録は数えない
	write(t, filepath.Join(projects, "-w-b", "b3", "subagents", "x.jsonl"), `{"type":"user","cwd":"/w","entrypoint":"cli"}`)
	ss, err := stoppedSessions(home, map[string]bool{"b2": true}, 2)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, s := range ss {
		ids = append(ids, s.id)
	}
	if want := []string{"b3", "b1"}; !reflect.DeepEqual(ids, want) {
		t.Errorf("got %v, want %v", ids, want)
	}
}

func TestPlace(t *testing.T) {
	for dir, want := range map[string]string{
		"/home/u/ghq/github.com/o/r": "github.com/o/r",
		"/home/u/work":               "~/work",
		"/home/u":                    "~",
		"/home/user2/x":              "/home/user2/x",
		"/tmp":                       "/tmp",
	} {
		if got := place("/home/u", dir); got != want {
			t.Errorf("place(%q) = %q, want %q", dir, got, want)
		}
	}
}
