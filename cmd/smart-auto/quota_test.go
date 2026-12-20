package main

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

func TestResetPriorityAndAffinity(t *testing.T) {
	c, f := fixture()
	r := newRouter()
	now := time.Now()
	a, b := c[0].AuthIndex, c[1].AuthIndex
	r.limits[a] = windows{week: reading(.91, time.Time{}, now)}
	r.limits[b] = windows{week: reading(.26, time.Time{}, now)}
	choose := func(input, want string) {
		t.Helper()
		v := r.choose(request(`{"input":"`+input+`"}`, "session"), c, f)
		if v.Target != want {
			t.Fatalf("%s: %+v want %s", input, v, want)
		}
	}
	choose("實作", "codex")
	r.limits[b] = windows{week: reading(.26, now.Add(4*time.Hour), now)}
	choose("what is HTTP?", "codex")
	choose("開發", "claude")
	r.limits[a] = windows{short: reading(.04, now.Add(20*time.Minute), now), week: reading(.71, time.Time{}, now)}
	choose("規劃架構", "codex")
	r.limits[a] = windows{short: reading(0, now.Add(time.Minute), now)}
	choose("what is TCP?", "claude")
	r.limits[a] = windows{short: reading(.21, now.Add(31*time.Minute), now), week: reading(.78, time.Time{}, now)}
	r.limits[b] = windows{short: reading(.97, time.Time{}, now), week: reading(.55, now.Add(7*time.Hour), now)}
	choose("開發功能", "codex")
}

func TestQuotaWindowHeaders(t *testing.T) {
	now := time.Unix(1800000000, 0)
	var w windows
	w.update(http.Header{"X-Codex-Primary-Used-Percent": {"75"}, "X-Codex-Primary-Window-Minutes": {"10080"}, "X-Codex-Primary-Reset-At": {"1800003600"}, "x-codex-secondary-window-minutes": {"300"}, "x-codex-secondary-used-percent": {"30"}, "x-codex-secondary-reset-after-seconds": {"120"}}, now)
	if w.week.left != .25 || w.short.left != .7 || w.week.reset != now.Add(time.Hour) || w.short.until != now.Add(2*time.Minute) {
		t.Fatal(w)
	}
	p, ok := w.rank(now.Add(3*time.Minute), priority{}, false)
	if !ok || p.deadline != w.week.reset {
		t.Fatal(p)
	}
	p, _ = w.rank(now.Add(16*time.Minute), priority{}, false)
	if !p.deadline.IsZero() || p.weekLeft != .5 {
		t.Fatal(p)
	}
	w.update(http.Header{"anthropic-ratelimit-unified-5h-utilization": {"0.6"}, "anthropic-ratelimit-unified-5h-reset": {"1800000120"}}, now)
	if w.short.left != .4 || w.short.reset != now.Add(2*time.Minute) {
		t.Fatal(w)
	}
	r := newRouter()
	raw := fmt.Sprintf(`{"status":"SUCCESS","command":{"name":"usage","data":{"groups":[{"buckets":[{"id":"gemini-weekly","remaining_fraction":0.4,"reset_time":"%s"}]}]}}}`, now.Add(time.Hour).Format(time.RFC3339))
	if !r.recordAG("a", []byte(raw), now) || !r.limits["a"].week.reset.Equal(now.Add(time.Hour)) {
		t.Fatal(r.limits)
	}
}
