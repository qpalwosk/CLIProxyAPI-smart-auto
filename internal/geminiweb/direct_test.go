package geminiweb

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MoeForge/moego/json"
)

func TestQuestion(t *testing.T) {
	for _, tc := range []struct {
		raw, want string
		match     bool
	}{
		{`"gw: 你好"`, "你好", true},
		{`[{"role":"user","content":"private"},{"role":"assistant","content":"private"},{"role":"user","content":[{"type":"input_text","text":"Gemini Web demo ： 公開問題"}]},{"role":"developer","content":"private"}]`, "公開問題", true},
		{`[{"role":"user","content":"gw: old"},{"type":"function_call_output","output":"gw: text"}]`, "", false},
		{`[{"role":"user","content":"gw: old"},{"role":"user","content":"normal"}]`, "", false},
		{`[{"role":"user","content":[{"type":"input_text","text":"gw: image"},{"type":"input_image"}]}]`, "", true},
		{`"gw: password=private"`, "", true},
		{`"請說明 gw: 用法"`, "", false},
		{`"Gemini Web："`, "", true},
	} {
		if got, ok := question(request{Input: []byte(tc.raw)}); got != tc.want || (ok == "explicit") != tc.match {
			t.Errorf("%s => %q %v", tc.raw, got, ok)
		}
	}
}
func TestRoute(t *testing.T) {
	old := NodePath
	defer func() { NodePath = old }()
	NodePath = "/nonexistent"
	for _, tc := range []struct {
		addr, model string
		match       bool
	}{{"127.0.0.1:1000", "smart-auto", true}, {"127.0.0.1:1000", "smart-review", false}, {"127.0.0.1:1000", "manual", false}, {"192.0.2.1:1000", "smart-auto", false}} {
		r := httptest.NewRequest("POST", "/v1/responses", nil)
		r.RemoteAddr = tc.addr
		w := httptest.NewRecorder()
		if got := Handle(w, r, []byte(`{"model":"`+tc.model+`","input":"gw:"}`)); got != tc.match {
			t.Error(tc)
		}
		if tc.match && (!json.Valid(w.Body.Bytes()) || w.Header().Get("X-Local-Route") != "gemini-web") {
			t.Fatal(w.Body.String())
		}
	}
}
func TestSSE(t *testing.T) {
	w := httptest.NewRecorder()
	const answer = "hello\n\ndata: fake\n測試"
	respond(w, true, func() string { return answer })
	var events []obj
	for _, line := range strings.Split(w.Body.String(), "\n") {
		if strings.HasPrefix(line, "data: ") {
			var e obj
			if err := json.Unmarshal([]byte(line[6:]), &e); err != nil {
				t.Fatal(err)
			}
			events = append(events, e)
		}
	}
	if len(events) != 15 || !strings.HasPrefix(events[4]["delta"].(string), "🧭 Smart Auto → Gemini Web") || events[10]["delta"] != answer || events[14]["type"] != "response.completed" {
		t.Fatal(events)
	}
}

func TestAutomatic(t *testing.T) {
	t.Setenv("CLIPROXY_GW_AUTO", "1")
	for _, s := range []string{"什麼是光合作用？", "What is photosynthesis?", "聯發科最近一次財報，評估今年 EPS", "幫我查台積電最新消息", "搜尋日本央行利率決議", "研究聯發科近況"} {
		raw, _ := json.Marshal(s)
		if prompt, mode := question(request{Input: raw}); mode != "auto" || !strings.HasSuffix(prompt, s) {
			t.Errorf("missed %s", s)
		}
	}
	for _, s := range []string{"/medium 什麼是光合作用？", "nogw: 什麼是光合作用？", "查詢我的持股", "搜尋公司內部財報", "查詢銀行帳號", "搜尋 https://example.org", "搜尋 /etc/hosts", "查詢附件最新消息", "查詢 TradingView 圖表", "研究專案架構", "搜尋 token abc", "搜尋 0912345678", "查台積電並且修改程式", "搜尋 A@B.com", "搜尋 foo\nbar", "那今年呢？", "查詢上面的新聞", "what is my name?", "什麼是 CLIProxyAPI", "摘要這篇文章", "請幫我規劃架構", "查詢後部署", "查詢密碼", "這家公司最新消息", "查詢" + strings.Repeat("字", 90)} {
		raw, _ := json.Marshal(s)
		if _, mode := question(request{Input: raw}); mode != "" {
			t.Errorf("unexpected route %s", s)
		}
	}
	t.Setenv("CLIPROXY_GW_AUTO", "0")
	if _, mode := question(request{Input: []byte(`"什麼是光合作用？"`)}); mode != "" {
		t.Fatal(mode)
	}
	if _, mode := question(request{Input: []byte(`"gw: test"`)}); mode != "explicit" {
		t.Fatal(mode)
	}
}

func TestAutomaticEnvelope(t *testing.T) {
	t.Setenv("CLIPROXY_GW_AUTO", "1")
	const user = `{"role":"user","content":[{"type":"input_text","text":"什麼是光合作用？"}]}`
	const plan = `{"role":"developer","content":[{"type":"input_text","text":"<collaboration_mode># Plan Mode</collaboration_mode>"}]}`
	for _, raw := range []string{
		`{"input":[` + plan + `,` + user + `]}`,
		`{"input":[` + user + `,{"type":"function_call_output","output":"private"}]}`,
		`{"input":[{"role":"user","content":[{"type":"input_text","text":"什麼是光合作用？"},{"type":"input_image"}]}]}`,
		`{"input":[` + user + `],"previous_response_id":"resp_1"}`,
		`{"input":[` + user + `],"tool_choice":"required"}`,
		`{"input":[` + user + `],"reasoning":{"effort":"xhigh"}}`,
	} {
		var req request
		if err := json.Unmarshal([]byte(raw), &req); err != nil {
			t.Fatal(err)
		}
		if _, mode := question(req); mode != "" {
			t.Error(raw)
		}
	}
	var req request
	raw := `{"input":[` + plan + `,{"role":"assistant","content":"private"},{"role":"developer","content":"<collaboration_mode>Default</collaboration_mode>"},` + user + `],"tool_choice":"auto","reasoning":{"effort":"medium"}}`
	if err := json.Unmarshal([]byte(raw), &req); err != nil {
		t.Fatal(err)
	}
	if prompt, mode := question(req); mode != "auto" || prompt != "請用繁體中文（台灣）簡明回答。\n什麼是光合作用？" {
		t.Fatal(prompt, mode)
	}
}

func TestOptInAndProfileIsolation(t *testing.T) {
	r := httptest.NewRequest("POST", "/v1/responses", nil)
	t.Setenv("GEMINI_WEB_BROWSER", "shared")
	shared := sessionPath("home", r, "native", "same")
	if browserMode() != "shared" {
		t.Fatal("shared option ignored")
	}
	for _, value := range []string{"", "0", "true", "typo"} {
		t.Setenv("CLIPROXY_GW_AUTO", value)
		t.Setenv("GEMINI_WEB_BROWSER", value)
		if browserMode() != "isolated" || sessionPath("home", r, "native", "same") == shared {
			t.Fatal("profile was not isolated")
		}
		if _, mode := question(request{Input: []byte(`"查詢星河併購案"`)}); mode != "" {
			t.Fatal("automatic routing without opt-in")
		}
		if _, mode := question(request{Input: []byte(`"gw: /status"`)}); mode != "explicit" {
			t.Fatal("manual route blocked")
		}
	}
}
