package openai

import (
	"strings"
	"testing"

	"github.com/MoeForge/moego/ojson"
)

func TestSmartAutoRouteLabel(t *testing.T) {
	for model, want := range map[string]string{
		"gpt-6.3-astra(xhigh)":        "🧭 Smart Auto → Astra · reasoning: xhigh",
		"gemini-4-neon-xhigh(medium)": "🧭 Smart Auto → Neon · reasoning: medium",
		"gemini-helium-xhigh(low)":    "🧭 Smart Auto → Helium · reasoning: low",
		"claude-opus-5-5":             "🧭 Smart Auto → Opus · reasoning: default",
		"":                            "",
	} {
		if got := smartAutoRouteLabel(model); got != want {
			t.Errorf("%q: got %q", model, got)
		}
	}
}

func TestSmartAutoNoteSSE(t *testing.T) {
	out := string(smartAutoNoteSSE("hello"))
	for _, want := range []string{"event: response.output_item.added", "event: response.reasoning_summary_text.delta", `"delta":"hello"`, "event: response.output_item.done", smartAutoNoteIDPrefix} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %s", want, out)
		}
	}
}

func TestStripSmartAutoNotes(t *testing.T) {
	raw := []byte(`{"model":"smart-auto","input":[{"type":"reasoning","id":"rs_smartauto_x","summary":[{"type":"summary_text","text":"n"}]},{"type":"reasoning","id":"rs_real","encrypted_content":"e"},{"role":"user","content":"hi"}]}`)
	got := stripSmartAutoNotes(raw)
	items := ojson.GetBytes(got, "input").Array()
	if len(items) != 2 || items[0].Get("id").String() != "rs_real" || ojson.GetBytes(got, "model").String() != "smart-auto" {
		t.Fatalf("got %s", got)
	}
	plain := []byte(`{"input":"hi"}`)
	if string(stripSmartAutoNotes(plain)) != string(plain) {
		t.Fatal("changed plain input")
	}
}
