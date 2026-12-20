package main

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	api "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

func fixture() (creds []api.HostAuthModels, files []api.HostAuthFileEntry) {
	for _, v := range pool {
		creds = append(creds, api.HostAuthModels{ID: v.id, AuthIndex: v.id, Provider: v.provider, Models: []string{v.id}})
		files = append(files, api.HostAuthFileEntry{ID: v.id})
	}
	return
}
func request(body, sid string) api.ModelRouteRequest {
	req := api.ModelRouteRequest{RequestedModel: "smart-auto", Headers: http.Header{}, Body: []byte(body)}
	req.Headers.Set("Session_id", sid)
	return req
}

func TestTasks(t *testing.T) {
	for prompt, want := range map[string]string{
		"請規劃流程": "xhigh", "review the diff": "xhigh", "審查程式": "xhigh",
		"修正錯字": "low", "摘要": "low", "搜尋並修改程式": "medium",
		"修復部署問題？": "medium", "implement the plan": "medium",
		"未分類": "medium", "what is HTTP?": "low",
		"你現在用的 model 跟 reason 是怎樣": "low", "修好": "medium",
		"關鍵字之外 你有照剩餘額度分配嗎":           "low",
		"1: 修好\n2: 關鍵字之外 你有照剩餘額度分配嗎": "medium",
		"什麼是程式碼審查？":                  "low", "what is code review?": "low",
		"請問什麼是部署？": "low", "請審查部署流程": "xhigh",
		"請執行計畫": "medium", "翻譯這段話": "low",
		"/xhigh 看一下": "xhigh", "/low 部署": "low", "/mid 你好": "medium",
		"/lower/folder/file.go": "medium", "看一下 cmd/smart-auto/router.go": "medium",
		"爬文 Go 1.26 新功能": "low", "怎麼看？\n```go\nfoo()\n```": "medium",
		strings.Repeat("字", 159) + "？": "medium", strings.Repeat("字", 158) + "？": "low",
	} {
		if got := classify(turn{text: prompt}); got.effort != want {
			t.Errorf("%s got %s", prompt, got.effort)
		}
	}
}
func TestStickiness(t *testing.T) {
	c, f := fixture()
	r := newRouter()
	for _, tc := range [][2]string{
		{`{"input":"規劃架構"}`, "gpt-6.3-astra(xhigh)"},
		{`{"input":[{"role":"user","content":"規劃架構"},{"role":"user","content":[{"type":"input_text","text":"實作功能"}]}]}`, "gpt-6.3-astra(medium)"},
		{`{"input":[{"type":"function_call_output","output":"review this"}]}`, "gpt-6.3-astra(medium)"},
		{`{"input":"what is TCP?"}`, "gpt-6.3-astra(low)"},
	} {
		if v := r.choose(request(tc[0], "same"), c, f); v.TargetModel != tc[1] {
			t.Fatal(v)
		}
	}
	f[0].Disabled = true
	if r.choose(request(`{"input":[{"type":"function_call_output"}]}`, "same"), c, f).Handled {
		t.Fatal("switched mid-tool")
	}
}
func TestEligibility(t *testing.T) {
	c, f := fixture()
	r := newRouter()
	req := request(`{"input":"實作"}`, "")
	if r.choose(req, c[3:], f).Handled {
		t.Fatal("downgraded")
	}
	for i := range pool {
		if i == 3 {
			req = request(`{"input":"搜尋資料"}`, "")
		}
		if got := r.choose(req, c, f); got.Target != pool[i].provider || got.TargetModel != pool[i].id+map[bool]string{true: "(low)", false: "(medium)"}[pool[i].lite] {
			t.Fatal(i, got)
		}
	}
}
func TestLimitsAndCooldown(t *testing.T) {
	c, f := fixture()
	r := newRouter()
	r.observe(api.UsageRecord{Provider: "codex", AuthIndex: c[0].AuthIndex, Model: c[0].Models[0], ResponseHeaders: http.Header{"X-Codex-Primary-Used-Percent": {"95"}}})
	r.observe(api.UsageRecord{Provider: "claude", Model: c[1].Models[0], Failed: true, Failure: api.UsageFailure{StatusCode: 429}})
	if got := r.choose(request(`{"input":"review"}`, "test"), c, f); got.Target != "antigravity" {
		t.Fatal(got)
	}
	if new(windows).update(nil, time.Now()) {
		t.Fatal("missing headers")
	}
}
func TestConcurrent(t *testing.T) {
	c, f := fixture()
	r := newRouter()
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			r.choose(request(`{"input":"開發"}`, "same"), c, f)
			r.observe(api.UsageRecord{Provider: "codex", Model: "gpt-6.3-astra"})
		})
	}
	wg.Wait()
}

