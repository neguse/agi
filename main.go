// agi は、hc の端末で動かす Claude Code のセッションを、選んでまとめて落とし（agi down）、選んでまとめて起こし直す（agi up）。
// どちらも fzf に並べ、Tab で印を付け、Enter で決める。
// 再起動のあとは agi up を、Claude Code を新しい版にしたら agi down のあと agi up を流す。
// 見るのは、このマシンの hc の端末で動いている claude だけ。どれが動いているかは hc に聞き、止めるのも hc でキーを押す。
package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

const usage = `usage: agi up | agi down
  up    動いていないセッションを選び、それぞれ新しい hc の端末で再開する
  down  動いているセッションを選び、終わらせる（会話は残る）
`

// upLimit は、agi up が並べる数。
const upLimit = 20

func up(home string) error {
	ts, err := terminals(true)
	if err != nil {
		return err
	}
	running := make(map[string]bool)
	for _, l := range liveSessions(home, claudeForeground(ts)) {
		running[l.SessionID] = true
	}
	ss, err := stoppedSessions(home, running, upLimit)
	if err != nil {
		return err
	}
	rows := make([]string, len(ss))
	for i, s := range ss {
		rows[i] = fmt.Sprintf("%s  %s  %s  %s", s.modified.Format("01/02 15:04"), place(home, s.cwd), s.title, s.id)
	}
	picked, err := pick("agi up (Tab: 印, Enter: 再開)> ", rows)
	if err != nil || len(picked) == 0 {
		return err
	}
	for _, i := range picked {
		s := ss[i]
		space, tab := cmp.Or(spaceOf(s.cwd, ts), newID("sp")), newID("tb")
		addr, err := openShell(s.cwd, space, tab)
		if err != nil {
			fmt.Fprintf(os.Stderr, "skip (%v): %s\n", err, rows[i])
			continue
		}
		if err := showInHerdr(space, tab, addr); err != nil {
			fmt.Fprintf(os.Stderr, "not shown in herdr (%v): %s\n", err, rows[i])
		}
		// 同じ場所の会話を続けて開くとき、新しく作った space にまとめる
		ts = append(ts, terminal{Address: addr, State: "live", CWD: s.cwd, Labels: map[string]string{"herdr.space": space}, CreatedMS: time.Now().UnixMilli()})
		if _, err := hc("send", addr, "claude --resume "+s.id); err != nil {
			fmt.Fprintf(os.Stderr, "skip (hc send: %v): %s\n", err, rows[i])
			continue
		}
		fmt.Printf("%s  %s\n", addr, rows[i])
	}
	return nil
}

func down(home string) error {
	ts, err := terminals(false)
	if err != nil {
		return err
	}
	ls := liveSessions(home, claudeForeground(ts))
	rows := make([]string, len(ls))
	for i, l := range ls {
		title := "-"
		if p := transcriptPath(home, l.SessionID); p != "" {
			if t, err := readTranscript(p); err == nil {
				title = t.title
			}
		}
		rows[i] = fmt.Sprintf("%s  %s  %s  %s  %s", state(l.Status), l.Version, place(home, l.CWD), title, l.terminal)
	}
	picked, err := pick("agi down (Tab: 印, Enter: 終わらせる)> ", rows)
	if err != nil {
		return err
	}
	for _, i := range picked {
		if err := stop(home, ls[i]); err != nil {
			fmt.Fprintf(os.Stderr, "skip (%v): %s\n", err, rows[i])
			continue
		}
		fmt.Printf("stopped: %s\n", rows[i])
	}
	return nil
}

// state は、claude の状態を見せる。作業中のものは、終わらせると返答が途中で切れる。
func state(status string) string {
	if status == "busy" {
		return "作業中"
	}
	return "待ち"
}

