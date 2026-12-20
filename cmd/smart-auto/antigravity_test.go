package main

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestQuotaCancellation(t *testing.T) {
	var w quotaWorker
	started := make(chan struct{})
	w.start(time.Minute, func(ctx context.Context) { close(started); <-ctx.Done() })
	defer w.stop()
	w.start(time.Minute, func(context.Context) { t.Error("duplicate worker") })
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("worker missing")
	}
	w.stop()
}

func TestAGUsage(t *testing.T) {
	const raw = `{"status":"SUCCESS","command":{"name":"usage","data":{"groups":[{"buckets":[{"id":"gemini-weekly","remaining_fraction":0.537},{"id":"gemini-5h","remaining_fraction":0.829},{"id":"3p-weekly","remaining_fraction":0}]}]}}}`
	now := time.Now()
	r := newRouter()
	c, f := fixture()
	c[2].AuthIndex = "a"
	c[4].AuthIndex = "a"
	if !r.recordAG("a", []byte(raw), now) {
		t.Fatal("parse")
	}
	if w := r.limits["a"]; w.week.left != .537 || w.short.left != .829 || w.week.until != now.Add(15*time.Minute) {
		t.Fatal(w)
	}
	if _, ok := r.limits["b"]; ok {
		t.Fatal("wrong account")
	}
	if r.recordAG("a", nil, now) {
		t.Fatal("invalid")
	}
	for _, prompt := range []string{"實作", "搜尋資料"} {
		if v := r.choose(request(`{"input":"`+prompt+`"}`, ""), c, f); v.Target != "antigravity" {
			t.Fatal(v)
		}
	}
	r.recordAG("a", []byte(strings.Replace(raw, "0.829", "0", 1)), now)
	if v := r.choose(request(`{"input":"實作"}`, ""), c[2:3], f); v.Handled {
		t.Fatal(v)
	}
	r.recordAG("b", []byte(strings.Replace(raw, "0.829", "null", 1)), now)
	if !r.limits["b"].short.until.IsZero() {
		t.Fatal("missing")
	}
	if agAccount("Signed in as a@example.org (Google OAuth).") != "a@example.org" || agAccount("signed out") != "" {
		t.Fatal("login")
	}
}
