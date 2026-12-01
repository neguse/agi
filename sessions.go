package main

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Claude Code が home に書くもののうち、agi が読むもの。
// ~/.claude/sessions/<pid>.json は、動いている claude が 1 つずつ書き、終わると消す。
// ~/.claude/projects/<始めた場所>/<session id>.jsonl は会話の記録で、終わっても残る。

// live は、hc の端末で動いている claude 1 つ。
type live struct {
	terminal  string // hc の address
	PID       int    `json:"pid"`
	SessionID string `json:"sessionId"`
	CWD       string `json:"cwd"`
	Status    string `json:"status"`
	Version   string `json:"version"`
	Kind      string `json:"kind"`
	UpdatedAt int64  `json:"updatedAt"`
}

// liveSessions は、foreground（hc の端末 → 前に出ている claude の pid）のうち、~/.claude/sessions/<pid>.json があるものを、最近動いた順に返す。
// 動いているかは hc が見るので、OS ごとにプロセスを調べなくてよい。
func liveSessions(home string, foreground map[string]int) []live {
	var ls []live
	for t, pid := range foreground {
		b, err := os.ReadFile(sessionFile(home, pid))
		if err != nil {
			continue // claude が書く前か、終わって消えた
		}
		l := live{terminal: t}
		if json.Unmarshal(b, &l) != nil || l.Kind != "interactive" || l.PID != pid {
			continue
		}
		ls = append(ls, l)
	}
	slices.SortFunc(ls, func(a, b live) int { return cmp.Compare(b.UpdatedAt, a.UpdatedAt) })
	return ls
}

// sessionFile は、動いている claude が書き、終わると消すファイル。
func sessionFile(home string, pid int) string {
	return filepath.Join(home, ".claude", "sessions", fmt.Sprintf("%d.json", pid))
}

// transcript は、会話の記録から agi が見せるもの。
type transcript struct {
	entrypoint string // 始めた口。人が端末で始めたものは cli
	cwd        string // 始めた場所。記録はここに結びつくので、再開もここでする
	title      string
}

var (
	titleLines = [][]byte{[]byte(`{"type":"custom-title"`), []byte(`{"type":"ai-title"`), []byte(`{"type":"last-prompt"`)}
	entryKey   = []byte(`"entrypoint":`)
)

// readTranscript は、会話の記録を頭から一度だけ読む。
// 題は、名前を付けていればその名前、なければ Claude が付けた題、それもなければ最後に送った文。どれも最後に書かれたものを使う。
func readTranscript(path string) (transcript, error) {
	f, err := os.Open(path)
	if err != nil {
		return transcript{}, err
	}
	defer f.Close()
	var t transcript
	var custom, ai, prompt string
	r := bufio.NewReaderSize(f, 1<<20)
	for {
		line, err := r.ReadBytes('\n')
		switch {
		case slices.ContainsFunc(titleLines, func(p []byte) bool { return bytes.HasPrefix(line, p) }):
			var v struct {
				CustomTitle string `json:"customTitle"`
				AITitle     string `json:"aiTitle"`
				LastPrompt  string `json:"lastPrompt"`
			}
			if json.Unmarshal(line, &v) == nil {
				custom, ai, prompt = cmp.Or(v.CustomTitle, custom), cmp.Or(v.AITitle, ai), cmp.Or(v.LastPrompt, prompt)
			}
		case t.entrypoint == "" && bytes.Contains(line, entryKey):
			var v struct {
				Entrypoint string `json:"entrypoint"`
				CWD        string `json:"cwd"`
			}
			if json.Unmarshal(line, &v) == nil {
				t.entrypoint, t.cwd = v.Entrypoint, v.CWD
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return transcript{}, err
		}
	}
	t.title = shorten(cmp.Or(custom, ai, prompt, "-"))
	return t, nil
}

// shorten は、空白をまとめて 1 行にし、60 文字で切る。
func shorten(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 60 {
		s = string(r[:60])
	}
	return s
}

// transcriptPath は、会話 id の記録の場所を返す。まだ書かれていなければ空。
func transcriptPath(home, id string) string {
	paths, _ := filepath.Glob(filepath.Join(home, ".claude", "projects", "*", id+".jsonl"))
	if len(paths) == 0 {
		return ""
	}
	return paths[0]
}

// stopped は、動いていない会話 1 つ。
type stopped struct {
	id       string
	modified time.Time
	transcript
}

// stoppedSessions は、人が端末で始めた会話のうち、running にないものを最後に使った順に limit 件返す。
// -p や SDK で動いたもの（entrypoint が cli でない）と、始めた場所が消えたもの（消した worktree など）は除く。
func stoppedSessions(home string, running map[string]bool, limit int) ([]stopped, error) {
	paths, err := filepath.Glob(filepath.Join(home, ".claude", "projects", "*", "*.jsonl"))
	if err != nil {
		return nil, err
	}
	type file struct {
		path string
		mod  time.Time
	}
	fs := make([]file, 0, len(paths))
	for _, p := range paths {
		if fi, err := os.Stat(p); err == nil {
			fs = append(fs, file{p, fi.ModTime()})
		}
	}
	slices.SortFunc(fs, func(a, b file) int { return b.mod.Compare(a.mod) })
	var ss []stopped
	for _, f := range fs {
		if len(ss) == limit {
			break
		}
		id := strings.TrimSuffix(filepath.Base(f.path), ".jsonl")
		if running[id] {
			continue
		}
		t, err := readTranscript(f.path)
		if err != nil || t.entrypoint != "cli" {
			continue
		}
		if fi, err := os.Stat(t.cwd); err != nil || !fi.IsDir() {
			continue
		}
		ss = append(ss, stopped{id, f.mod, t})
	}
	return ss, nil
}

// place は、場所を短く見せる。ghq の下なら host/owner/repo、home の下なら ~ から。
func place(home, dir string) string {
	if rel, ok := under(filepath.Join(home, "ghq"), dir); ok && rel != "." {
		return rel
	}
	if rel, ok := under(home, dir); ok {
		if rel == "." {
			return "~"
		}
		return "~/" + rel
	}
	return dir
}

// under は、dir が base の下にあれば、base からの道のりを / で区切って返す。
func under(base, dir string) (string, bool) {
	rel, err := filepath.Rel(base, dir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}
