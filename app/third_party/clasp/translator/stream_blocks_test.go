package translator

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// Athanor: whatever order a service streams in, Claude's format is kept: blocks numbered from 0, one open at a time,
// each closed once, nothing sent to a closed one, one message_delta and one message_stop; and no argument is lost.
func TestStreamBlocksWellFormed(t *testing.T) {
	const (
		pense = `{"choices":[{"index":0,"delta":{"reasoning":"hm"}}]}`
		texte = `{"choices":[{"index":0,"delta":{"content":"ok"}}]}`
		stop  = `{"choices":[{"index":0,"delta":{"content":""},"finish_reason":"stop"}]}`
		usage = `{"choices":[{"index":0,"delta":{"content":""},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":2}}`
	)
	outil := func(i int, id, nom, args string) string {
		return fmt.Sprintf(`{"choices":[{"index":0,"delta":{"tool_calls":[{"index":%d,"id":%q,"function":{"name":%q,"arguments":%q}}]}}]}`, i, id, nom, args)
	}
	const finOutils = `{"choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`
	for nom, c := range map[string]struct {
		flux   []string
		blocs  string
		raison string
	}{
		"finish given twice":     {[]string{pense, texte, stop, usage}, "thinking:hm text:ok", "end_turn"},
		"text, finish twice":     {[]string{texte, stop, usage}, "text:ok", "end_turn"},
		"thinking then a tool":   {[]string{pense, outil(0, "a", "Read", `{"x":1}`), finOutils}, `thinking:hm Read:{"x":1}`, "tool_use"},
		"thinking after text":    {[]string{texte, pense, texte, stop}, "text:ok thinking:hm text:ok", "end_turn"},
		"tools interleaved":      {[]string{texte, outil(0, "a", "Read", `{"x"`), outil(1, "b", "Grep", `{"y"`), outil(0, "", "", `:1}`), outil(1, "", "", `:2}`), finOutils, finOutils}, `text:ok Read:{"x":1} Grep:{"y":2}`, "tool_use"},
		"cut without a finish":   {[]string{pense, texte}, "thinking:hm text:ok", "end_turn"},
		"text after a tool call": {[]string{outil(0, "a", "Read", `{}`), texte, stop}, "Read:{} text:ok", "end_turn"},
	} {
		var buf bytes.Buffer
		if err := NewStreamProcessor(&buf, "m", "x").ProcessStream(strings.NewReader("data: " + strings.Join(c.flux, "\n\ndata: ") + "\n\n")); err != nil {
			t.Fatalf("%s: %v", nom, err)
		}
		var blocs []string
		ouvert, fins, raison := -1, 0, ""
		for _, l := range strings.Split(buf.String(), "\n") {
			var e struct {
				Type  string                      `json:"type"`
				Index int                         `json:"index"`
				Bloc  struct{ Type, Name string } `json:"content_block"`
				Delta struct {
					Text, Thinking string
					JSON           string `json:"partial_json"`
					Raison         string `json:"stop_reason"`
				} `json:"delta"`
			}
			if json.Unmarshal([]byte(strings.TrimPrefix(l, "data: ")), &e) != nil {
				continue
			}
			switch e.Type {
			case "content_block_start":
				if ouvert != -1 || e.Index != len(blocs) {
					t.Errorf("%s: block %d started, %d open, %d before", nom, e.Index, ouvert, len(blocs))
				}
				n := e.Bloc.Type
				if n == "tool_use" {
					n = e.Bloc.Name
				}
				ouvert, blocs = e.Index, append(blocs, n+":")
			case "content_block_delta":
				if e.Index != ouvert {
					t.Fatalf("%s: a delta to block %d, %d open", nom, e.Index, ouvert)
				}
				blocs[ouvert] += e.Delta.Text + e.Delta.Thinking + e.Delta.JSON
			case "content_block_stop":
				if e.Index != ouvert {
					t.Errorf("%s: block %d closed, %d open", nom, e.Index, ouvert)
				}
				ouvert = -1
			case "message_delta":
				raison = e.Delta.Raison
				fins++
			case "message_stop":
				fins++
			}
		}
		if got := strings.Join(blocs, " "); got != c.blocs || raison != c.raison || fins != 2 || ouvert != -1 {
			t.Errorf("%s: %q, %s, %d ends, %d open; want %q, %s", nom, got, raison, fins, ouvert, c.blocs, c.raison)
		}
	}
}