func TestNativeReviewAndManual(t *testing.T) {
	c, f := fixture()
	r := newRouter()
	req := request(`{"input":"inspect diff"}`, "review")
	req.RequestedModel = "smart-review"
	if v := r.choose(req, c, f); v.TargetModel != "gpt-6.3-astra(xhigh)" {
		t.Fatal(v)
	}
	raw, err := handleMethod("model.route", []byte(`{"RequestedModel":"gpt-6.1-terra"}`))
	if err != nil || len(raw) == 0 {
		t.Fatal("manual route", err)
	}
}

func TestPlanMode(t *testing.T) {
	req := request(`{"input":[{"role":"developer","content":[{"text":"<collaboration_mode># Plan Mode"}]},{"role":"user","content":"部署"}]}`, "abc")
	if v := input(req); classify(v).effort != "xhigh" {
		t.Fatal(v)
	}
}

func TestEditEscalates(t *testing.T) {
	c, f := fixture()
	r := newRouter()
	if v := r.choose(request(`{"input":"這是什麼"}`, "edit"), c, f); !strings.HasSuffix(v.TargetModel, "(low)") {
		t.Fatal(v)
	}
	first := r.choose(request(`{"input":[{"role":"user","content":"這是什麼"},{"type":"function_call","name":"read_file"},{"type":"function_call_output","output":"x"}]}`, "edit"), c, f)
	if !strings.HasSuffix(first.TargetModel, "(low)") {
		t.Fatal("read-only tool escalated", first)
	}
	v := r.choose(request(`{"input":[{"role":"user","content":"這是什麼"},{"type":"custom_tool_call","name":"apply_patch"},{"type":"custom_tool_call_output","output":"x"}]}`, "edit"), c, f)
	if v.TargetModel != strings.TrimSuffix(first.TargetModel, "(low)")+"(medium)" {
		t.Fatal(v)
	}
}

func TestPersistence(t *testing.T) {
	c, f := fixture()
	path := filepath.Join(t.TempDir(), "s.json")
	r := loadRouter(path)
	first := r.choose(request(`{"input":"開發功能"}`, "keep"), c, f)
	raw, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(raw), "keep") || strings.Contains(string(raw), "開發功能") {
		t.Fatal("session file missing or contains raw user data", err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("invalid session permissions", err)
	}
	r2 := loadRouter(path)
	r2.seq = 2
	if v := r2.choose(request(`{"input":"繼續開發"}`, "keep"), c, f); v.TargetModel != first.TargetModel {
		t.Fatal(first, v)
	}
	if err := r2.save(time.Now().Add(13 * time.Hour)); err != nil || len(loadRouter(path).sessions) != 0 {
		t.Fatal("expired bindings survived", err)
	}
}

func TestTurnContext(t *testing.T) {
	for _, tc := range []struct {
		body, effort string
	}{
		{`{"input":[{"role":"user","content":"你現在用的 model 跟 reason 是怎樣"},{"role":"user","content":[{"type":"input_text","text":"# AGENTS.md instructions\n<INSTRUCTIONS>規劃和審查使用 XHigh。</INSTRUCTIONS>"}]}]}`, "low"},
		{`{"input":[{"role":"user","content":"修好"},{"role":"user","content":"Another language model started to solve this problem and produced a summary of its thinking process. 規劃"},{"role":"user","content":"<environment_context>審查</environment_context>"}]}`, "medium"},
		{`{"messages":[{"role":"user","content":[{"type":"image_url"},{"type":"text","text":"這是什麼？"}]}]}`, "medium"},
		{`{"input":[{"role":"developer","content":"<collaboration_mode># Plan Mode"},{"role":"user","content":"這是什麼？"}]}`, "xhigh"},
		{`{"input":[{"role":"developer","content":"<collaboration_mode># Plan Mode"},{"role":"developer","content":"<collaboration_mode># Default Mode"},{"role":"user","content":"這是什麼？"}]}`, "low"},
	} {
		if got := classify(input(request(tc.body, "test"))); got.effort != tc.effort {
			t.Errorf("got %+v for %s", got, tc.body)
		}
	}
}

