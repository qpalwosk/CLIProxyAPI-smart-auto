// Package geminiweb implements an opt-in local shortcut for Responses clients.
package geminiweb

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/MoeForge/moego/json"
	"github.com/MoeForge/moego/regexp"
	"github.com/google/uuid"
)

// NodePath is set at build time only for the local installation.
var NodePath string

//go:embed ask.mjs
var runner string
var prefix = regexp.MustCompile(`(?i)^\s*(?:gw|gemini[ \t]+web(?:[ \t]+demo)?)[ \t]*[:：]\s*`)
var sensitive = regexp.MustCompile(`(?i)(-----BEGIN [A-Z ]*PRIVATE KEY-----|\b(?:sk-|ghp_|github_pat_|AIza)[a-zA-Z0-9_-]{16,}|\bBearer\s+\S+|(?:api[_-]?key|password|access_token|cookie|密碼)\s*[:=：]\s*\S+)`)
var slot = make(chan struct{}, 1)

type request struct {
	Model        string
	Stream       bool
	Input        json.RawMessage
	Previous     string          `json:"previous_response_id"`
	ToolChoice   json.RawMessage `json:"tool_choice"`
	Reasoning    struct{ Effort string }
	Instructions string
}
type message struct {
	Role, Type string
	Content    json.RawMessage
}

func question(req request) (string, string) {
	raw := req.Input
	plan := planMode(req.Instructions)
	var text string
	extra := false
	if json.Unmarshal(raw, &text) != nil {
		var items []json.RawMessage
		if json.Unmarshal(raw, &items) != nil {
			return "", ""
		}
		for i := len(items) - 1; i >= 0; i-- {
			if !bytes.Contains(items[i], []byte("collaboration_mode")) {
				continue
			}
			var m message
			if json.Unmarshal(items[i], &m) == nil && m.Role == "developer" {
				var parts []struct{ Text string }
				var mode string
				if json.Unmarshal(m.Content, &mode) != nil {
					_ = json.Unmarshal(m.Content, &parts)
					for _, p := range parts {
						mode += p.Text
					}
				}
				if strings.Contains(mode, "<collaboration_mode>") {
					plan = planMode(mode)
					break
				}
			}
		}
		for i := len(items) - 1; i >= 0; i-- {
			var item message
			if json.Unmarshal(items[i], &item) != nil || (item.Type != "" && item.Type != "message") {
				return "", ""
			}
			if item.Role == "developer" || item.Role == "system" {
				continue
			}
			if item.Role != "user" {
				return "", ""
			}
			if json.Unmarshal(item.Content, &text) != nil {
				var parts []struct{ Type, Text string }
				if json.Unmarshal(item.Content, &parts) != nil {
					return "", ""
				}
				for _, p := range parts {
					if p.Type == "input_text" {
						text = p.Text
						break
					}
				}
				extra = len(parts) != 1
			}
			break
		}
	}
	match := prefix.FindStringIndex(text)
	if match == nil {
		if extra || plan || !automatic(req, text) {
			return "", ""
		}
		return "請用繁體中文（台灣）簡明回答。\n" + strings.TrimSpace(text), "auto"
	}
	prompt := strings.TrimSpace(text[match[1]:])
	if extra || utf8.RuneCountInString(prompt) > 8000 || sensitive.MatchString(prompt) {
		return "", "explicit"
	}
	return prompt, "explicit"
}

func browserMode() string {
	if os.Getenv("GEMINI_WEB_BROWSER") == "shared" {
		return "shared"
	}
	return "isolated"
}

func ask(r *http.Request, prompt string) string {
	ctx := r.Context()
	select {
	case slot <- struct{}{}:
		defer func() { <-slot }()
	default:
		return "Gemini Web 忙碌中，未送出。"
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "找不到 Gemini Web 安裝目錄，未送出。"
	}
	path, err := binding(home, r)
	if err != nil {
		return "無法確認 T3 對話，未送出。"
	}
	if path == "" && (prompt == "/reset" || prompt == "/status") {
		return "缺少對話識別碼，僅能使用單次查詢。"
	}
	if prompt == "/reset" {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return "無法解除 Gemini Web 對話綁定。"
		}
		return "已解除本機綁定，下次會開新對話。Google 上的紀錄仍保留。"
	}
	chat, err := loadChat(path)
	if err != nil {
		return "無法讀取 Gemini Web 對話綁定，未送出。可用 gw: /reset 重設。"
	}
	if prompt == "/status" {
		if chat == "" {
			return "此對話尚未綁定 Gemini Web。"
		}
		return "此對話已綁定 Gemini Web（僅檢查本機紀錄）。"
	}
	// Allow browser.mjs to close its own background tab even if the client leaves.
	deadline, cancel := context.WithTimeout(context.WithoutCancel(ctx), 110*time.Second)
	defer cancel()
	cmd := exec.CommandContext(deadline, NodePath, "--input-type=module", "--eval", runner)
	cmd.Dir = filepath.Join(home, ".t3", "tools", "gemini-web")
	cmd.Env = []string{"HOME=" + home, "GEMINI_WEB_BROWSER=" + browserMode(), "PATH=/usr/bin:/bin"}
	payload, err := json.Marshal(obj{"prompt": prompt, "chatID": chat})
	if err != nil {
		return "問題編碼失敗，未送出。"
	}
	cmd.Stdin = bytes.NewReader(payload)
	var out bytes.Buffer
	cmd.Stdout = &out
	if ctx.Err() != nil {
		return "已取消。"
	}
	err = cmd.Run()
	if err != nil && cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 3 {
		return "無法確認 Gemini Web 對話，未送出。請確認原帳號已登入、對話仍存在，或用 gw: /reset 重新開始。"
	}
	if err != nil && (cmd.ProcessState == nil || cmd.ProcessState.ExitCode() == 2) {
		return "Gemini Web 尚未就緒，請檢查 Chrome 設定檔 與登入狀態。未送出問題。"
	}
	var answer struct {
		Text    string
		Sources []string
		ChatID  string `json:"chatID"`
	}
	if err != nil || json.Unmarshal(out.Bytes(), &answer) != nil || strings.TrimSpace(answer.Text) == "" {
		return "Gemini Web 未取得完整回答，可能已送出。未自動重試。"
	}
	if chat != "" && answer.ChatID != chat {
		return "Gemini Web 對話識別碼不符，可能已送出。未自動重試。"
	}
	text := answer.Text
	if path == "" {
		text += "\n\n（缺少對話識別碼，本次為單次查詢。）"
	} else if chat == "" && saveChat(path, answer.ChatID) != nil {
		text += "\n\n（未能儲存 Gemini Web 對話，無法續問。）"
	}
	for _, s := range answer.Sources {
		u, e := url.Parse(s)
		if e == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" && !strings.ContainsAny(s, "<>\r\n ") && !strings.Contains(text, s) {
			text += "\n\n<" + s + ">"
		}
	}
	return text
}

