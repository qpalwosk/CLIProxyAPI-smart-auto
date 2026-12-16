package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/MoeForge/moego/json"
	api "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

type target struct {
	provider, id string
	lite         bool
}

var pool = []target{
	{"codex", "gpt-6.3-astra", false},
	{"claude", "claude-opus-5-5", false},
	{"antigravity", "gemini-4-neon-xhigh", false},
	{"codex", "gpt-6.1-terra", true},
	{"antigravity", "gemini-4-hydrogen-xhigh", true},
}

type task struct {
	kind, effort string
	lite         bool
}
type binding struct {
	model string
	job   task
	until time.Time
	// body and sent identify the last routed request. An identical request
	// from the same session means the client is retrying a failure.
	body [32]byte
	sent time.Time
}
type health struct {
	quality, speed float64
	blocked        time.Time
}
type quota struct {
	left  float64
	until time.Time
}
type router struct {
	sync.Mutex
	sessions map[[32]byte]binding
	stats    map[string]health
	limits   map[string]quota
	seq      int
	path     string
}

func newRouter() *router {
	return &router{sessions: make(map[[32]byte]binding), stats: make(map[string]health), limits: make(map[string]quota)}
}

var state = loadRouter(statePath())

func statePath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "Library", "Application Support", "CLIProxyAPI", "smart-auto-sessions.json")
}

type savedBinding struct {
	Model, Kind, Effort string
	Lite                bool
	Until               time.Time
}

// Session bindings survive restarts. Cache retention is up to the provider.
// Keys are SHA-256 hashes. No prompt text is written.
func loadRouter(path string) *router {
	r := newRouter()
	r.path = path
	raw, err := os.ReadFile(path)
	if err != nil {
		return r
	}
	var saved map[string]savedBinding
	if json.Unmarshal(raw, &saved) != nil {
		return r
	}
	now := time.Now()
	for k, v := range saved {
		var key [32]byte
		if b, err := hex.DecodeString(k); err == nil && len(b) == 32 && v.Until.After(now) {
			copy(key[:], b)
			r.sessions[key] = binding{model: v.Model, job: task{v.Kind, v.Effort, v.Lite}, until: v.Until}
		}
	}
	return r
}

func (r *router) save(now time.Time) error {
	if r.path == "" {
		return nil
	}
	out := make(map[string]savedBinding, len(r.sessions))
	for k, v := range r.sessions {
		if !v.until.After(now) {
			delete(r.sessions, k)
			continue
		}
		out[hex.EncodeToString(k[:])] = savedBinding{v.model, v.job.kind, v.job.effort, v.job.lite, v.until}
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(r.path), ".smart-auto-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(raw)
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), r.path)
}