func TestToolRouting(t *testing.T) {
	c, f := fixture()
	for _, tc := range []struct {
		body, model string
	}{
		{`{"input":[{"role":"user","content":"怎麼看？"},{"type":"function_call","name":"exec_command"},{"type":"function_call_output","output":"review this"}]}`, "gpt-6.3-astra(medium)"},
		{`{"messages":[{"role":"user","content":"怎麼看？"},{"role":"assistant","tool_calls":[{"function":{"name":"edit_file"}}]},{"role":"tool","content":"規劃"}]}`, "gpt-6.3-astra(medium)"},
		{`{"messages":[{"role":"user","content":"怎麼看？"},{"role":"assistant","content":[{"type":"tool_use","name":"Write"}]},{"role":"user","content":[{"type":"tool_result","text":"審查"}]}]}`, "gpt-6.3-astra(medium)"},
		{`{"input":[{"role":"user","content":"怎麼看？"},{"type":"function_call","name":"web_search"},{"type":"function_call_output","output":"部署"}]}`, "gpt-6.1-terra(low)"},
		{`{"input":[{"role":"user","content":"/low 修正錯字"},{"type":"custom_tool_call","name":"apply_patch"},{"type":"custom_tool_call_output","output":"OK"}]}`, "gpt-6.3-astra(low)"},
	} {
		if got := newRouter().choose(request(tc.body, "test"), c, f); got.TargetModel != tc.model {
			t.Errorf("got %+v for %s", got, tc.body)
		}
	}
	r := newRouter()
	r.choose(request(`{"input":"請規劃"}`, "same"), c, f)
	if v := r.choose(request(`{"previous_response_id":"r1","input":"什麼是 HTTP？"}`, "same"), c, f); v.TargetModel != "gpt-6.3-astra(low)" {
		t.Fatal("new user question inherited old effort", v)
	}
	r.choose(request(`{"input":"摘要"}`, "lite"), c, f)
	got := r.choose(request(`{"input":[{"role":"user","content":"摘要"},{"type":"function_call","name":"apply_patch"},{"type":"function_call_output","output":"OK"}]}`, "lite"), c, f)
	if !got.Handled || strings.Contains(got.TargetModel, "terra") || strings.Contains(got.TargetModel, "hydrogen") || !strings.HasSuffix(got.TargetModel, "(medium)") {
		t.Fatal("work on research-only model", got)
	}
}

func TestQuotaChangesSelection(t *testing.T) {
	c, f := fixture()
	r := newRouter()
	observe := func(i int, headers http.Header) {
		r.observe(api.UsageRecord{Provider: c[i].Provider, Model: c[i].Models[0], AuthIndex: c[i].AuthIndex, ResponseHeaders: headers})
	}
	turns := 0
	choose := func(sid, provider string) {
		t.Helper()
		r.seq = 0 // Keep the tie-breaker and the task identical.
		turns++   // A new turn never repeats the previous request body.
		got := r.choose(request(fmt.Sprintf(`{"input":"開發 %d"}`, turns), sid), c, f)
		if got.Target != provider {
			t.Fatalf("session %s got %+v, want %s", sid, got, provider)
		}
	}
	observe(0, http.Header{"x-codex-primary-used-percent": {"10"}, "x-codex-secondary-used-percent": {"72"}})
	observe(1, http.Header{"anthropic-ratelimit-unified-5h-utilization": {"0.2"}, "anthropic-ratelimit-unified-7d-utilization": {"0.4"}})
	choose("one", "claude")
	observe(0, http.Header{"x-codex-primary-used-percent": {"10"}})
	choose("two", "claude")
	observe(0, http.Header{"x-codex-secondary-used-percent": {"5"}})
	choose("two", "codex")
	observe(0, http.Header{"x-codex-primary-used-percent": {"95"}})
	choose("three", "claude")
	choose("two", "claude")
	observe(0, http.Header{"x-codex-primary-used-percent": {"100"}})
	choose("two", "claude")
	r.limits[c[0].AuthIndex] = windows{week: quota{left: 1, until: time.Now().Add(-time.Minute)}}
	choose("four", "claude")
}

func TestQuotaThreshold(t *testing.T) {
	c, f := fixture()
	for _, tc := range []struct {
		codex, claude string
		want          bool
	}{{"90", "0.90", true}, {"90.1", "0.901", false}, {"100", "1", false}} {
		r := newRouter()
		r.observe(api.UsageRecord{Provider: "claude", Model: c[1].Models[0], AuthIndex: c[1].AuthIndex, ResponseHeaders: http.Header{"anthropic-ratelimit-unified-5h-utilization": {tc.claude}}})
		r.observe(api.UsageRecord{Provider: "codex", Model: c[0].Models[0], AuthIndex: c[0].AuthIndex, ResponseHeaders: http.Header{"x-codex-primary-used-percent": {tc.codex}}})
		for i := range 2 {
			if got := r.choose(request(`{"input":"開發"}`, ""), c[i:i+1], f); got.Handled != tc.want {
				t.Errorf("%s used %s%% got %+v", c[i].Provider, tc.codex, got)
			}
		}
	}
}

func TestRetryAvoidsFailedModel(t *testing.T) {
	c, f := fixture()
	r := newRouter()
	body := `{"input":"實作功能"}`
	first := r.choose(request(body, "retry"), c, f)
	second := r.choose(request(body, "retry"), c, f)
	if !first.Handled || !second.Handled || first.TargetModel == second.TargetModel {
		t.Fatalf("retry stayed on %s", second.TargetModel)
	}
	if third := r.choose(request(`{"input":"實作另一個功能"}`, "retry"), c, f); third.TargetModel == first.TargetModel {
		t.Fatalf("blocked model reused: %s", third.TargetModel)
	}
}
