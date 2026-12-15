// Package geminiweb implements an opt-in local shortcut for Responses clients.
package geminiweb

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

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
	Model  string
	Stream bool
	Input  json.RawMessage
}
type message struct {
	Role, Type string
	Content    json.RawMessage
}

func question(raw json.RawMessage) (string, bool) {
	var text string
	extra := false
	if json.Unmarshal(raw, &text) != nil {
		var items []json.RawMessage
		if json.Unmarshal(raw, &items) != nil {
			return "", false
		}
		for i := len(items) - 1; i >= 0; i-- {
			var item message
			if json.Unmarshal(items[i], &item) != nil || (item.Type != "" && item.Type != "message") {
				return "", false
			}
			if item.Role == "developer" || item.Role == "system" {
				continue
			}
			if item.Role != "user" {
				return "", false
			}
			if json.Unmarshal(item.Content, &text) != nil {
				var parts []struct{ Type, Text string }
				if json.Unmarshal(item.Content, &parts) != nil {
					return "", false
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
		return "", false
	}
	prompt := strings.TrimSpace(text[match[1]:])
	if extra || utf8.RuneCountInString(prompt) > 8000 || sensitive.MatchString(prompt) {
		return "", true
	}
	return prompt, true
}

func ask(ctx context.Context, prompt string) string {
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
	// Allow browser.mjs to close its own background tab even if the client leaves.
	deadline, cancel := context.WithTimeout(context.WithoutCancel(ctx), 110*time.Second)
	defer cancel()
	cmd := exec.CommandContext(deadline, NodePath, "--input-type=module", "--eval", runner)
	cmd.Dir = filepath.Join(home, ".t3", "tools", "gemini-web")
	cmd.Env = []string{"HOME=" + home, "GEMINI_WEB_BROWSER=shared", "PATH=/usr/bin:/bin"}
	cmd.Stdin = strings.NewReader(prompt)
	var out bytes.Buffer
	cmd.Stdout = &out
	if ctx.Err() != nil {
		return "已取消。"
	}
	err = cmd.Run()
	if err != nil && (cmd.ProcessState == nil || cmd.ProcessState.ExitCode() == 2) {
		return "Gemini Web 尚未就緒，請檢查 MCP Chrome 與登入狀態。未送出問題。"
	}
	var answer struct {
		Text    string
		Sources []string
	}
	if err != nil || json.Unmarshal(out.Bytes(), &answer) != nil || strings.TrimSpace(answer.Text) == "" {
		return "Gemini Web 未取得完整回答，可能已送出。未自動重試。"
	}
	text := answer.Text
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
	prompt, ok := question(req.Input)
	if !ok {
		return false
	}
	w.Header().Set("X-Local-Route", "gemini-web")
	w.Header().Set("Cache-Control", "no-store")
	reply := func() string {
		if prompt == "" {
			return "Gemini Web 未送出。請在 gw: 後提供單一公開純文字問題，限 8000 字，請勿包含密碼或金鑰。"
		}
		return ask(r.Context(), prompt)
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
	text := reply()
	part := obj{"type": "output_text", "text": "", "annotations": []any{}}
	send("output_item.added", obj{"output_index": 0, "item": item})
	send("content_part.added", obj{"output_index": 0, "item_id": mid, "content_index": 0, "part": part})
	send("output_text.delta", obj{"output_index": 0, "item_id": mid, "content_index": 0, "delta": text})
	send("output_text.done", obj{"output_index": 0, "item_id": mid, "content_index": 0, "text": text})
	part["text"] = text
	send("content_part.done", obj{"output_index": 0, "item_id": mid, "content_index": 0, "part": part})
	item["status"] = "completed"
	item["content"] = []any{part}
	send("output_item.done", obj{"output_index": 0, "item": item})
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
