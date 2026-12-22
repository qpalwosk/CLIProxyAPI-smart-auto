package openai

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/MoeForge/moego/json"
	"github.com/MoeForge/moego/ojson"
	"github.com/google/uuid"
)

// smartAutoNoteIDPrefix marks local reasoning items that announce the routed model.
// They are never forwarded upstream.
const smartAutoNoteIDPrefix = "rs_smartauto_"

func isSmartAutoModel(model string) bool {
	return model == "smart-auto" || model == "smart-review"
}

// smartAutoRouteLabel builds a one-line notice such as
// "🧭 Smart Auto → Astra · reasoning: xhigh".
func smartAutoRouteLabel(model string) string {
	model = strings.TrimSpace(model)
	if model == "" {
		return ""
	}
	id, effort := model, ""
	if open := strings.LastIndexByte(model, '('); open > 0 && strings.HasSuffix(model, ")") {
		id, effort = model[:open], model[open+1:len(model)-1]
	}
	name := id
	for _, nick := range []string{"astra", "opus", "neon", "terra", "helium", "hydrogen", "sonnet", "haiku", "fable"} {
		if strings.Contains(strings.ToLower(id), nick) {
			// The model ID may contain a tier word such as "xhigh"; show only the
			// nickname so the effort below is the single source of truth.
			name = strings.ToUpper(nick[:1]) + nick[1:]
			break
		}
	}
	if effort == "" {
		effort = "default"
	}
	return fmt.Sprintf("🧭 Smart Auto → %s · reasoning: %s", name, effort)
}

// smartAutoNoteSSE renders a complete reasoning item that carries only the label.
func smartAutoNoteSSE(label string) []byte {
	id := smartAutoNoteIDPrefix + strings.ReplaceAll(uuid.NewString(), "-", "")
	part := map[string]any{"type": "summary_text", "text": label}
	var out bytes.Buffer
	send := func(name string, data map[string]any) {
		data["type"] = "response." + name
		raw, _ := json.Marshal(data)
		fmt.Fprintf(&out, "event: response.%s\ndata: %s\n\n", name, raw)
	}
	send("output_item.added", map[string]any{"output_index": 0, "item": map[string]any{"id": id, "type": "reasoning", "summary": []any{}}})
	send("reasoning_summary_part.added", map[string]any{"output_index": 0, "item_id": id, "summary_index": 0, "part": map[string]any{"type": "summary_text", "text": ""}})
	send("reasoning_summary_text.delta", map[string]any{"output_index": 0, "item_id": id, "summary_index": 0, "delta": label})
	send("reasoning_summary_text.done", map[string]any{"output_index": 0, "item_id": id, "summary_index": 0, "text": label})
	send("reasoning_summary_part.done", map[string]any{"output_index": 0, "item_id": id, "summary_index": 0, "part": part})
	send("output_item.done", map[string]any{"output_index": 0, "item": map[string]any{"id": id, "type": "reasoning", "summary": []any{part}}})
	return out.Bytes()
}

// smartAutoNoteInsertable reports whether the first upstream frames only opened the
// response, so a separate reasoning item can be inserted without splitting another item.
func smartAutoNoteInsertable(initial []byte) bool {
	return bytes.Contains(initial, []byte("response.created")) || bytes.Contains(initial, []byte("response.in_progress"))
}

// stripSmartAutoNotes removes route notices that clients echo back as input history.
func stripSmartAutoNotes(raw []byte) []byte {
	if !bytes.Contains(raw, []byte(smartAutoNoteIDPrefix)) {
		return raw
	}
	doc := ojson.NewDoc(raw)
	input := doc.Get("input")
	if !input.IsArray() {
		return raw
	}
	items := input.Array()
	kept := make([]string, 0, len(items))
	for _, item := range items {
		if item.Get("type").String() == "reasoning" && strings.HasPrefix(item.Get("id").String(), smartAutoNoteIDPrefix) {
			continue
		}
		kept = append(kept, item.Raw)
	}
	if len(kept) == len(items) {
		return raw
	}
	if errSet := doc.SetRaw("input", "["+strings.Join(kept, ",")+"]"); errSet != nil {
		return raw
	}
	return doc.Bytes()
}
