package main

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
)

// terminal は、このマシンの hc の端末 1 つ。hc get が返すもののうち、agi が見るもの。
type terminal struct {
	Address    string            `json:"address"`
	State      string            `json:"state"`
	CWD        string            `json:"cwd"`
	Labels     map[string]string `json:"labels"`
	CreatedMS  int64             `json:"created_ms"`
	FinishedMS int64             `json:"finished_ms"`
	Foreground *struct {
		Name string `json:"name"`
		PID  int    `json:"pid"`
	} `json:"foreground"`
}

// spaceOf は、dir の会話を再開する herdr の space を、dir と同じ場所にある端末から選ぶ。
// 同じ場所とは、同じ worktree のこと。git の外なら、同じディレクトリのこと。
// 動いている端末があれば、その space を選ぶ。いくつもあれば、いちばん古い端末のものにする。
// 動いている端末がなければ、最後に終わった端末の space を選ぶ。閉じた space の id でも、showInHerdr がその id で作り直す。
// 同じ場所に端末が一つもなければ、空を返す。
func spaceOf(dir string, ts []terminal) string {
	place, err := os.Stat(worktree(dir))
	if err != nil {
		return ""
	}
	var best *terminal
	for i := range ts {
		t := &ts[i]
		if t.Labels["herdr.space"] == "" {
			continue
		}
		fi, err := os.Stat(worktree(t.CWD))
		if err != nil || !os.SameFile(place, fi) {
			continue
		}
		if best == nil || before(t, best) {
			best = t
		}
	}
	if best == nil {
		return ""
	}
	return best.Labels["herdr.space"]
}

// before は、a の space を b の space より先に選ぶかを返す。
func before(a, b *terminal) bool {
	if (a.State == "live") != (b.State == "live") {
		return a.State == "live"
	}
	if a.State == "live" {
		return a.CreatedMS < b.CreatedMS
	}
	return a.FinishedMS > b.FinishedMS
}

// worktree は、dir を含む git の worktree の一番上を返す。git の外なら dir を返す。
// 一番上は、.git（本体ならディレクトリ、worktree ならファイル）のあるところ。
func worktree(dir string) string {
	for d := dir; ; {
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return d
		}
		parent := filepath.Dir(d)
		if parent == d {
			return dir
		}
		d = parent
	}
}

// newID は、herdr の文書のまだ知らない id を作る。prefix は、space なら sp、タブなら tb、タブの中の区画なら p。
func newID(prefix string) string {
	var b [16]byte
	rand.Read(b[:])
	return prefix + hex.EncodeToString(b[:])
}
