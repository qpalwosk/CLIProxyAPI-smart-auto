package helps

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/MoeForge/moego/ojson"
)

// NormalizeCodexCitationsDoc converts Claude search citations only on replay
// to Codex. Keep the original conversation intact for other providers.
func NormalizeCodexCitationsDoc(doc *ojson.Doc) {
	if doc == nil {
		return
	}
	input := doc.Get("input")
	if !input.IsArray() || !strings.Contains(input.Raw, "web_search_result_location") {
		return
	}
	type rewrite struct {
		path     string
		citation *ojson.Doc
	}
	var edits []rewrite
	for i, item := range input.Array() {
		if item.Get("role").String() != "assistant" || !item.Get("content").IsArray() {
			continue
		}
		for j, part := range item.Get("content").Array() {
			annotations := part.Get("annotations")
			if part.Get("type").String() != "output_text" || !annotations.IsArray() {
				continue
			}
			text := part.Get("text").String()
			for k, a := range annotations.Array() {
				if a.Get("type").String() != "web_search_result_location" {
					continue
				}
				path := fmt.Sprintf("input.%d.content.%d.annotations.%d", i, j, k)
				link := strings.TrimSpace(a.Get("url").String())
				if link == "" {
					edits = append(edits, rewrite{path, nil})
					continue
				}
				title := a.Get("title").String()
				if title == "" {
					title = link
				}
				// cited_text often quotes the source, not the answer. Anchor unmatched
				// citations at the end rather than attributing them to an arbitrary span.
				start := utf8.RuneCountInString(text)
				end := start
				quote := a.Get("cited_text").String()
				if pos := strings.Index(text, quote); quote != "" && pos >= 0 {
					start = utf8.RuneCountInString(text[:pos])
					end = start + utf8.RuneCountInString(quote)
				}
				c := ojson.NewDocString(`{"type":"url_citation"}`)
				_ = c.Set("url", link)
				_ = c.Set("title", title)
				_ = c.Set("start_index", start)
				_ = c.Set("end_index", end)
				edits = append(edits, rewrite{path, c})
			}
		}
	}
	// Apply after traversal, in reverse so removals cannot shift pending indices.
	for i := len(edits) - 1; i >= 0; i-- {
		e := edits[i]
		if e.citation == nil {
			_ = doc.Delete(e.path)
		} else {
			_ = doc.SetRaw(e.path, e.citation.String())
		}
	}
}
