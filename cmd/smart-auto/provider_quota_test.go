package main

import (
	"fmt"
	"math"
	"testing"
	"time"
)

func TestRecordClaudeUsage(t *testing.T) {
	now := time.Unix(1800000000, 0).UTC()
	resetAt := now.Add(44 * time.Hour)
	raw := fmt.Sprintf(`{"five_hour":{"utilization":0.0,"utilization_precise":0.0,"resets_at":null},"seven_day":{"utilization":66.0,"utilization_precise":65.3,"resets_at":"%s"}}`, resetAt.Format(time.RFC3339))
	r := newRouter()
	if !r.recordClaudeUsage("c1", []byte(raw), now) {
		t.Fatal("expected claude usage recorded")
	}
	w := r.limits["c1"]
	if math.Abs(w.short.left-1.0) > 1e-6 || !w.short.reset.IsZero() {
		t.Fatalf("unexpected short window: %+v", w.short)
	}
	if math.Abs(w.week.left-0.347) > 1e-6 || !w.week.reset.Equal(resetAt) {
		t.Fatalf("unexpected week window: %+v", w.week)
	}
}

func TestRecordCodexUsage(t *testing.T) {
	now := time.Unix(1800000000, 0).UTC()
	shortReset := now.Add(3 * time.Hour)
	weekReset := now.Add(120 * time.Hour)
	raw := fmt.Sprintf(`{"rate_limit":{"primary_window":{"used_percent":1,"limit_window_seconds":18000,"reset_after_seconds":10800,"reset_at":%d},"secondary_window":{"used_percent":42,"limit_window_seconds":604800,"reset_after_seconds":432000,"reset_at":%d}}}`, shortReset.Unix(), weekReset.Unix())
	r := newRouter()
	if !r.recordCodexUsage("x1", []byte(raw), now) {
		t.Fatal("expected codex usage recorded")
	}
	w := r.limits["x1"]
	if math.Abs(w.short.left-0.99) > 1e-6 || !w.short.reset.Equal(shortReset) {
		t.Fatalf("unexpected short window: %+v", w.short)
	}
	if math.Abs(w.week.left-0.58) > 1e-6 || !w.week.reset.Equal(weekReset) {
		t.Fatalf("unexpected week window: %+v", w.week)
	}
}