func contains(s string, words ...string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

var (
	workWords     = []string{"部署", "刪除", "資料庫", "權限", "重構", "除錯", "修復", "修正", "修好", "弄好", "實作", "修改", "改成", "加入", "開發", "安裝", "測試", "執行", "更新", "寫入", "動工", "處理", "deploy", "refactor", "debug", "implement", "delete ", "fix", "install ", "run ", "edit ", "update ", "add "}
	planWords     = []string{"請先計畫", "請先計劃", "評審", "審核程式", "審查", "审查", "規劃", "规划", "擬定計畫", "制定計劃", "code review", "review this", "review the", "create a plan", "make a plan"}
	researchWords = []string{"爬文", "搜尋", "搜索", "摘要", "整理資料", "查資料", "彙整", "summarize", "search for", "scrape "}
)

// turn holds the structural signals of one request. No model is called to obtain them.
type turn struct {
	text, sid                 string
	cont, plan, edited, extra bool
	command, web, otherTool   bool
}

func hasPrefix(s string, prefixes ...string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// A short question about a task does not necessarily ask us to perform it.
func informational(s string) bool {
	if contains(s, "\n", "，", "。", ", ", "然後", "並且", " and ", "幫我") {
		return false
	}
	return hasPrefix(s, "什麼是", "請問什麼是", "為什麼", "what is ", "what's ", "what does ", "why is ", "explain ") ||
		contains(s, "是什麼", "是怎樣", "是甚麼", "什麼意思", "有什麼差別")
}

func classify(t turn) task {
	s := strings.ToLower(strings.TrimSpace(t.text))
	if t.plan || hasPrefix(s, "[plan]", "[review]") {
		return task{"plan-review", "xhigh", false}
	}
	if fields := strings.Fields(s); len(fields) > 0 {
		switch fields[0] {
		case "/xhigh":
			return task{"plan-review", "xhigh", false}
		case "/mid", "/medium":
			return task{"work", "medium", false}
		case "/low":
			return task{"manual-low", "low", false}
		}
	}
	// Source code is evidence of work, not a set of instructions to the router.
	instructions, _, code := strings.Cut(s, "```")
	heavy := t.extra || code || utf8.RuneCountInString(s) >= 160 || pathLike(s)
	if !heavy && informational(s) {
		return task{"quick", "low", false}
	}
	if contains(instructions, "執行計畫", "開始實作", "implement the plan", "apply the plan", "修復審查", "fix review") {
		return task{"work", "medium", false}
	}
	if contains(instructions, planWords...) || s == "plan" || s == "review" || hasPrefix(s, "plan ", "review ", "review\n", "plan\n") {
		return task{"plan-review", "xhigh", false}
	}
	if heavy {
		return task{"work", "medium", false}
	}
	if contains(s, "改錯字", "修正拼字", "fix typo", "修正錯字", "修改註解", "簡單修改文字") && !contains(s, "部署", "資料庫", "刪除", "權限", "deploy", "delete ") {
		return task{"quick", "low", false}
	}
	if contains(s, workWords...) {
		return task{"work", "medium", false}
	}
	if contains(s, researchWords...) {
		return task{"research", "low", true}
	}
	if contains(s, "？", "?", "怎麼", "如何", "有沒有", "翻譯", "translate ") ||
		strings.HasSuffix(s, "嗎") || strings.HasSuffix(s, "呢") ||
		hasPrefix(s, "你好", "哈囉", "謝謝", "hello", "hi ") {
		return task{"quick", "low", false}
	}
	return task{"work", "medium", false}
}

func pathLike(s string) bool {
	for _, f := range strings.Fields(s) {
		if strings.HasPrefix(f, "http://") || strings.HasPrefix(f, "https://") {
			continue
		}
		if strings.Count(f, "/") >= 2 || strings.Contains(f, "/") && strings.Contains(f, ".") {
			return true
		}
	}
	return false
}

func (t *turn) noteTool(name any) {
	n, _ := name.(string)
	n = strings.ToLower(n)
	if i := strings.LastIndex(n, "__"); i >= 0 {
		n = n[i+2:]
	}
	if i := strings.LastIndexByte(n, '.'); i >= 0 {
		n = n[i+1:]
	}
	switch n {
	case "apply_patch", "write", "write_file", "edit", "edit_file", "multiedit", "patch", "str_replace", "create_file":
		t.edited = true
	case "exec_command", "shell_command", "shell", "bash", "run_command", "powershell", "local_shell_call", "shell_call":
		t.command = true
	case "web_search", "web_search_call", "web_fetch", "websearch", "webfetch", "search_query", "open_url":
		t.web = true
	default:
		t.otherTool = true
	}
}

func (t *turn) tools(m map[string]any) {
	switch m["type"] {
	case "function_call", "custom_tool_call":
		t.noteTool(m["name"])
	case "web_search_call", "local_shell_call", "shell_call":
		t.noteTool(m["type"])
	}
	if m["role"] != "assistant" {
		return
	}
	calls, _ := m["tool_calls"].([]any)
	for _, call := range calls {
		c, _ := call.(map[string]any)
		fn, _ := c["function"].(map[string]any)
		t.noteTool(fn["name"])
	}
	parts, _ := m["content"].([]any)
	for _, p := range parts {
		v, _ := p.(map[string]any)
		if v["type"] == "tool_use" {
			t.noteTool(v["name"])
		}
	}
}

// T3 and the agent harness sometimes send metadata with role=user.
func harnessContext(s string) bool {
	s = strings.TrimSpace(s)
	return hasPrefix(s, "# AGENTS.md instructions", "<environment_context>", "<turn_aborted>",
		"Context handoff (full_thread_summary):", "Context handoff (delta_since_target_last_seen):",
		"Another language model started to solve this problem and produced a summary of its thinking process.")
}

// Only consider the newest user turn. Never classify tool output or system instructions.
func input(req api.ModelRouteRequest) turn {
	var data struct {
		Input          any
		Messages       []any
		PromptCacheKey string `json:"prompt_cache_key"`
		Previous       string `json:"previous_response_id"`
	}
	if json.Unmarshal(req.Body, &data) != nil {
		return turn{}
	}
	var t turn
	for _, key := range []string{"Session_id", "Session-Id", "X-Session-ID", "X-Claude-Code-Session-Id", "X-Codex-Session-Id"} {
		if t.sid = req.Headers.Get(key); t.sid != "" {
			break
		}
	}
	if t.sid == "" {
		t.sid = data.PromptCacheKey
	}
	if s, ok := data.Input.(string); ok {
		if !harnessContext(s) {
			t.text = s
		}
		t.cont = t.text == "" && data.Previous != ""
		return t
	}
	msgs, ok := data.Input.([]any)
	if !ok {
		msgs = data.Messages
	}
	// The last explicit collaboration mode supersedes any earlier mode.
	checkMode := func(s string) {
		if strings.Contains(s, "<collaboration_mode>") {
			t.plan = contains(s, "# Plan Mode", "Collaboration Mode: Plan")
		}
	}
	for _, msg := range msgs {
		m, _ := msg.(map[string]any)
		if m["role"] != "developer" {
			continue
		}
		if s, ok := m["content"].(string); ok {
			checkMode(s)
		}
		parts, _ := m["content"].([]any)
		for _, p := range parts {
			v, _ := p.(map[string]any)
			s, _ := v["text"].(string)
			checkMode(s)
		}
	}
	for i := len(msgs) - 1; i >= 0; i-- {
		m, _ := msgs[i].(map[string]any)
		if m["role"] == "tool" || m["type"] == "function_call_output" || m["type"] == "custom_tool_call_output" || m["type"] == "shell_call_output" {
			t.cont = true
		}
		t.tools(m)
		if m["role"] != "user" {
			continue
		}
		if s, ok := m["content"].(string); ok {
			if harnessContext(s) || strings.TrimSpace(s) == "" {
				continue
			}
			t.text = s
			return t
		}
		parts, _ := m["content"].([]any)
		var s strings.Builder
		for _, p := range parts {
			v, _ := p.(map[string]any)
			switch v["type"] {
			case "input_image", "input_file", "image", "image_url", "file", "document":
				t.extra = true
			case "tool_result":
				t.cont = true
			default:
				if x, ok := v["text"].(string); ok && !harnessContext(x) {
					s.WriteString(x)
					s.WriteByte(' ')
				}
			}
		}
		if !t.extra && strings.TrimSpace(s.String()) == "" {
			continue
		}
		t.text = s.String()
		return t
	}
	t.cont = t.cont || data.Previous != ""
	return t
}

func remaining(headers http.Header, now time.Time) (quota, bool) {
	q := quota{1, now.Add(15 * time.Minute)}
	known := false
	for name, vs := range headers {
		if len(vs) == 0 {
			continue
		}
		used, err := strconv.ParseFloat(vs[0], 64)
		if err != nil || math.IsNaN(used) {
			continue
		}
		switch strings.ToLower(name) {
		case "x-codex-primary-used-percent", "x-codex-secondary-used-percent":
		case "anthropic-ratelimit-unified-5h-utilization", "anthropic-ratelimit-unified-7d-utilization":
			used *= 100
		default:
			continue
		}
		if used >= 0 && used <= 100 {
			known = true
			q.left = min(q.left, (100-used)/100)
		}
	}
	return q, known
}

func (r *router) observe(rec api.UsageRecord) {
	now := time.Now()
	id, _, _ := strings.Cut(rec.Model, "(")
	if !slices.ContainsFunc(pool, func(t target) bool { return t.id == id && t.provider == rec.Provider }) {
		return
	}
	r.Lock()
	defer r.Unlock()
	for k, v := range r.limits {
		if !now.Before(v.until) {
			delete(r.limits, k)
		}
	}
	if q, ok := remaining(rec.ResponseHeaders, now); ok && rec.AuthIndex != "" {
		r.limits[rec.AuthIndex] = q
		log.Printf("smart-auto quota provider=%s model=%s left=%.0f%%", rec.Provider, id, q.left*100)
	}
	h, ok := r.stats[id]
	if !ok {
		h = health{quality: 1, speed: .5}
	}
	if rec.Failed {
		h.quality *= .75
		if rec.Failure.StatusCode == 429 || rec.Failure.StatusCode >= 500 {
			h.blocked = now.Add(30 * time.Second)
		}
	} else {
		h.quality = .75*h.quality + .25
		d := rec.TTFT
		if d <= 0 {
			d = rec.Latency
		}
		if d > 0 {
			h.speed = .75*h.speed + .25/(1+d.Seconds())
		}
		h.blocked = time.Time{}
	}
	r.stats[id] = h
}

func (r *router) choose(req api.ModelRouteRequest, creds []api.HostAuthModels, files []api.HostAuthFileEntry) api.ModelRouteResponse {
	t := input(req)
	text, sid, cont := t.text, t.sid, t.cont
	j := classify(t)
	key := sha256.Sum256([]byte(req.Headers.Get("Authorization") + "\x00" + sid))
	now := time.Now()
	r.Lock()
	defer r.Unlock()
	old := r.sessions[key]
	if !old.until.After(now) {
		old = binding{}
	}
	// Local cooldown rejections (for example 429 from a cooling model) may not
	// produce usage records, so a quick identical retry is the only failure signal.
	body := sha256.Sum256(req.Body)
	retry := old.model != "" && old.body == body && now.Sub(old.sent) < 2*time.Minute
	if retry {
		h, ok := r.stats[old.model]
		if !ok {
			h = health{quality: 1, speed: .5}
		}
		h.quality *= .75
		h.blocked = now.Add(time.Minute)
		r.stats[old.model] = h
		log.Printf("smart-auto retry detected, avoiding model=%s for 1m", old.model)
	}
	if req.RequestedModel == "smart-review" || t.plan {
		j = task{"plan-review", "xhigh", false}
	} else if old.model != "" && text == "" && !t.extra {
		// Incremental requests can contain just the tool result. Full requests
		// have a user message and can be classified again after a rule update.
		j = old.job
	} else if cont && old.job.kind == "work" && j.effort == "low" {
		j = old.job // Do not lose a previous escalation on a partial tool trace.
	}
	if cont && (t.edited || t.command) && j.effort == "low" && j.kind != "manual-low" {
		j = task{"work", "medium", false}
	} else if t.web && !t.otherTool && !t.edited && !t.command && j.kind == "quick" {
		j = task{"research", "low", true}
	}
	// An ongoing tool chain stays on the same model. A full history can be
	// promoted off a research-only model if the task has turned into work.
	lockModel := cont && old.model != "" && !retry
	if text != "" && old.job.lite && !j.lite && slices.ContainsFunc(pool, func(p target) bool { return p.id == old.model && p.lite }) {
		lockModel = false
	}
	ready := make(map[string]bool)
	for _, f := range files {
		ready[f.ID] = !f.Disabled && (!f.Unavailable || (!f.NextRetryAfter.IsZero() && !f.NextRetryAfter.After(now))) && !f.NextRetryAfter.After(now) && f.Status != "disabled"
	}
	best := -1.0
	var pick target
	var candidates []string
	for n := range pool {
		t := pool[(n+r.seq)%len(pool)]
		if t.lite && !j.lite || lockModel && t.id != old.model {
			continue
		}
		h, ok := r.stats[t.id]
		if !ok {
			h = health{quality: 1, speed: .5}
		}
		if now.Before(h.blocked) {
			continue
		}
		left := -1.0
		known := false
		for _, c := range creds {
			enabled, listed := ready[c.ID]
			if !listed {
				enabled = strings.HasPrefix(c.ID, c.Provider+":apikey:")
			}
			if !enabled || c.Provider != t.provider || !slices.Contains(c.Models, t.id) {
				continue
			}
			// Missing quota telemetry gets a neutral score, not a fabricated reading.
			v := .5
			q, fresh := r.limits[c.AuthIndex]
			fresh = fresh && now.Before(q.until)
			if t.provider == "antigravity" {
				q, fresh = r.agQuota(c.AuthIndex, now)
			}
			if fresh {
				v = q.left
			}
			if v > left || v == left && fresh {
				left, known = v, fresh
			}
		}
		if left < 0 {
			continue
		}
		if !cont {
			label := "unknown"
			if known {
				label = fmt.Sprintf("%.1f%%", left*100)
			}
			candidates = append(candidates, t.id+"="+label)
		}
		if left <= 0 || left < .1 && old.model != t.id {
			continue
		}
		score := .35*left + .15*h.quality + .10*h.speed
		if old.model == t.id {
			score += .4
		}
		if t.lite && j.lite && old.model == "" {
			score += 1
		}
		if left < .25 && old.model != t.id {
			score -= .15
		}
		if score > best {
			best = score
			pick = t
		}
	}
	if len(candidates) > 0 {
		log.Printf("smart-auto candidates remaining=%s", strings.Join(candidates, ","))
	}
	if pick.id == "" {
		log.Printf("smart-auto task=%s no eligible model", j.kind)
		return api.ModelRouteResponse{}
	}
	r.seq = (slices.Index(pool, pick) + 1) % len(pool)
	if sid != "" {
		if _, exists := r.sessions[key]; !exists && len(r.sessions) >= 4096 {
			var oldest [32]byte
			var expiry time.Time
			for k, v := range r.sessions {
				if expiry.IsZero() || v.until.Before(expiry) {
					oldest, expiry = k, v.until
				}
			}
			delete(r.sessions, oldest)
		}
		r.sessions[key] = binding{model: pick.id, job: j, until: now.Add(12 * time.Hour), body: body, sent: now}
		if err := r.save(now); err != nil {
			log.Printf("smart-auto session save failed: %v", err)
		}
	}
	log.Printf("smart-auto task=%s model=%s effort=%s sticky=%t edited=%t command=%t", j.kind, pick.id, j.effort, pick.id == old.model, t.edited, t.command)
	return api.ModelRouteResponse{Handled: true, TargetKind: api.ModelRouteTargetProvider, Target: pick.provider, TargetModel: pick.id + "(" + j.effort + ")"}
}
