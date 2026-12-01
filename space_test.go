package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSpaceOf(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	sub := filepath.Join(repo, "sub")
	wt := filepath.Join(root, "worktrees", "repo", "wt")
	plain := filepath.Join(root, "plain")
	other := filepath.Join(root, "other")
	for _, d := range []string{filepath.Join(repo, ".git"), sub, wt, plain, other} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(wt, ".git"), "gitdir: "+filepath.Join(repo, ".git", "worktrees", "wt")+"\n")

	term := func(cwd, space, state string, created, finished int64) terminal {
		return terminal{CWD: cwd, State: state, Labels: map[string]string{"herdr.space": space}, CreatedMS: created, FinishedMS: finished}
	}
	for _, c := range []struct {
		name string
		dir  string
		ts   []terminal
		want string
	}{
		{"the space of a terminal in the same repo, even in a subdirectory", sub, []terminal{
			term(other, "sp-other", "live", 1, 0),
			term(repo, "sp-repo", "live", 2, 0),
		}, "sp-repo"},
		{"the oldest live terminal's space when there are several", repo, []terminal{
			term(repo, "sp-new", "live", 20, 0),
			term(sub, "sp-old", "live", 10, 0),
		}, "sp-old"},
		{"a live terminal beats a finished one", repo, []terminal{
			term(repo, "sp-closed", "finished", 1, 30),
			term(repo, "sp-open", "live", 2, 0),
		}, "sp-open"},
		{"the last finished terminal's space when none is live", repo, []terminal{
			term(repo, "sp-earlier", "finished", 1, 10),
			term(repo, "sp-later", "finished", 2, 20),
		}, "sp-later"},
		{"a worktree is not its repo", wt, []terminal{
			term(repo, "sp-repo", "live", 1, 0),
			term(wt, "sp-wt", "finished", 2, 3),
		}, "sp-wt"},
		{"the repo is not its worktree", repo, []terminal{
			term(wt, "sp-wt", "live", 1, 0),
		}, ""},
		{"outside git, the same directory", plain, []terminal{
			term(root, "sp-root", "live", 1, 0),
			term(plain, "sp-plain", "live", 2, 0),
		}, "sp-plain"},
		{"terminals outside Herdr are not counted", repo, []terminal{
			{CWD: repo, State: "live", CreatedMS: 1},
		}, ""},
		{"terminals in a folder that is gone are not counted", repo, []terminal{
			term(filepath.Join(root, "gone"), "sp-gone", "live", 1, 0),
		}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := spaceOf(c.dir, c.ts); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestNewSpace(t *testing.T) {
	a, b := newSpace(), newSpace()
	if a == b || len(a) != len("sp")+32 {
		t.Errorf("got %q and %q", a, b)
	}
}