// Handle runs inside the authenticated HTTP endpoint before any model selection.
func Handle(w http.ResponseWriter, r *http.Request, raw []byte) bool {
	if NodePath == "" || !bytes.Contains(raw, []byte("smart-auto")) {
		return false
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		return false
	}
	var req request
	if json.Unmarshal(raw, &req) != nil || req.Model != "smart-auto" {
		return false
	}
	prompt, mode := question(req)
	if mode == "" {
		return false
	}
	w.Header().Set("X-Local-Route", "gemini-web")
	w.Header().Set("X-Local-Route-Mode", mode)
	w.Header().Set("Cache-Control", "no-store")
	reply := func() string {
		if prompt == "" {
			return "Gemini Web 未送出。請在 gw: 後提供單一公開純文字問題，限 8000 字，請勿包含密碼或金鑰。"
		}
		answer := ask(r, prompt)
		if mode == "auto" {
			return "**Gemini Web**\n\n" + answer
		}
		return answer
	}
	respond(w, req.Stream, reply)
	return true
}

type obj = map[string]any

func respond(w http.ResponseWriter, stream bool, reply func() string) {
	id := "resp_" + uuid.NewString()
	mid := "msg_" + uuid.NewString()
	res := obj{"id": id, "object": "response", "created_at": time.Now().Unix(), "model": "smart-auto", "status": "in_progress", "output": []any{}}
	item := obj{"id": mid, "type": "message", "role": "assistant", "status": "in_progress", "content": []any{}}
	seq := 0
	send := func(name string, data obj) {
		if !stream {
			return
		}
		data["type"] = "response." + name
		data["sequence_number"] = seq
		seq++
		b, _ := json.Marshal(data)
		fmt.Fprintf(w, "event: response.%s\ndata: %s\n\n", name, b)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
	}
	if stream {
		w.Header().Set("Content-Type", "text/event-stream")
		send("created", obj{"response": res})
		send("in_progress", obj{"response": res})
	}
	if stream {
		// Same notice and ID prefix as the smart-auto route note in sdk/api/handlers/openai,
		// so the item is stripped when the client sends it back.
		note := "🧭 Smart Auto → Gemini Web · 代理未呼叫推理模型，網頁用量未知"
		rid := "rs_smartauto_" + strings.ReplaceAll(uuid.NewString(), "-", "")
		summary := obj{"type": "summary_text", "text": note}
		send("output_item.added", obj{"output_index": 0, "item": obj{"id": rid, "type": "reasoning", "summary": []any{}}})
		send("reasoning_summary_part.added", obj{"output_index": 0, "item_id": rid, "summary_index": 0, "part": obj{"type": "summary_text", "text": ""}})
		send("reasoning_summary_text.delta", obj{"output_index": 0, "item_id": rid, "summary_index": 0, "delta": note})
		send("reasoning_summary_text.done", obj{"output_index": 0, "item_id": rid, "summary_index": 0, "text": note})
		send("reasoning_summary_part.done", obj{"output_index": 0, "item_id": rid, "summary_index": 0, "part": summary})
		send("output_item.done", obj{"output_index": 0, "item": obj{"id": rid, "type": "reasoning", "summary": []any{summary}}})
	}
	text := reply()
	idx := 0
	if stream {
		idx = 1
	}
	part := obj{"type": "output_text", "text": "", "annotations": []any{}}
	send("output_item.added", obj{"output_index": idx, "item": item})
	send("content_part.added", obj{"output_index": idx, "item_id": mid, "content_index": 0, "part": part})
	send("output_text.delta", obj{"output_index": idx, "item_id": mid, "content_index": 0, "delta": text})
	send("output_text.done", obj{"output_index": idx, "item_id": mid, "content_index": 0, "text": text})
	part["text"] = text
	send("content_part.done", obj{"output_index": idx, "item_id": mid, "content_index": 0, "part": part})
	item["status"] = "completed"
	item["content"] = []any{part}
	send("output_item.done", obj{"output_index": idx, "item": item})
	res["output"] = []any{item}
	res["status"] = "completed"
	res["usage"] = obj{"input_tokens": 0, "output_tokens": 0, "total_tokens": 0}
	if stream {
		send("completed", obj{"response": res})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}
