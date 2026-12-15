package geminiweb

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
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
		if got, ok := question([]byte(tc.raw)); got != tc.want || ok != tc.match {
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
	if len(events) != 9 || events[4]["delta"] != answer || events[8]["type"] != "response.completed" {
		t.Fatal(events)
	}
}
