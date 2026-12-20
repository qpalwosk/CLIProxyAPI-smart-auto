package main

import (
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	shortLead = 30 * time.Minute
	weekLead  = 6 * time.Hour
)

type quota struct {
	left         float64
	until, reset time.Time
}
type windows struct{ short, week quota }

func reading(left float64, reset, now time.Time) quota {
	until := now.Add(15 * time.Minute)
	if !reset.IsZero() && reset.Before(until) {
		until = reset
	}
	return quota{left, until, reset}
}

// A partial response must not erase or refresh the other window.
func (w *windows) update(headers http.Header, now time.Time) bool {
	h := make(http.Header)
	for k, vs := range headers {
		if len(vs) > 0 {
			h.Set(k, vs[0])
		}
	}
	changed := false
	for _, prefix := range []string{"x-codex-primary-", "x-codex-secondary-", "anthropic-ratelimit-unified-5h-", "anthropic-ratelimit-unified-7d-"} {
		get := func(k string) string { return h.Get(prefix + k) }
		usage, stamp := get("utilization"), get("reset")
		weekly := strings.Contains(prefix, "7d")
		codex := strings.HasPrefix(prefix, "x-codex")
		if codex {
			usage, stamp = get("used-percent"), get("reset-at")
			switch get("window-minutes") {
			case "300":
				weekly = false
			case "10080":
				weekly = true
			case "":
				weekly = strings.Contains(prefix, "secondary")
			default:
				continue
			}
		}
		used, err := strconv.ParseFloat(usage, 64)
		if !codex {
			used *= 100
		}
		if err != nil || math.IsNaN(used) || used < 0 || used > 100 {
			continue
		}
		var reset time.Time
		if sec, err := strconv.ParseInt(stamp, 10, 64); err == nil && sec > 0 {
			reset = time.Unix(sec, 0)
		} else if sec, err := strconv.ParseInt(get("reset-after-seconds"), 10, 64); codex && err == nil && sec > 0 && sec <= 604800 {
			reset = now.Add(time.Duration(sec) * time.Second)
		}
		if !reset.IsZero() && !reset.After(now) {
			continue
		}
		dst := &w.short
		if weekly {
			dst = &w.week
		}
		*dst = reading((100-used)/100, reset, now)
		changed = true
	}
	return changed
}

func (q quota) label(now time.Time) string {
	if !now.Before(q.until) {
		return "unknown"
	}
	s := fmt.Sprintf("%.1f%%", q.left*100)
	if !q.reset.IsZero() {
		s += "@" + q.reset.Sub(now).Round(time.Second).String()
	}
	return s
}

func (w windows) label(now time.Time) string {
	return "5h:" + w.short.label(now) + "/week:" + w.week.label(now)
}

type priority struct {
	simpleSticky bool
	deadline     time.Time
	weekLeft     float64
	lite, sticky bool
	health       float64
}

func (p priority) better(b priority) bool {
	if p.simpleSticky != b.simpleSticky {
		return p.simpleSticky
	}
	if !p.deadline.Equal(b.deadline) {
		return !p.deadline.IsZero() && (b.deadline.IsZero() || p.deadline.Before(b.deadline))
	}
	if p.weekLeft != b.weekLeft {
		return p.weekLeft > b.weekLeft
	}
	if p.lite != b.lite {
		return p.lite
	}
	if p.sticky != b.sticky {
		return p.sticky
	}
	return p.health > b.health
}

func (w windows) rank(now time.Time, p priority, locked bool) (priority, bool) {
	p.weekLeft = .5
	if now.Before(w.week.until) {
		p.weekLeft = w.week.left
	}
	for i, q := range []quota{w.short, w.week} {
		if !now.Before(q.until) {
			continue
		}
		lead := shortLead
		if i == 1 {
			lead = weekLead
		}
		soon := q.reset.After(now) && q.reset.Sub(now) <= lead
		if q.left <= 0 || q.left < .1 && !soon && !locked && !p.simpleSticky {
			return p, false
		}
		if soon && (p.deadline.IsZero() || q.reset.Before(p.deadline)) {
			p.deadline = q.reset
		}
	}
	return p, true
}
