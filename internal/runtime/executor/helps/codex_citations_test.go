package helps

import (
	"github.com/MoeForge/moego/ojson"
	"testing"
)

func TestNormalizeCodexCitations(t *testing.T) {
	d := ojson.NewDocString(`{"input":[{"role":"assistant","content":[{"type":"output_text","text":"中文🌙測試","annotations":[{"type":"web_search_result_location"},{"type":"web_search_result_location","url":"https://example.org","title":"Title","encrypted_index":"secret","cited_text":"測試"},{"type":"file_citation","file_id":"f"},{"type":"web_search_result_location","url":"https://example.net","cited_text":"source"}]}]},{"role":"user","content":[{"type":"input_text","text":"web_search_result_location"}]}]}`)
	NormalizeCodexCitationsDoc(d)
	a := d.Get("input.0.content.0.annotations")
	if a.Get("#").Int() != 3 || a.Get("0.type").String() != "url_citation" || a.Get("0.title").String() != "Title" || a.Get("0.start_index").Int() != 3 || a.Get("0.end_index").Int() != 5 || a.Get("0.encrypted_index").Exists() || a.Get("0.cited_text").Exists() || a.Get("1.file_id").String() != "f" || a.Get("2.start_index").Int() != 5 || a.Get("2.end_index").Int() != 5 || a.Get("2.url").String() != "https://example.net" || d.Get("input.0.content.0.text").String() != "中文🌙測試" || d.Get("input.1.content.0.text").String() != "web_search_result_location" {
		t.Fatal(d.String())
	}
	before := d.String()
	NormalizeCodexCitationsDoc(d)
	if d.String() != before {
		t.Fatal("not idempotent")
	}
}
