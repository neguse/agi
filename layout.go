package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
)

// layoutDoc は、herdr のアプリが、どの space のどのタブにどの端末を出すかを書いておく、hc の文書。
// アプリが出すのは、この文書に載った端末だけ。
// herdr.space を付けた端末を文書に足すのはデスクトップのアプリで、iPhone のアプリは足さない。
// それで agi は、作った端末を自分で文書に足す。
const layoutDoc = "herdr-app"

// showInHerdr は、端末 addr を、space の末尾の新しいタブ tab として、herdr の文書に足す。
// 間にほかから書かれたら、読み直して足し直す。
func showInHerdr(space, tab, addr string) error {
	for range 5 {
		var got struct {
			Value   json.RawMessage `json:"value"`
			Version uint64          `json:"version"`
		}
		if err := rpc("doc.get", map[string]any{"name": layoutDoc}, &got); err != nil {
			return err
		}
		value, err := addTab(got.Value, space, tab, newID("p"), addr)
		if err != nil {
			return err
		}
		err = rpc("doc.set", map[string]any{"name": layoutDoc, "value": value, "version": got.Version}, nil)
		if !errors.Is(err, errConflict) {
			return err
		}
	}
	return errConflict
}

// addTab は、layout（herdr の文書の値）の space の末尾に、端末 addr だけを入れたタブ tab を足して返す。
// space がなければ、末尾に作る。文書のうち、agi の知らないところは、そのまま残す。
func addTab(layout json.RawMessage, space, tab, pane, addr string) (json.RawMessage, error) {
	doc := map[string]any{}
	if len(layout) > 0 && string(layout) != "null" {
		d := json.NewDecoder(bytes.NewReader(layout))
		d.UseNumber()
		if err := d.Decode(&doc); err != nil {
			return nil, fmt.Errorf("%s: %w", layoutDoc, err)
		}
	}
	spaces, _ := doc["spaces"].([]any)
	t := map[string]any{
		"id":   tab,
		"name": "",
		"root": map[string]any{
			"type": "row",
			"id":   tab,
			"children": []any{map[string]any{
				"type":    "block",
				"id":      pane,
				"content": map[string]any{"terminal": addr},
			}},
		},
	}
	found := false
	for _, s := range spaces {
		s, ok := s.(map[string]any)
		if !ok || s["id"] != space {
			continue
		}
		tabs, _ := s["tabs"].([]any)
		s["tabs"] = append(tabs, t)
		found = true
		break
	}
	if !found {
		spaces = append(spaces, map[string]any{"id": space, "name": "", "folder": "", "tabs": []any{t}})
	}
	doc["spaces"] = spaces
	return json.Marshal(doc)
}

// errConflict は、doc.set のあいだに、ほかから文書が書かれたこと。
var errConflict = errors.New("herdr layout changed while writing")

// rpc は、hc の API を 1 つ呼ぶ。hc のコマンドに文書を読み書きするものがないので、hc connect で話す。
func rpc(method string, params, result any) error {
	req, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	if err != nil {
		return err
	}
	cmd := exec.Command("hc", "connect")
	cmd.Stdin = bytes.NewReader(append(req, '\n'))
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("hc connect %s: %w", method, err)
	}
	var resp struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Message string `json:"message"`
			Data    struct {
				Kind string `json:"kind"`
			} `json:"data"`
		} `json:"error"`
	}
	if err := json.NewDecoder(bytes.NewReader(out)).Decode(&resp); err != nil {
		return fmt.Errorf("hc connect %s: %w", method, err)
	}
	if resp.Error != nil {
		if resp.Error.Data.Kind == "conflict" {
			return errConflict
		}
		return fmt.Errorf("hc connect %s: %s", method, resp.Error.Message)
	}
	if result == nil {
		return nil
	}
	return json.Unmarshal(resp.Result, result)
}
