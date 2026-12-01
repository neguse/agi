package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestAddTab(t *testing.T) {
	// herdr の文書の形。block は、タブの中の区画 1 つ
	tab := func(id, pane, addr string) string {
		return `{"id":"` + id + `","name":"","root":{"type":"row","id":"` + id + `","children":[{"type":"block","id":"` + pane + `","content":{"terminal":"` + addr + `"}}]}}`
	}
	existing := `{"spaces":[` +
		`{"id":"spA","name":"","folder":"","tabs":[` + tab("tbA", "pA", "t1") + `]},` +
		`{"id":"spB","name":"work","folder":"/w","tabs":[` + tab("tbB", "pB", "t2") + `],"unknown":1.50}` +
		`],"focus":{"space":"spB"}}`
	for _, c := range []struct {
		name   string
		layout string
		space  string
		want   string
	}{
		{"after the last tab of the space, leaving the rest as it was", existing, "spA", `{"spaces":[` +
			`{"id":"spA","name":"","folder":"","tabs":[` + tab("tbA", "pA", "t1") + `,` + tab("tbN", "pN", "t9") + `]},` +
			`{"id":"spB","name":"work","folder":"/w","tabs":[` + tab("tbB", "pB", "t2") + `],"unknown":1.50}` +
			`],"focus":{"space":"spB"}}`},
		{"a space the layout does not have, at the end", existing, "spN", `{"spaces":[` +
			`{"id":"spA","name":"","folder":"","tabs":[` + tab("tbA", "pA", "t1") + `]},` +
			`{"id":"spB","name":"work","folder":"/w","tabs":[` + tab("tbB", "pB", "t2") + `],"unknown":1.50},` +
			`{"id":"spN","name":"","folder":"","tabs":[` + tab("tbN", "pN", "t9") + `]}` +
			`],"focus":{"space":"spB"}}`},
		{"a layout never written", `null`, "spN", `{"spaces":[` +
			`{"id":"spN","name":"","folder":"","tabs":[` + tab("tbN", "pN", "t9") + `]}` +
			`]}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := addTab(json.RawMessage(c.layout), c.space, "tbN", "pN", "t9")
			if err != nil {
				t.Fatal(err)
			}
			if !sameJSON(t, got, []byte(c.want)) {
				t.Errorf("got  %s\nwant %s", got, c.want)
			}
		})
	}
}

func TestAddTabKeepsNumbers(t *testing.T) {
	got, err := addTab(json.RawMessage(`{"spaces":[],"big":12345678901234567890}`), "spN", "tbN", "pN", "t9")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Big json.RawMessage `json:"big"`
	}
	if err := json.Unmarshal(got, &doc); err != nil {
		t.Fatal(err)
	}
	if string(doc.Big) != "12345678901234567890" {
		t.Errorf("got %s", doc.Big)
	}
}

func sameJSON(t *testing.T, a, b []byte) bool {
	t.Helper()
	var x, y any
	if err := json.Unmarshal(a, &x); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &y); err != nil {
		t.Fatal(err)
	}
	return reflect.DeepEqual(x, y)
}