// stop は、端末の claude を、人が Ctrl+C を続けて 2 度押して終えるのと同じ道で終わらせる。
// 作業中なら 1 度目の 2 度押しで返答が止まり、打ちかけの文字があれば消える。
// 終わったことは、claude が終わるときに消す sessions/<pid>.json で見る（hc の見る前のプログラムは少し遅れて変わる）。
// 2 度押しの間が 1 秒ほどあくと押し直しとみなされないので、2 度は 1 回の hc keys で押す。
func stop(home string, l live) error {
	file := sessionFile(home, l.PID)
	for range 3 {
		if _, err := hc("keys", l.terminal, "ctrl+c", "ctrl+c"); err != nil {
			return err
		}
		for range 20 {
			if _, err := os.Stat(file); errors.Is(err, os.ErrNotExist) {
				return nil
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	return errors.New("claude did not exit")
}

// pick は、rows を fzf に並べ、選ばれた行の番号を返す。印がなければカーソルの行を返し、Esc などで抜けたら何も返さない。
// rows は、どの行も違っていること。
func pick(prompt string, rows []string) ([]int, error) {
	if len(rows) == 0 {
		return nil, nil
	}
	index := make(map[string]int, len(rows))
	for i, r := range rows {
		index[r] = i
	}
	cmd := exec.Command("fzf", "--multi", "--prompt", prompt)
	cmd.Stdin = strings.NewReader(strings.Join(rows, "\n") + "\n")
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if errors.As(err, new(*exec.ExitError)) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var picked []int
	for line := range strings.SplitSeq(strings.TrimRight(string(out), "\n"), "\n") {
		if i, ok := index[strings.TrimRight(line, "\r")]; ok {
			picked = append(picked, i)
		}
	}
	return picked, nil
}

func hc(args ...string) ([]byte, error) {
	cmd := exec.Command("hc", args...)
	cmd.Stderr = os.Stderr
	return cmd.Output()
}

// terminals は、このマシンの hc の端末を返す。all なら、終わった端末も返す。
// ほかのマシンの端末（m/t7）は、そのマシンの ~/.claude を読めず、label の space の id もそのマシンのものなので見ない。
func terminals(all bool) ([]terminal, error) {
	args := []string{"ls", "--json"}
	if all {
		args = append(args, "--all")
	}
	out, err := hc(args...)
	if err != nil {
		return nil, fmt.Errorf("hc ls: %w", err)
	}
	var ls struct {
		Terminals []struct {
			Address string `json:"address"`
		} `json:"terminals"`
	}
	if err := json.Unmarshal(out, &ls); err != nil {
		return nil, fmt.Errorf("hc ls: %w", err)
	}
	var ts []terminal
	for _, l := range ls.Terminals {
		if strings.Contains(l.Address, "/") {
			continue
		}
		out, err := hc("get", l.Address, "--json")
		if err != nil {
			continue // 聞くあいだに消された
		}
		var t terminal
		if json.Unmarshal(out, &t) == nil {
			ts = append(ts, t)
		}
	}
	return ts, nil
}

// claudeForeground は、動いている端末のうち、前に claude が出ているものと、その pid を返す。
// 落ちた claude の書き残しと、同じ pid を使い回したシェルとを取り違えないよう、名前も見る。
func claudeForeground(ts []terminal) map[string]int {
	fg := make(map[string]int)
	for _, t := range ts {
		if t.State == "live" && t.Foreground != nil && strings.Contains(strings.ToLower(t.Foreground.Name), "claude") {
			fg[t.Address] = t.Foreground.PID
		}
	}
	return fg
}

// openShell は、dir で始まるシェルの hc 端末を作り、その address を返す。
// claude を終えてもシェルに残り、再起動のあともシェルとして戻る（--keep）。
// agi を流した端末が閉じても巻き添えで終わらない（--no-parent）。
// herdr.space と herdr.tab は、herdr がその端末を出す space とタブ。herdr の文書にも同じものを書く（showInHerdr）。
func openShell(dir, space, tab string) (string, error) {
	args := []string{"run", "--bg", "--keep", "--no-parent", "--cwd", dir, "--json", "--label", "herdr.space=" + space, "--label", "herdr.tab=" + tab}
	out, err := hc(args...)
	if err != nil {
		return "", fmt.Errorf("hc run: %w", err)
	}
	var t struct {
		Address string `json:"address"`
	}
	if err := json.Unmarshal(out, &t); err != nil || t.Address == "" {
		return "", fmt.Errorf("hc run: unexpected output %q", out)
	}
	return t.Address, nil
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "agi:", err)
	os.Exit(1)
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		fail(err)
	}
	switch os.Args[1] {
	case "up":
		err = up(home)
	case "down":
		err = down(home)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fail(err)
	}
}
